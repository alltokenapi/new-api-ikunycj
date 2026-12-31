package router

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSupplyRoutesRegisterWithoutConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	api := engine.Group("/api")
	require.NotPanics(t, func() {
		registerSupplyRoutes(api)
	})

	routes := engine.Routes()
	type key struct{ method, path string }
	seen := make(map[key]bool, len(routes))
	for _, r := range routes {
		k := key{r.Method, r.Path}
		assert.False(t, seen[k], "duplicate route %s %s", r.Method, r.Path)
		seen[k] = true
	}
	expected := []key{
		{http.MethodGet, "/api/supply/upstreams"},
		{http.MethodPost, "/api/supply/upstreams"},
		{http.MethodGet, "/api/supply/upstreams/:id"},
		{http.MethodPut, "/api/supply/upstreams/:id"},
		{http.MethodDelete, "/api/supply/upstreams/:id"},
		{http.MethodPost, "/api/supply/upstreams/:id/test"},
		{http.MethodPost, "/api/supply/upstreams/:id/sync"},
		{http.MethodGet, "/api/supply/upstreams/:id/catalog"},
		{http.MethodGet, "/api/supply/sync-jobs"},
		{http.MethodGet, "/api/supply/bindings"},
		{http.MethodPost, "/api/supply/bindings"},
		{http.MethodPost, "/api/supply/bindings/provision"},
		{http.MethodPost, "/api/supply/bindings/:id/switch"},
		{http.MethodPost, "/api/supply/bindings/:id/assign"},
		{http.MethodPost, "/api/supply/bindings/:id/archive"},
		{http.MethodPost, "/api/supply/bindings/:id/restore"},
		{http.MethodPost, "/api/supply/bindings/:id/reconcile"},
		{http.MethodGet, "/api/supply/usage/summary"},
		{http.MethodGet, "/api/supply/usage/deltas"},
		{http.MethodGet, "/api/supply/usage/readings"},
		{http.MethodGet, "/api/supply/usage/issues"},
		{http.MethodPost, "/api/supply/usage/issues/:id/resolve"},
		{http.MethodGet, "/api/supply/suppliers"},
		{http.MethodPost, "/api/supply/suppliers"},
		{http.MethodDelete, "/api/supply/suppliers"},
		{http.MethodGet, "/api/supply/settings"},
		{http.MethodPut, "/api/supply/settings"},
		{http.MethodGet, "/api/supply/model-gaps"},
		{http.MethodGet, "/api/supply/audit-logs"},
	}
	for _, k := range expected {
		assert.True(t, seen[k], "missing route %s %s", k.method, k.path)
	}
}
