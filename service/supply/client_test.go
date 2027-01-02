package supply

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeUpstream struct {
	mux      *http.ServeMux
	server   *httptest.Server
	lastPath string
	authHdr  string
	userHdr  string
}

func newFakeUpstream(t *testing.T) *fakeUpstream {
	t.Helper()
	f := &fakeUpstream{mux: http.NewServeMux()}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.lastPath = r.URL.Path
		f.authHdr = r.Header.Get("Authorization")
		f.userHdr = r.Header.Get("New-Api-User")
		f.mux.ServeHTTP(w, r)
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeUpstream) client(t *testing.T, token string, userId int64) *UpstreamClient {
	t.Helper()
	c, err := NewUpstreamClient(UpstreamClientConfig{
		Endpoint:         f.server.URL,
		Token:            token,
		UserIdHeader:     userId,
		SkipEndpointRule: true,
	})
	require.NoError(t, err)
	return c
}

func (f *fakeUpstream) json(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func TestClientSelfAndStatus(t *testing.T) {
	f := newFakeUpstream(t)
	f.mux.HandleFunc("/api/user/self", func(w http.ResponseWriter, r *http.Request) {
		f.json(w, 200, map[string]any{"success": true, "data": map[string]any{"id": 1, "username": "root", "role": 100, "status": 1}})
	})
	f.mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		f.json(w, 200, map[string]any{"success": true, "data": map[string]any{"version": "v1", "quota_per_unit": 500000}})
	})
	c := f.client(t, "tok", 1)
	self, err := c.Self(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(1), self.Id)
	assert.Equal(t, "root", self.Username)
	assert.Equal(t, 100, self.Role)
	assert.Equal(t, "Bearer tok", f.authHdr)
	assert.Equal(t, "1", f.userHdr)

	st, err := c.Status(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(500000), st.QuotaPerUnit)
	assert.Equal(t, "500000", st.QuotaPerUnitRaw)
}

func TestClientStatusQuotaPerUnitInvalid(t *testing.T) {
	cases := []struct {
		name string
		body any
		raw  string
	}{
		{"float", 1000.5, "1000.5"},
		{"string float", "1000.5", "1000.5"},
		{"zero", 0, "0"},
		{"negative", -1, "-1"},
		{"missing", nil, ""},
		{"too large", 1e13, "10000000000000"},
		{"non numeric", "abc", "abc"},
		{"integral float", 500000.0, "500000"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeUpstream(t)
			data := map[string]any{"version": "v1"}
			if tc.body != nil {
				data["quota_per_unit"] = tc.body
			}
			f.mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
				f.json(w, 200, map[string]any{"success": true, "data": data})
			})
			c := f.client(t, "tok", 1)
			st, err := c.Status(context.Background())
			if tc.name == "integral float" {
				require.NoError(t, err)
				assert.Equal(t, int64(500000), st.QuotaPerUnit)
				return
			}
			require.Error(t, err)
			assert.ErrorIs(t, err, ErrUpstreamUnitInvalid)
			var ue *UnitInvalidError
			assert.ErrorAs(t, err, &ue)
			assert.Equal(t, tc.raw, ue.Raw)
			assert.Contains(t, ue.Error(), "quota_per_unit")
		})
	}
}

func TestClientErrorClassification(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		kind   error
	}{
		{"401", 401, `{"success":false,"message":"unauthorized"}`, ErrUpstreamAuth},
		{"403", 403, `{"success":false,"message":"forbidden"}`, ErrUpstreamAuth},
		{"404", 404, `{"success":false,"message":"not found"}`, ErrUpstreamNotFound},
		{"429", 429, `{"success":false,"message":"slow down"}`, ErrUpstreamRateLimited},
		{"500", 500, `{"success":false,"message":"boom"}`, ErrUpstreamServer},
		{"405", 405, `{"success":false,"message":"method not allowed"}`, ErrUpstreamUnsupported},
		{"html 200", 200, `<html>login</html>`, ErrUpstreamUnsupported},
		{"online success false 401-style", 200, `{"success":false,"message":"无权进行此操作，未提供 New-Api-User"}`, ErrUpstreamAuth},
		{"success false generic", 200, `{"success":false,"message":"渠道不存在"}`, ErrUpstreamBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeUpstream(t)
			f.mux.HandleFunc("/api/user/self", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if tc.name == "html 200" {
					w.Header().Set("Content-Type", "text/html")
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})
			c := f.client(t, "tok", 1)
			_, err := c.Self(context.Background())
			require.Error(t, err)
			assert.ErrorIs(t, err, tc.kind, "err=%v", err)
		})
	}
}

