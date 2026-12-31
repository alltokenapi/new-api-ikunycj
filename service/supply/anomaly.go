package supply

import (
	"errors"
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"gorm.io/gorm"
)

const (
	IssueActionConfirm = "confirm"
	IssueActionReset   = "reset"
	IssueActionClose   = "close"
)

// IssueResolution 人工确认异常的结果摘要。
type IssueResolution struct {
	Issue        *model.SupplyUsageIssue `json:"issue"`
	Action       string                  `json:"action"`
	BindingId    int64                   `json:"binding_id,omitempty"`
	UpstreamId   int64                   `json:"upstream_id,omitempty"`
	UpstreamMode string                  `json:"upstream_mode,omitempty"`
}

func isValidIssueAction(action string) bool {
	return action == IssueActionConfirm || action == IssueActionReset || action == IssueActionClose
}

// ResolveUsageIssue 处理人工确认动作（confirm/reset/close）。
// 见设计 §6.5 异常确认矩阵；所有动作写 supply_audit_logs（action=issue.<action>）。
func ResolveUsageIssue(issueId int64, action, note string, actorId int64, actorIp string) (*IssueResolution, error) {
	if !isValidIssueAction(action) {
		return nil, fmt.Errorf("无效的处理动作: %s（可选 confirm/reset/close）", action)
	}
	issue, err := model.GetSupplyUsageIssueById(issueId)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("异常记录不存在")
		}
		return nil, err
	}
	if issue.State != model.SupplyIssueStateOpen {
		return nil, fmt.Errorf("该异常已处理（当前状态: %s），不能重复确认", issue.State)
	}

	result := &IssueResolution{Issue: issue, Action: action, BindingId: issue.BindingId, UpstreamId: issue.UpstreamId}
	switch issue.Kind {
	case model.SupplyIssueRegress, model.SupplyIssueAbsent:
		if issue.BindingId <= 0 {
			return nil, errors.New("异常记录缺少绑定的渠道，无法处理")
		}
		if err := resolveBindingIssue(issue, action, note, actorId, result); err != nil {
			return nil, err
		}
	case model.SupplyIssueUnitChange:
		if issue.UpstreamId <= 0 {
			return nil, errors.New("异常记录缺少上游信息，无法处理")
		}
		if err := resolveUnitChangeIssue(issue, action, note, actorId, result); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("暂不支持处理该类型异常: %s", issue.Kind)
	}
	return result, nil
}

func resolveBindingIssue(issue *model.SupplyUsageIssue, action, note string, actorId int64, result *IssueResolution) error {
	targetState := model.SupplyIssueStateConfirmed
	switch action {
	case IssueActionReset:
		targetState = model.SupplyIssueStateReset
	case IssueActionClose:
		targetState = model.SupplyIssueStateClosed
	}
	now := common.GetTimestamp()
	err := model.DB.Transaction(func(tx *gorm.DB) error {
		b, err := model.TxGetSupplyBindingForUpdate(tx, issue.BindingId)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("绑定的渠道已不存在")
			}
			return err
		}
		fields := map[string]any{
			"version":    b.Version + 1,
			"updated_at": now,
		}
		switch issue.Kind {
		case model.SupplyIssueRegress:
			if action == IssueActionClose {
				fields["phase"] = model.SupplyPhaseStopped
				fields["tracked_until"] = now
				fields["read_issue"] = ""
			} else {
				fields["last_raw_units"] = issue.CurUnits
				fields["baseline_set"] = 1
				fields["read_issue"] = ""
				fields["last_observed_at"] = now
			}
		case model.SupplyIssueAbsent:
			// absent 的 confirm/reset/close 都表示确认封账并停止跟踪
			fields["phase"] = model.SupplyPhaseStopped
			fields["tracked_until"] = now
			fields["read_issue"] = ""
			if issue.CurUnits > 0 {
				fields["last_raw_units"] = issue.CurUnits
			}
		case model.SupplyReadIssueUnitChange:
			if action == IssueActionClose {
				fields["phase"] = model.SupplyPhaseStopped
				fields["tracked_until"] = now
				fields["read_issue"] = ""
			} else {
				if issue.CurPerUnit > 0 {
					fields["last_per_unit"] = issue.CurPerUnit
				}
				fields["read_issue"] = ""
			}
		case ReadIssueFirstSeen:
			fields["read_issue"] = ""
		}
		if err := tx.Model(&model.SupplyBinding{}).Where("id = ?", b.Id).Updates(fields).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.SupplyUsageIssue{}).Where("id = ? AND state = ?", issue.Id, model.SupplyIssueStateOpen).
			Updates(map[string]any{
				"state":       targetState,
				"note":        truncate(note, 512),
				"resolved_by": actorId,
				"resolved_at": now,
				"updated_at":  now,
			}).Error; err != nil {
			return err
		}
		return insertIssueAudit(tx, issue, action, note, actorId, result, nil)
	})
	if err != nil {
		return err
	}
	result.Issue.State = targetState
	result.Issue.Note = truncate(note, 512)
	result.Issue.ResolvedBy = actorId
	result.Issue.ResolvedAt = now
	return nil
}

