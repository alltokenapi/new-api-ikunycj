package api

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	"api-supply-hub/backend/internal/model"
)

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// visibleOwnerIds 返回当前用户可见的归属 id 列表；返回 nil 表示不过滤（超管）。
func visibleOwnerIds(u *model.User, all func() ([]*model.User, error)) ([]int64, error) {
	if u.Role == model.RoleSuperAdmin {
		return nil, nil
	}
	if u.Role == model.RoleSupplierL2 {
		return []int64{u.Id}, nil
	}
	// 一级：自己 + 下属二级
	list, err := all()
	if err != nil {
		return nil, err
	}
	ids := []int64{u.Id}
	for _, x := range list {
		if x.ParentId == u.Id && x.Role == model.RoleSupplierL2 {
			ids = append(ids, x.Id)
		}
	}
	return ids, nil
}

func parseOptionalInt64(s string) int64 {
	n, err := parseInt64(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return n
}

func parseInt64(s string) (int64, error) {
	var n int64
	if s == "" {
		return 0, errors.New("empty")
	}
	_, err := fmtSscan(s, &n)
	return n, err
}

func fmtSscan(s string, out *int64) (int, error) {
	var neg bool
	var val int64
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if i == 0 && ch == '-' {
			neg = true
			continue
		}
		if ch < '0' || ch > '9' {
			return 0, errors.New("not a number")
		}
		val = val*10 + int64(ch-'0')
	}
	if neg {
		val = -val
	}
	*out = val
	return 1, nil
}

var _ = gin.Context{}

func contextBackground() context.Context { return context.Background() }
