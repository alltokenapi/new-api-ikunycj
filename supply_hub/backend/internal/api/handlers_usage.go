package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"api-supply-hub/backend/internal/model"
	"api-supply-hub/backend/internal/usage"
)

func (s *Server) usageSummary(c *gin.Context) {
	u := currentUser(c)
	q := usage.SummaryQuery{
		GroupBy: strings.TrimSpace(c.Query("group_by")),
		From:    strings.TrimSpace(c.Query("from")),
		To:      strings.TrimSpace(c.Query("to")),
		Scope:   strings.TrimSpace(c.Query("scope")),
		User:    u,
	}
	if v := strings.TrimSpace(c.Query("channel_id")); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
			q.ChannelId = id
		}
	}
	res, err := s.Usage.Summarize(c.Request.Context(), q, s.Repos.Users)
	if err != nil {
		failErr(c, err)
		return
	}
	ok(c, res)
}

func (s *Server) usageDeltas(c *gin.Context) {
	u := currentUser(c)
	offset, limit, page := pageParams(c)
	channelId, _ := strconv.ParseInt(c.Query("channel_id"), 10, 64)
	fromUnix := parseDayStartUnix(c.Query("from"))
	toUnix := parseDayEndUnix(c.Query("to"))
	list, total, err := s.Usage.ListDeltas(c.Request.Context(), u, channelId, fromUnix, toUnix, offset, limit)
	if err != nil {
		failErr(c, err)
		return
	}
	items := make([]gin.H, 0, len(list))
	for _, d := range list {
		items = append(items, gin.H{
			"id": d.Id, "channel_id": d.ChannelId, "owner_id": d.OwnerId,
			"from_units": d.FromUnits, "to_units": d.ToUnits,
			"delta_units": d.DeltaUnits, "delta_micro": d.DeltaMicro,
			"usd": usage.FormatUSD(d.DeltaMicro), "per_unit": d.PerUnit,
			"period_start": d.PeriodStart, "period_end": d.PeriodEnd, "created_at": d.CreatedAt,
		})
	}
	ok(c, gin.H{"items": items, "total": total, "page": page, "page_size": limit})
}

func (s *Server) usageIssues(c *gin.Context) {
	u := currentUser(c)
	state := strings.TrimSpace(c.DefaultQuery("state", model.IssueStateOpen))
	offset, limit, page := pageParams(c)
	list, total, err := s.Usage.ListIssues(c.Request.Context(), u, state, offset, limit)
	if err != nil {
		failErr(c, err)
		return
	}
	ok(c, gin.H{"items": list, "total": total, "page": page, "page_size": limit})
}

func (s *Server) resolveUsageIssue(c *gin.Context) {
	u := currentUser(c)
	if u.Role != model.RoleSuperAdmin && u.Role != model.RoleSupplierL1 {
		fail(c, http.StatusForbidden, "无权处理异常")
		return
	}
	id, okID := pathID(c)
	if !okID {
		return
	}
	ctx := c.Request.Context()
	// 归属隔离：只能处理自己可见渠道的异常。
	issue, err := s.Repos.Usage.GetIssue(ctx, id)
	if err != nil {
		failErr(c, err)
		return
	}
	if issue == nil {
		fail(c, http.StatusNotFound, "异常记录不存在")
		return
	}
	visible, err := s.Usage.IssueVisibleTo(ctx, u, issue)
	if err != nil {
		failErr(c, err)
		return
	}
	if !visible {
		fail(c, http.StatusForbidden, "无权处理该渠道的异常")
		return
	}
	if err := s.Repos.Usage.ResolveIssue(ctx, id, u.Id, time.Now().Unix()); err != nil {
		failErr(c, err)
		return
	}
	s.audit(c, "usage.issue.resolve", "usage_issue", id, map[string]any{"channel_id": issue.ChannelId})
	ok(c, nil)
}

