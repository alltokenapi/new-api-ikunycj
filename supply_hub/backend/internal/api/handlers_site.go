package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"api-supply-hub/backend/internal/crypto"
	"api-supply-hub/backend/internal/model"
)

func (s *Server) getMainSite(c *gin.Context) {
	if !requireSuperAdmin(c) {
		return
	}
	ms, err := s.Repos.MainSite.Get(c.Request.Context())
	if err != nil {
		failErr(c, err)
		return
	}
	ok(c, gin.H{
		"endpoint": ms.Endpoint, "admin_token_hint": ms.AdminTokenHint,
		"admin_user_id": ms.AdminUserId, "quota_per_unit": ms.QuotaPerUnit,
		"last_checked_at": ms.LastCheckedAt, "last_check_ok": ms.LastCheckOk == 1,
		"last_check_error": ms.LastCheckError,
	})
}

func (s *Server) updateMainSite(c *gin.Context) {
	if !requireSuperAdmin(c) {
		return
	}
	var req struct {
		Endpoint    string `json:"endpoint"`
		AdminToken  string `json:"admin_token"`
		AdminUserId int64  `json:"admin_user_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数错误")
		return
	}
	endpoint := strings.TrimRight(strings.TrimSpace(req.Endpoint), "/")
	if endpoint == "" || (!strings.HasPrefix(endpoint, "http://") && !strings.HasPrefix(endpoint, "https://")) {
		fail(c, http.StatusBadRequest, "endpoint 必须以 http:// 或 https:// 开头")
		return
	}
	ctx := c.Request.Context()
	ms, err := s.Repos.MainSite.Get(ctx)
	if err != nil {
		failErr(c, err)
		return
	}
	ms.Endpoint = endpoint
	ms.AdminUserId = req.AdminUserId
	if tok := strings.TrimSpace(req.AdminToken); tok != "" {
		if !s.Cipher.Ready() {
			fail(c, http.StatusBadRequest, crypto.ErrKeyMissing.Error())
			return
		}
		enc, err := s.Cipher.Encrypt(tok)
		if err != nil {
			failErr(c, err)
			return
		}
		ms.AdminTokenEnc = enc
		ms.AdminTokenHint = crypto.Hint(tok)
	}
	ms.UpdatedAt = time.Now().Unix()
	if err := s.Repos.MainSite.Save(ctx, ms); err != nil {
		failErr(c, err)
		return
	}
	s.audit(c, "main_site.update", "main_site", 1, map[string]any{"endpoint": endpoint, "admin_user_id": req.AdminUserId, "token_rotated": strings.TrimSpace(req.AdminToken) != ""})
	ok(c, gin.H{"endpoint": ms.Endpoint, "admin_token_hint": ms.AdminTokenHint, "admin_user_id": ms.AdminUserId})
}

func (s *Server) testMainSite(c *gin.Context) {
	if !requireSuperAdmin(c) {
		return
	}
	ctx := c.Request.Context()
	cli, err := s.ClientForMainSite(ctx)
	if err != nil {
		failErr(c, err)
		return
	}
	now := time.Now().Unix()
	ms, _ := s.Repos.MainSite.Get(ctx)
	st, err := cli.Status(ctx)
	if err != nil {
		s.markMainSiteCheck(ctx, ms, false, err.Error(), now)
		fail(c, http.StatusBadGateway, "连接失败: "+err.Error())
		return
	}
	self, err := cli.Self(ctx)
	if err != nil {
		s.markMainSiteCheck(ctx, ms, false, err.Error(), now)
		fail(c, http.StatusBadGateway, "身份校验失败: "+err.Error())
		return
	}
	if self.Role < 10 || self.Status == 2 {
		msg := "主站账号权限不足（需要管理员 role>=10 且未禁用）"
		s.markMainSiteCheck(ctx, ms, false, msg, now)
		fail(c, http.StatusBadRequest, msg)
		return
	}
	ms.QuotaPerUnit = int64(st.QuotaPerUnit)
	s.markMainSiteCheck(ctx, ms, true, "", now)
	ok(c, gin.H{
		"ok": true, "version": st.Version, "quota_per_unit": int64(st.QuotaPerUnit),
		"remote_user": gin.H{"id": self.Id, "username": self.Username, "role": self.Role},
	})
}

func (s *Server) markMainSiteCheck(ctx context.Context, ms *model.MainSite, okFlag bool, errMsg string, now int64) {
	if ms == nil {
		return
	}
	ms.LastCheckedAt = now
	if okFlag {
		ms.LastCheckOk = 1
		ms.LastCheckError = ""
	} else {
		ms.LastCheckOk = 0
		ms.LastCheckError = truncate(errMsg, 512)
	}
	ms.UpdatedAt = now
	_ = s.Repos.MainSite.Save(ctx, ms)
}

// ---- 设置 ----

var editableSettings = map[string]string{
	"usage_pull_interval_seconds": "300",
}

func (s *Server) getSettings(c *gin.Context) {
	if !requireSuperAdmin(c) {
		return
	}
	stored, err := s.Repos.Settings.List(c.Request.Context())
	if err != nil {
		failErr(c, err)
		return
	}
	out := map[string]string{}
	for k, def := range editableSettings {
		if v, okv := stored[k]; okv && v != "" {
			out[k] = v
		} else {
			out[k] = def
		}
	}
	ok(c, out)
}

func (s *Server) updateSettings(c *gin.Context) {
	if !requireSuperAdmin(c) {
		return
	}
	var req map[string]string
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数错误")
		return
	}
	ctx := c.Request.Context()
	for k, v := range req {
		if _, allowed := editableSettings[k]; !allowed {
			continue
		}
		v = strings.TrimSpace(v)
		if k == "usage_pull_interval_seconds" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 30 {
				fail(c, http.StatusBadRequest, "usage_pull_interval_seconds 需为 >= 30 的整数")
				return
			}
		}
		if err := s.Repos.Settings.Set(ctx, k, v, time.Now().Unix()); err != nil {
			failErr(c, err)
			return
		}
	}
	s.audit(c, "settings.update", "settings", 0, nil)
	s.getSettings(c)
}

func (s *Server) listSyncJobs(c *gin.Context) {
	offset, limit, page := pageParams(c)
	typ := strings.TrimSpace(c.Query("type"))
	state := strings.TrimSpace(c.Query("state"))
	list, total, err := s.Repos.SyncJobs.List(c.Request.Context(), typ, state, offset, limit)
	if err != nil {
		failErr(c, err)
		return
	}
	ok(c, gin.H{"items": list, "total": total, "page": page, "page_size": limit})
}

func (s *Server) listAuditLogs(c *gin.Context) {
	u := currentUser(c)
	offset, limit, page := pageParams(c)
	f := model.AuditFilter{Action: strings.TrimSpace(c.Query("action")), Offset: offset, Limit: limit}
	if u.Role != model.RoleSuperAdmin {
		f.ActorId = u.Id
	}
	list, total, err := s.Repos.Audits.List(c.Request.Context(), f)
	if err != nil {
		failErr(c, err)
		return
	}
	ok(c, gin.H{"items": list, "total": total, "page": page, "page_size": limit})
}