func TestClientSearchChannelsPaginationAndParsing(t *testing.T) {
	f := newFakeUpstream(t)
	f.mux.HandleFunc("/api/channel/search", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "2", r.URL.Query().Get("p"))
		assert.Equal(t, "2", r.URL.Query().Get("page_size"))
		f.json(w, 200, map[string]any{"success": true, "data": map[string]any{
			"items": []map[string]any{
				{"id": 3, "name": "c3", "status": 1, "used_quota": 300, "models": "m1,m2", "group": "default", "created_time": 123},
				{"id": 4, "name": "c4", "status": 2, "used_quota": 400},
			},
			"total": 4,
		}})
	})
	c := f.client(t, "tok", 1)
	items, total, err := c.SearchChannels(context.Background(), 2, 2, "")
	require.NoError(t, err)
	assert.Equal(t, 4, total)
	require.Len(t, items, 2)
	assert.Equal(t, int64(3), items[0].Id)
	assert.Equal(t, "m1,m2", items[0].Models)
	assert.Equal(t, "default", items[0].Group)
	assert.Equal(t, int64(123), items[0].CreatedTime)
}

func TestClientCreateChannelAndResolveByName(t *testing.T) {
	var created bool
	var channelBody map[string]any
	f := newFakeUpstream(t)
	f.mux.HandleFunc("/api/channel/", func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		var req struct {
			Mode    string         `json:"mode"`
			Channel map[string]any `json:"channel"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		assert.Equal(t, "single", req.Mode)
		channelBody = req.Channel
		created = true
		f.json(w, 200, map[string]any{"success": true, "message": ""})
	})
	f.mux.HandleFunc("/api/channel/search", func(w http.ResponseWriter, r *http.Request) {
		assert.True(t, created)
		assert.Equal(t, "supply-u-1", r.URL.Query().Get("keyword"))
		f.json(w, 200, map[string]any{"success": true, "data": map[string]any{
			"items": []map[string]any{
				{"id": 9, "name": "supply-u-1", "created_time": 2000},
				{"id": 10, "name": "other", "created_time": 2000},
			},
			"total": 2,
		}})
	})
	f.mux.HandleFunc("/api/channel/9", func(w http.ResponseWriter, r *http.Request) {
		f.json(w, 200, map[string]any{"success": true, "data": map[string]any{"id": 9, "name": "supply-u-1", "status": 1}})
	})
	c := f.client(t, "tok", 1)
	err := c.CreateChannel(context.Background(), CreateChannelRequest{
		Name: "supply-u-1", Key: "sk-up", Type: 1, Models: "gpt-4o", Group: "default", Setting: `{"proxy":"http://p:1"}`,
	})
	require.NoError(t, err)
	assert.Equal(t, float64(1), channelBody["type"])
	assert.Equal(t, "sk-up", channelBody["key"])
	assert.Equal(t, `{"proxy":"http://p:1"}`, channelBody["setting"])

	// 模拟 ProvisionBinding 的名称回读解析
	items, _, err := c.SearchChannels(context.Background(), 1, 20, "supply-u-1")
	require.NoError(t, err)
	var matched []RemoteChannel
	for _, it := range items {
		if it.Name == "supply-u-1" && it.CreatedTime >= 2000-120 {
			matched = append(matched, it)
		}
	}
	require.Len(t, matched, 1)
	assert.Equal(t, int64(9), matched[0].Id)
	ch, err := c.GetChannel(context.Background(), 9)
	require.NoError(t, err)
	assert.Equal(t, 1, ch.Status)
}

func TestClientSetChannelStatusFallback(t *testing.T) {
	f := newFakeUpstream(t)
	postCalled := false
	putCalled := false
	f.mux.HandleFunc("/api/channel/9/status", func(w http.ResponseWriter, r *http.Request) {
		postCalled = true
		w.WriteHeader(http.StatusNotFound)
		f.json(w, 404, map[string]any{"success": false, "message": "not found"})
	})
	f.mux.HandleFunc("/api/channel/", func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPut, r.Method)
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, float64(9), body["id"])
		assert.Equal(t, float64(2), body["status"])
		putCalled = true
		f.json(w, 200, map[string]any{"success": true})
	})
	c := f.client(t, "tok", 1)
	err := c.SetChannelStatus(context.Background(), 9, 2)
	require.NoError(t, err)
	assert.True(t, postCalled)
	assert.True(t, putCalled)
}

func TestClientUserGroupsAndModelsFallback(t *testing.T) {
	f := newFakeUpstream(t)
	f.mux.HandleFunc("/api/user/self/groups", func(w http.ResponseWriter, r *http.Request) {
		f.json(w, 404, map[string]any{"success": false, "message": "not found"})
	})
	f.mux.HandleFunc("/api/group/", func(w http.ResponseWriter, r *http.Request) {
		f.json(w, 200, map[string]any{"success": true, "data": []string{"default", "vip"}})
	})
	f.mux.HandleFunc("/api/channel/models_enabled", func(w http.ResponseWriter, r *http.Request) {
		f.json(w, 404, map[string]any{"success": false, "message": "not found"})
	})
	f.mux.HandleFunc("/api/channel/models", func(w http.ResponseWriter, r *http.Request) {
		f.json(w, 200, map[string]any{"success": true, "data": []map[string]any{{"id": "gpt-4o"}, {"id": "claude-3"}}})
	})
	c := f.client(t, "tok", 1)
	groups, err := c.UserGroups(context.Background())
	require.NoError(t, err)
	require.Len(t, groups, 2)
	models, err := c.ModelsEnabled(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []string{"gpt-4o", "claude-3"}, models)
}

func TestNormalizeEndpoint(t *testing.T) {
	_, err := NormalizeEndpoint("https://example.com/", false)
	require.NoError(t, err)
	ep, err := NormalizeEndpoint("https://example.com/", false)
	require.NoError(t, err)
	assert.Equal(t, "https://example.com", ep)
	ep, err = NormalizeEndpoint("HTTPS://Example.COM:8443", false)
	require.NoError(t, err)
	assert.Equal(t, "https://example.com:8443", ep)

	_, err = NormalizeEndpoint("http://example.com", false)
	assert.Error(t, err)
	_, err = NormalizeEndpoint("https://user:pass@example.com", false)
	assert.Error(t, err)
	_, err = NormalizeEndpoint("https://example.com/api", false)
	assert.Error(t, err)
	_, err = NormalizeEndpoint("https://example.com?a=1", false)
	assert.Error(t, err)
	_, err = NormalizeEndpoint("https://192.168.1.10", false)
	assert.Error(t, err)
	_, err = NormalizeEndpoint("https://localhost:3000", false)
	assert.Error(t, err)
	ep, err = NormalizeEndpoint("http://127.0.0.1:3000", true)
	require.NoError(t, err)
	assert.Equal(t, "http://127.0.0.1:3000", ep)
	_, err = NormalizeEndpoint("ftp://example.com", false)
	assert.Error(t, err)
}

func TestFetchAllChannelsPaginates(t *testing.T) {
	f := newFakeUpstream(t)
	pages := map[string][]map[string]any{
		"1": {{"id": 1, "name": "a"}, {"id": 2, "name": "b"}},
		"2": {{"id": 3, "name": "c"}},
	}
	f.mux.HandleFunc("/api/channel/search", func(w http.ResponseWriter, r *http.Request) {
		items := pages[r.URL.Query().Get("p")]
		f.json(w, 200, map[string]any{"success": true, "data": map[string]any{"items": items, "total": 3}})
	})
	c := f.client(t, "tok", 1)
	all, err := FetchAllChannels(context.Background(), c, 2)
	require.NoError(t, err)
	require.Len(t, all, 3)
}

func TestRedactErrorTruncates(t *testing.T) {
	long := make([]byte, 700)
	for i := range long {
		long[i] = 'x'
	}
	msg := RedactError(wrapUpstreamErr(ErrUpstreamServer, 500, string(long)))
	assert.LessOrEqual(t, len(msg), 520)
	assert.NotContains(t, msg, "tok")
}

func TestClientDialBlocksHostnameResolvingToPrivate(t *testing.T) {
	// "localhost." 带尾点会绕过 NormalizeEndpoint 的字面量判断，但解析结果是回环地址，
	// 必须在建连阶段被拦截。
	c, err := NewUpstreamClient(UpstreamClientConfig{
		Endpoint: "https://localhost.",
		Token:    "tok",
		Timeout:  3 * time.Second,
	})
	require.NoError(t, err)
	tr, ok := c.httpClient.Transport.(*http.Transport)
	require.True(t, ok)
	_, err = tr.DialContext(context.Background(), "tcp", "localhost.:443")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "内网或回环")

	_, err = c.Self(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrUpstreamNetwork)

	// 开启 allow_private_upstream 后不再安装该拦截（正常走系统拨号）。
	c2, err := NewUpstreamClient(UpstreamClientConfig{
		Endpoint:     "https://localhost.:3000",
		Token:        "tok",
		AllowPrivate: true,
	})
	require.NoError(t, err)
	tr2, ok := c2.httpClient.Transport.(*http.Transport)
	require.True(t, ok)
	assert.Nil(t, tr2.DialContext)
}