func resolveUnitChangeIssue(issue *model.SupplyUsageIssue, action, note string, actorId int64, result *IssueResolution) error {
	targetState := model.SupplyIssueStateConfirmed
	switch action {
	case IssueActionReset:
		targetState = model.SupplyIssueStateReset
	case IssueActionClose:
		targetState = model.SupplyIssueStateClosed
	}
	now := common.GetTimestamp()
	err := model.DB.Transaction(func(tx *gorm.DB) error {
		var up model.SupplyUpstream
		if err := tx.First(&up, issue.UpstreamId).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("上游已不存在")
			}
			return err
		}
		if action == IssueActionClose {
			// 关闭：上游置 paused，绑定保留当前水位线
			if err := tx.Model(&model.SupplyUpstream{}).Where("id = ?", up.Id).Updates(map[string]any{
				"mode":       "paused",
				"updated_at": now,
			}).Error; err != nil {
				return err
			}
			result.UpstreamMode = "paused"
		} else if action == IssueActionConfirm || action == IssueActionReset {
			if issue.CurPerUnit <= 0 {
				return errors.New("新 quota_per_unit 无效，无法采用")
			}
			if err := tx.Model(&model.SupplyUpstream{}).Where("id = ?", up.Id).Updates(map[string]any{
				"quota_per_unit":    issue.CurPerUnit,
				"quota_per_unit_at": now,
				"updated_at":        now,
			}).Error; err != nil {
				return err
			}
			// 该上游所有绑定采用新单位但保持现有水位线（不重算历史）
			if err := tx.Model(&model.SupplyBinding{}).Where("upstream_id = ?", up.Id).Updates(map[string]any{
				"last_per_unit": issue.CurPerUnit,
				"updated_at":    now,
			}).Error; err != nil {
				return err
			}
			if issue.BindingId > 0 {
				// 上游级异常若带了绑定，同时清理该绑定的 read_issue
				if err := tx.Model(&model.SupplyBinding{}).Where("id = ?", issue.BindingId).Updates(map[string]any{
					"read_issue": "",
					"updated_at": now,
				}).Error; err != nil {
					return err
				}
			} else {
				if err := tx.Model(&model.SupplyBinding{}).Where("upstream_id = ? AND read_issue = ?", up.Id, model.SupplyReadIssueUnitChange).Updates(map[string]any{
					"read_issue": "",
					"updated_at": now,
				}).Error; err != nil {
					return err
				}
			}
			result.UpstreamMode = up.Mode
		}
		if err := tx.Model(&model.SupplyUsageIssue{}).Where("id = ? AND state = ?", issue.Id, model.SupplyIssueStateOpen).
			Updates(map[string]any{
				"state":       targetState,
				"note":        truncate(note, 512),
				"resolved_by": actorId,
				"resolved_at": now,
				"updated_at":  now,
			}).Error; err != nil {
			return err
		}
		return insertIssueAudit(tx, issue, action, note, actorId, result, &up)
	})
	if err != nil {
		return err
	}
	result.Issue.State = targetState
	result.Issue.Note = truncate(note, 512)
	result.Issue.ResolvedBy = actorId
	result.Issue.ResolvedAt = now
	return nil
}

func insertIssueAudit(tx *gorm.DB, issue *model.SupplyUsageIssue, action, note string, actorId int64, result *IssueResolution, up *model.SupplyUpstream) error {
	detail, _ := common.Marshal(map[string]any{
		"issue_id":      issue.Id,
		"kind":          issue.Kind,
		"upstream_id":   issue.UpstreamId,
		"binding_id":    issue.BindingId,
		"action":        action,
		"note":          note,
		"prev_units":    issue.PrevUnits,
		"cur_units":     issue.CurUnits,
		"prev_per_unit": issue.PrevPerUnit,
		"cur_per_unit":  issue.CurPerUnit,
	})
	entry := &model.SupplyAuditLog{
		ActorId:    actorId,
		Action:     "issue." + action,
		TargetType: "issue",
		TargetId:   issue.Id,
		Detail:     string(detail),
		CreatedAt:  common.GetTimestamp(),
	}
	return tx.Create(entry).Error
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
