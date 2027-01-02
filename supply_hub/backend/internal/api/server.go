package api

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"api-supply-hub/backend/internal/auth"
	"api-supply-hub/backend/internal/channel"
	"api-supply-hub/backend/internal/config"
	"api-supply-hub/backend/internal/crypto"
	"api-supply-hub/backend/internal/mainsite"
	"api-supply-hub/backend/internal/model"
	"api-supply-hub/backend/internal/store/sqlite"
	"api-supply-hub/backend/internal/usage"
)

// Server 持有 API 层依赖。
type Server struct {
	Cfg     *config.Config
	Repos   *sqlite.Repos
	Auth    *auth.Service
	Channel *channel.Service
	Usage   *usage.Service
	Cipher  *crypto.Cipher

	// ClientForMainSite 读取当前主站配置并构造客户端（解密 token）。
	ClientForMainSite func(ctx context.Context) (*mainsite.Client, error)
}

func (s *Server) Router() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Next()
	})
	api := r.Group("/api")
	api.GET("/health", func(c *gin.Context) { ok(c, gin.H{"status": "ok"}) })

	authGroup := api.Group("/auth")
	authGroup.POST("/login", s.handleLogin)
	authGroup.POST("/logout", s.handleLogout)

	authed := api.Group("")
	authed.Use(s.authMiddleware())
	{
		authed.GET("/auth/me", s.handleMe)
		authed.POST("/auth/change-password", s.handleChangePassword)

		// 供应商
		authed.GET("/suppliers", s.listSuppliers)
		authed.POST("/suppliers", s.createSupplier)
		authed.PUT("/suppliers/:id", s.updateSupplier)
		authed.POST("/suppliers/:id/status", s.setSupplierStatus)
		authed.POST("/suppliers/:id/reset-password", s.resetSupplierPassword)

		// 渠道
		authed.GET("/channels", s.listChannels)
		authed.GET("/channel-models", s.channelTypeModels)
		authed.POST("/channels", s.createChannel)
		authed.GET("/channels/:id", s.getChannel)
		authed.PUT("/channels/:id", s.updateChannel)
		authed.DELETE("/channels/:id", s.deleteChannel)
		authed.POST("/channels/:id/test", s.testChannel)
		authed.GET("/channels/:id/tests", s.listChannelTests)
		authed.POST("/channels/:id/push", s.pushChannel)
		authed.POST("/channels/:id/status", s.setChannelStatus)
		authed.GET("/channels/:id/push-jobs", s.listChannelPushJobs)
		authed.POST("/push-jobs/:id/retry", s.retryPushJob)

		// 账单
		authed.GET("/usage/summary", s.usageSummary)
		authed.GET("/usage/deltas", s.usageDeltas)
		authed.GET("/usage/issues", s.usageIssues)
		authed.POST("/usage/issues/:id/resolve", s.resolveUsageIssue)
		authed.POST("/usage/pull", s.pullUsage)

		// 概览
		authed.GET("/overview", s.overview)

		// 主站与设置
		authed.GET("/main-site", s.getMainSite)
		authed.PUT("/main-site", s.updateMainSite)
		authed.POST("/main-site/test", s.testMainSite)
		authed.GET("/settings", s.getSettings)
		authed.PUT("/settings", s.updateSettings)

		// 任务与审计
		authed.GET("/sync-jobs", s.listSyncJobs)
		authed.GET("/audit-logs", s.listAuditLogs)
	}
	if s.Cfg != nil && s.Cfg.WebDist != "" {
		if info, err := os.Stat(s.Cfg.WebDist); err == nil && info.IsDir() {
			s.mountWeb(r)
		}
	}
	return r
}

// mountWeb 托管前端构建产物（SPA 回退到 index.html），/api 前缀不拦截。
func (s *Server) mountWeb(r *gin.Engine) {
	root := http.Dir(s.Cfg.WebDist)
	fs := http.FileServer(root)
	r.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") || c.Request.URL.Path == "/api" {
			fail(c, http.StatusNotFound, "接口不存在")
			return
		}
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			c.Status(http.StatusMethodNotAllowed)
			return
		}
		p := strings.TrimPrefix(path.Clean(c.Request.URL.Path), "/")
		if p != "" && p != "." {
			if f, err := root.Open(p); err == nil {
				st, serr := f.Stat()
				_ = f.Close()
				if serr == nil && !st.IsDir() {
					fs.ServeHTTP(c.Writer, c.Request)
					return
				}
			}
		}
		c.Header("Cache-Control", "no-cache")
		c.File(path.Join(s.Cfg.WebDist, "index.html"))
	})
}

// ---- 响应封装 ----

func ok(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": data})
}

func fail(c *gin.Context, status int, msg string) {
	c.JSON(status, gin.H{"success": false, "message": msg})
}

func failErr(c *gin.Context, err error) {
	if err == nil {
		ok(c, nil)
		return
	}
	status := http.StatusBadRequest
	if errors.Is(err, auth.ErrForbidden) {
		status = http.StatusForbidden
	}
	fail(c, status, err.Error())
}

// ---- 认证中间件 ----

func bearerToken(c *gin.Context) string {
	h := c.GetHeader("Authorization")
	if strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	if cookie, err := c.Cookie("supply_session"); err == nil {
		return cookie
	}
	return ""
}

func (s *Server) authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := bearerToken(c)
		u, err := s.Auth.UserByToken(c.Request.Context(), token)
		if err != nil || u == nil {
			fail(c, http.StatusUnauthorized, "未登录或会话已过期")
			c.Abort()
			return
		}
		if u.Status != model.StatusEnabled {
			fail(c, http.StatusForbidden, "账号已停用")
			c.Abort()
			return
		}
		c.Set("user", u)
		c.Set("token", token)
		c.Next()
	}
}

func currentUser(c *gin.Context) *model.User {
	v, _ := c.Get("user")
	if u, ok := v.(*model.User); ok {
		return u
	}
	return nil
}

func requireSuperAdmin(c *gin.Context) bool {
	u := currentUser(c)
	if u == nil || u.Role != model.RoleSuperAdmin {
		fail(c, http.StatusForbidden, auth.ErrForbidden.Error())
		return false
	}
	return true
}

func pathID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(c, http.StatusBadRequest, "无效的 id")
		return 0, false
	}
	return id, true
}

func pageParams(c *gin.Context) (offset, limit, page int) {
	page, _ = strconv.Atoi(c.DefaultQuery("p", "1"))
	if page < 1 {
		page = 1
	}
	limit, _ = strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return (page - 1) * limit, limit, page
}

func boolFromQuery(q string) bool {
	q = strings.ToLower(strings.TrimSpace(q))
	return q == "1" || q == "true" || q == "yes"
}

var _ = time.Now