// pullUsage 手动从主站拉取渠道用量并抄表。任何已登录角色可用，但只拉取自己可见的渠道：
// 超管全部；一级供应商自己及下属（root_l1_id）；二级供应商仅自己。
func (s *Server) pullUsage(c *gin.Context) {
	u := currentUser(c)
	ctx := c.Request.Context()
	var (
		sum *usage.PullSummary
		err error
	)
	switch u.Role {
	case model.RoleSuperAdmin:
		sum, err = s.Usage.PullAll(ctx, "manual")
	case model.RoleSupplierL1:
		sum, err = s.Usage.PullScoped(ctx, "manual", model.ChannelFilter{RootL1Id: u.Id})
	case model.RoleSupplierL2:
		sum, err = s.Usage.PullScoped(ctx, "manual", model.ChannelFilter{OwnerIds: []int64{u.Id}})
	default:
		fail(c, http.StatusForbidden, "无权限")
		return
	}
	if err != nil {
		failErr(c, err)
		return
	}
	s.audit(c, "usage.pull", "usage", 0, map[string]any{"scope": u.Role, "checked": sum.Checked, "deltas": sum.Deltas, "issues": sum.Issues, "failed": sum.Failed})
	ok(c, sum)
}

func (s *Server) overview(c *gin.Context) {
	u := currentUser(c)
	ctx := c.Request.Context()
	now := time.Now().UTC()
	today := now.Format("2006-01-02")
	weekAgo := now.AddDate(0, 0, -6).Format("2006-01-02")
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")

	dayRes, err := s.Usage.Summarize(ctx, usage.SummaryQuery{GroupBy: "day", From: today, To: today, Scope: "tree", User: u}, s.Repos.Users)
	if err != nil {
		failErr(c, err)
		return
	}
	weekRes, err := s.Usage.Summarize(ctx, usage.SummaryQuery{GroupBy: "day", From: weekAgo, To: today, Scope: "tree", User: u}, s.Repos.Users)
	if err != nil {
		failErr(c, err)
		return
	}
	monthRes, err := s.Usage.Summarize(ctx, usage.SummaryQuery{GroupBy: "day", From: monthStart, To: today, Scope: "tree", User: u}, s.Repos.Users)
	if err != nil {
		failErr(c, err)
		return
	}
	ownerIds, err := visibleOwnerIds(u, func() ([]*model.User, error) {
		list, _, e := s.Repos.Users.List(ctx, model.UserFilter{Limit: 1000})
		return list, e
	})
	if err != nil {
		failErr(c, err)
		return
	}
	_ = ownerIds
	f := s.visibleChannelFilter(u, c)
	list, _, _ := s.Repos.Channels.List(ctx, f)
	counts := map[string]int64{}
	for _, ch := range list {
		counts[ch.Status]++
	}
	ok(c, gin.H{
		"today": gin.H{"delta_units": dayRes.DeltaUnits, "delta_micro": dayRes.DeltaMicro, "usd": dayRes.USD},
		"week":  gin.H{"delta_units": weekRes.DeltaUnits, "delta_micro": weekRes.DeltaMicro, "usd": weekRes.USD},
		"month": gin.H{"delta_units": monthRes.DeltaUnits, "delta_micro": monthRes.DeltaMicro, "usd": monthRes.USD},
		"channels": gin.H{
			"total": len(list), "active": counts[model.ChannelActive],
			"draft":       counts[model.ChannelDraft] + counts[model.ChannelTested] + counts[model.ChannelFailedTest],
			"push_failed": counts[model.ChannelPushFailed], "disabled": counts[model.ChannelDisabled],
		},
	})
}

// parseDayStartUnix 把 YYYY-MM-DD 解析为当天 UTC 00:00 的 unix 秒；非法返回 0。
func parseDayStartUnix(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return 0
	}
	return t.UTC().Unix()
}

// parseDayEndUnix 把 YYYY-MM-DD 解析为次日 UTC 00:00（作为开区间上界）。
func parseDayEndUnix(s string) int64 {
	start := parseDayStartUnix(s)
	if start == 0 {
		return 0
	}
	return start + 86400
}
