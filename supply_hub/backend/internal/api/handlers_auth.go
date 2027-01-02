package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"api-supply-hub/backend/internal/crypto"
	"api-supply-hub/backend/internal/model"
)

func (s *Server) handleLogin(c *gin.Context) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数错误")
		return
	}
	u, token, err := s.Auth.Login(c.Request.Context(), req.Username, req.Password, c.ClientIP(), c.Request.UserAgent())
	_ = strings.TrimSpace
	if err != nil {
		fail(c, http.StatusUnauthorized, err.Error())
		return
	}
	c.SetSameSite(http.SameSiteLaxMode)
	// 7 天会话 Cookie；HTTPS 部署时由反代/配置决定 Secure，一期先不强制 Secure 以便内网 HTTP 联调。
	c.SetCookie("supply_session", token, int((7 * 24 * time.Hour).Seconds()), "/", "", false, true)
	c.Set("user", u)
	s.audit(c, "auth.login", "user", u.Id, map[string]any{"username": u.Username})
	ok(c, gin.H{"token": token, "user": userView(u)})
}

func (s *Server) handleLogout(c *gin.Context) {
	token := bearerToken(c)
	_ = s.Auth.Logout(c.Request.Context(), token)
	c.SetCookie("supply_session", "", -1, "/", "", false, true)
	ok(c, nil)
}

func (s *Server) handleMe(c *gin.Context) {
	ok(c, userView(currentUser(c)))
}

func (s *Server) handleChangePassword(c *gin.Context) {
	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数错误")
		return
	}
	u := currentUser(c)
	if err := s.Auth.ChangePassword(c.Request.Context(), u, req.OldPassword, req.NewPassword); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	s.audit(c, "auth.change_password", "user", u.Id, nil)
	ok(c, nil)
}

type userViewT struct {
	Id          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	ParentId    int64  `json:"parent_id"`
	RootL1Id    int64  `json:"root_l1_id"`
	Status      int    `json:"status"`
	Remark      string `json:"remark"`
	CreatedAt   int64  `json:"created_at"`
}

func userView(u *model.User) userViewT {
	if u == nil {
		return userViewT{}
	}
	return userViewT{
		Id: u.Id, Username: u.Username, DisplayName: u.DisplayName, Role: u.Role,
		ParentId: u.ParentId, RootL1Id: u.RootL1Id, Status: u.Status, Remark: u.Remark, CreatedAt: u.CreatedAt,
	}
}

// audit 写入审计日志（detail 中的敏感字段由调用方保证已脱敏）。
func (s *Server) audit(c *gin.Context, action, targetType string, targetId int64, detail map[string]any) {
	if s.Repos == nil || s.Repos.Audits == nil {
		return
	}
	var actor int64
	if u := currentUser(c); u != nil {
		actor = u.Id
	}
	raw, _ := jsonMarshal(detail)
	_ = s.Repos.Audits.Insert(context.Background(), &model.AuditLog{
		ActorId: actor, Action: action, TargetType: targetType, TargetId: targetId,
		Detail: string(raw), Ip: c.ClientIP(), CreatedAt: time.Now().Unix(),
	})
}

var _ = crypto.Hint
