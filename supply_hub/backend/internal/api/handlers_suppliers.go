package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"api-supply-hub/backend/internal/auth"
	"api-supply-hub/backend/internal/model"
)

func (s *Server) listSuppliers(c *gin.Context) {
	u := currentUser(c)
	ctx := c.Request.Context()
	f := model.UserFilter{Limit: 100, Offset: 0}
	switch u.Role {
	case model.RoleSuperAdmin:
		// 全部
	case model.RoleSupplierL1:
		f.RootL1Id = u.Id
	case model.RoleSupplierL2:
		f.Role = model.RoleSupplierL2
		f.ParentId = u.ParentId
		f.Keyword = u.Username
	default:
		fail(c, http.StatusForbidden, auth.ErrForbidden.Error())
		return
	}
	if kw := strings.TrimSpace(c.Query("keyword")); kw != "" {
		f.Keyword = kw
	}
	list, total, err := s.Repos.Users.List(ctx, f)
	if err != nil {
		failErr(c, err)
		return
	}
	// 二级账号只看自己
	if u.Role == model.RoleSupplierL2 {
		me, _ := s.Repos.Users.GetByID(ctx, u.Id)
		list = []*model.User{}
		if me != nil {
			list = append(list, me)
		}
		total = int64(len(list))
	}
	items := make([]userViewT, 0, len(list))
	for _, x := range list {
		items = append(items, userView(x))
	}
	ok(c, gin.H{"items": items, "total": total})
}

func (s *Server) createSupplier(c *gin.Context) {
	u := currentUser(c)
	var req struct {
		Username    string `json:"username"`
		DisplayName string `json:"display_name"`
		Role        string `json:"role"`
		ParentId    int64  `json:"parent_id"`
		Remark      string `json:"remark"`
		Password    string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数错误")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if len(req.Username) < 3 {
		fail(c, http.StatusBadRequest, "用户名至少 3 位")
		return
	}
	role := req.Role
	parentId := req.ParentId
	rootL1Id := int64(0)
	switch u.Role {
	case model.RoleSuperAdmin:
		if role == "" {
			role = model.RoleSupplierL1
		}
		if role != model.RoleSupplierL1 && role != model.RoleSupplierL2 {
			fail(c, http.StatusBadRequest, "只能创建一级或二级供应商")
			return
		}
		if role == model.RoleSupplierL1 {
			parentId = 0
			rootL1Id = 0
		} else {
			if parentId <= 0 {
				fail(c, http.StatusBadRequest, "创建二级供应商需指定一级供应商 parent_id")
				return
			}
			parent, err := s.Repos.Users.GetByID(c.Request.Context(), parentId)
			if err != nil || parent.Role != model.RoleSupplierL1 {
				fail(c, http.StatusBadRequest, "parent_id 不是有效的一级供应商")
				return
			}
			rootL1Id = parent.Id
		}
	case model.RoleSupplierL1:
		role = model.RoleSupplierL2
		parentId = u.Id
		rootL1Id = u.Id
	default:
		fail(c, http.StatusForbidden, "只有超管或一级供应商可以创建供应商")
		return
	}
	ctx := c.Request.Context()
	if n, _ := s.Repos.Users.CountByUsername(ctx, req.Username); n > 0 {
		fail(c, http.StatusConflict, "用户名已存在")
		return
	}
	password := req.Password
	if len(password) < 8 {
		password = auth.RandomPassword()
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		failErr(c, err)
		return
	}
	now := time.Now().Unix()
	nu := &model.User{
		Username: req.Username, PasswordHash: hash, DisplayName: strings.TrimSpace(req.DisplayName),
		Role: role, ParentId: parentId, RootL1Id: rootL1Id, Status: model.StatusEnabled,
		Remark: strings.TrimSpace(req.Remark), CreatedBy: u.Id, CreatedAt: now, UpdatedAt: now,
	}
	if nu.DisplayName == "" {
		nu.DisplayName = nu.Username
	}
	if err := s.Repos.Users.Create(ctx, nu); err != nil {
		failErr(c, err)
		return
	}
	s.audit(c, "supplier.create", "user", nu.Id, map[string]any{"username": nu.Username, "role": nu.Role, "parent_id": nu.ParentId})
	ok(c, gin.H{"user": userView(nu), "initial_password": password})
}

func (s *Server) updateSupplier(c *gin.Context) {
	id, okID := pathID(c)
	if !okID {
		return
	}
	target, err := s.Repos.Users.GetByID(c.Request.Context(), id)
	if err != nil {
		fail(c, http.StatusNotFound, "供应商不存在")
		return
	}
	if !s.canManageUser(currentUser(c), target) {
		fail(c, http.StatusForbidden, auth.ErrForbidden.Error())
		return
	}
	var req struct {
		DisplayName string `json:"display_name"`
		Remark      string `json:"remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数错误")
		return
	}
	target.DisplayName = strings.TrimSpace(req.DisplayName)
	target.Remark = strings.TrimSpace(req.Remark)
	target.UpdatedAt = time.Now().Unix()
	if err := s.Repos.Users.Update(c.Request.Context(), target); err != nil {
		failErr(c, err)
		return
	}
	ok(c, userView(target))
}

func (s *Server) setSupplierStatus(c *gin.Context) {
	id, okID := pathID(c)
	if !okID {
		return
	}
	target, err := s.Repos.Users.GetByID(c.Request.Context(), id)
	if err != nil {
		fail(c, http.StatusNotFound, "供应商不存在")
		return
	}
	if target.Id == currentUser(c).Id {
		fail(c, http.StatusBadRequest, "不能停用自己")
		return
	}
	if !s.canManageUser(currentUser(c), target) {
		fail(c, http.StatusForbidden, auth.ErrForbidden.Error())
		return
	}
	var req struct {
		Status int `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || (req.Status != model.StatusEnabled && req.Status != model.StatusDisabled) {
		fail(c, http.StatusBadRequest, "status 只能为 1 或 2")
		return
	}
	if err := s.Repos.Users.SetStatus(c.Request.Context(), id, req.Status, time.Now().Unix()); err != nil {
		failErr(c, err)
		return
	}
	s.audit(c, "supplier.status", "user", id, map[string]any{"status": req.Status})
	ok(c, gin.H{"id": id, "status": req.Status})
}

func (s *Server) resetSupplierPassword(c *gin.Context) {
	id, okID := pathID(c)
	if !okID {
		return
	}
	target, err := s.Repos.Users.GetByID(c.Request.Context(), id)
	if err != nil {
		fail(c, http.StatusNotFound, "供应商不存在")
		return
	}
	if !s.canManageUser(currentUser(c), target) {
		fail(c, http.StatusForbidden, auth.ErrForbidden.Error())
		return
	}
	pw := auth.RandomPassword()
	hash, err := auth.HashPassword(pw)
	if err != nil {
		failErr(c, err)
		return
	}
	if err := s.Repos.Users.SetPassword(c.Request.Context(), id, hash, time.Now().Unix()); err != nil {
		failErr(c, err)
		return
	}
	_ = s.Repos.Sessions.DeleteByUserId(c.Request.Context(), id)
	s.audit(c, "supplier.reset_password", "user", id, nil)
	ok(c, gin.H{"initial_password": pw})
}

// canManageUser 校验当前用户能否管理目标账号。
func (s *Server) canManageUser(actor, target *model.User) bool {
	if actor == nil || target == nil {
		return false
	}
	if actor.Role == model.RoleSuperAdmin {
		return target.Role != model.RoleSuperAdmin
	}
	if actor.Role == model.RoleSupplierL1 {
		return target.Role == model.RoleSupplierL2 && target.ParentId == actor.Id
	}
	return false
}

var _ = errors.New
