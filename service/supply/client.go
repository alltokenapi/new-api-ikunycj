package supply

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
)

const (
	upstreamMaxBodyBytes  = 16 << 20 // 16MB
	upstreamMaxErrorChars = 512
	upstreamMaxRedirects  = 2
	upstreamMaxPerUnit    = int64(1_000_000_000_000) // 1e12，防止换算金额溢出
)

// ---- 错误分类 ----

var (
	ErrUpstreamAuth        = errors.New("upstream auth failed")
	ErrUpstreamNotFound    = errors.New("upstream not found")
	ErrUpstreamRateLimited = errors.New("upstream rate limited")
	ErrUpstreamNetwork     = errors.New("upstream network error")
	ErrUpstreamServer      = errors.New("upstream server error")
	ErrUpstreamUnsupported = errors.New("upstream unsupported")
	ErrUpstreamBadRequest  = errors.New("upstream bad request")
	ErrUpstreamUnitInvalid = errors.New("upstream quota_per_unit invalid")
)

// UpstreamError 描述一次上游调用的失败，Kind 用于 errors.Is 分类。
type UpstreamError struct {
	Kind    error
	Status  int
	Message string
}

func (e *UpstreamError) Error() string {
	msg := strings.TrimSpace(e.Message)
	if len(msg) > upstreamMaxErrorChars {
		msg = msg[:upstreamMaxErrorChars] + "..."
	}
	if msg == "" {
		if e.Status > 0 {
			return fmt.Sprintf("%v (HTTP %d)", e.Kind, e.Status) //nolint:govet
		}
		return e.Kind.Error()
	}
	if e.Status > 0 {
		return fmt.Sprintf("%v (HTTP %d): %s", e.Kind, e.Status, msg)
	}
	return fmt.Sprintf("%v: %s", e.Kind, msg)
}

func (e *UpstreamError) Unwrap() error { return e.Kind }

// UnitInvalidError 表示上游 /api/status 返回的 quota_per_unit 不是合法正整数。
type UnitInvalidError struct {
	Raw    string
	Reason string
}

func (e *UnitInvalidError) Error() string {
	return fmt.Sprintf("上游 quota_per_unit 非正整数（当前值: %s, %s），无法换算金额，请先在上游系统设置中改为正整数后重试", e.Raw, e.Reason)
}

func (e *UnitInvalidError) Is(target error) bool { return target == ErrUpstreamUnitInvalid }

func wrapUpstreamErr(kind error, status int, msg string) *UpstreamError {
	return &UpstreamError{Kind: kind, Status: status, Message: msg}
}

// RedactError 返回可落库/展示的错误摘要（≤512 字符，不含 URL query）。
func RedactError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if len(msg) > upstreamMaxErrorChars {
		msg = msg[:upstreamMaxErrorChars] + "..."
	}
	return msg
}

// ---- 端点校验 ----

// NormalizeEndpoint 校验并规范化上游端点：只接受 http(s) origin，无 userinfo/query/fragment/path。
// http 与内网/回环地址仅在 allowPrivate 为 true 时允许。
func NormalizeEndpoint(raw string, allowPrivate bool) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("上游端点不能为空")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("上游端点格式无效: %v", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", errors.New("上游端点必须以 http:// 或 https:// 开头")
	}
	if u.User != nil {
		return "", errors.New("上游端点不能包含用户名或密码")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("上游端点不能包含查询参数或片段")
	}
	if u.Path != "" && u.Path != "/" {
		return "", errors.New("上游端点只能是协议+主机（不含路径）")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return "", errors.New("上游端点缺少主机名")
	}
	privateHost := host == "localhost" || strings.HasSuffix(host, ".localhost")
	if ip := net.ParseIP(host); ip != nil && upstreamIPForbidden(ip) {
		privateHost = true
	}
	if scheme == "http" && !allowPrivate {
		return "", errors.New("上游端点使用 http 明文协议，默认禁止；如确需本地联调，请开启 allow_private_upstream 或设置环境变量 SUPPLY_ALLOW_PRIVATE_UPSTREAM=true")
	}
	if privateHost && !allowPrivate {
		return "", errors.New("上游端点指向内网或回环地址，默认禁止；如确需本地联调，请开启 allow_private_upstream 或设置环境变量 SUPPLY_ALLOW_PRIVATE_UPSTREAM=true")
	}
	return scheme + "://" + strings.ToLower(u.Host), nil
}

// upstreamIPForbidden 判断上游端点 IP 是否属于内网、回环、链路本地或保留地址。
func upstreamIPForbidden(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if common.IsPrivateIP(ip) || ip.IsPrivate() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	_, cgnat, _ := net.ParseCIDR("100.64.0.0/10")
	return cgnat.Contains(ip)
}

// ---- 客户端 ----

// UpstreamClientConfig 构造上游客户端所需的连接参数。
type UpstreamClientConfig struct {
	Endpoint         string
	Token            string
	UserIdHeader     int64
	Timeout          time.Duration
	MinInterval      time.Duration
	AllowPrivate     bool
	MinRequestGapMs  int
	SkipEndpointRule bool // 仅测试内部使用
}

// UpstreamClient 是针对单个上游 new-api 的只读/管理客户端。
type UpstreamClient struct {
	baseURL     string
	token       string
	userId      int64
	httpClient  *http.Client
	minInterval time.Duration

	mu          sync.Mutex
	lastRequest time.Time
}

// NewUpstreamClient 构造客户端；端点校验规则见 NormalizeEndpoint。
func NewUpstreamClient(cfg UpstreamClientConfig) (*UpstreamClient, error) {
	base := cfg.Endpoint
	if !cfg.SkipEndpointRule {
		normalized, err := NormalizeEndpoint(cfg.Endpoint, cfg.AllowPrivate)
		if err != nil {
			return nil, err
		}
		base = normalized
	} else {
		base = strings.TrimRight(cfg.Endpoint, "/")
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	gap := cfg.MinInterval
	if gap <= 0 && cfg.MinRequestGapMs > 0 {
		gap = time.Duration(cfg.MinRequestGapMs) * time.Millisecond
	}
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
		ExpectContinueTimeout: time.Second,
	}
	if !cfg.AllowPrivate && !cfg.SkipEndpointRule {
		// 建连时按解析结果拦截内网/回环地址：覆盖域名指向内网、DNS 重绑定等情况。
		dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
		transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			var dialErr error
			for _, ip := range ips {
				if upstreamIPForbidden(ip.IP) {
					continue
				}
				conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
				if err == nil {
					return conn, nil
				}
				dialErr = err
			}
			if dialErr != nil {
				return nil, dialErr
			}
			return nil, fmt.Errorf("上游域名 %s 解析到内网或回环地址，默认禁止；如确需本地联调，请开启 allow_private_upstream 或设置环境变量 SUPPLY_ALLOW_PRIVATE_UPSTREAM=true", host)
		}
	}
	if common.TLSInsecureSkipVerify {
		transport.TLSClientConfig = common.InsecureTLSConfig
	}
	originHost := ""
	if u, err := url.Parse(base); err == nil {
		originHost = u.Host
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= upstreamMaxRedirects {
				return fmt.Errorf("stopped after %d redirects", upstreamMaxRedirects)
			}
			if originHost != "" && req.URL.Host != originHost {
				return fmt.Errorf("redirect to another host blocked")
			}
			return nil
		},
	}
	return &UpstreamClient{
		baseURL:     base,
		token:       cfg.Token,
		userId:      cfg.UserIdHeader,
		httpClient:  client,
		minInterval: gap,
	}, nil
}

func (c *UpstreamClient) throttle(ctx context.Context) error {
	if c.minInterval <= 0 {
		return nil
	}
	c.mu.Lock()
	wait := time.Until(c.lastRequest.Add(c.minInterval))
	if wait <= 0 {
		c.lastRequest = time.Now()
		c.mu.Unlock()
		return nil
	}
	// 预留下一个时间槽，避免并发调用同时放行
	c.lastRequest = c.lastRequest.Add(c.minInterval)
	c.mu.Unlock()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

type upstreamEnvelope struct {
	Success *bool           `json:"success"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// doJSON 执行一次带鉴权的请求并解析 {success, message, data} 封装。
func (c *UpstreamClient) doJSON(ctx context.Context, method, path string, query url.Values, body any) (json.RawMessage, error) {
	var reqBody io.Reader
	if body != nil {
		raw, err := common.Marshal(body)
		if err != nil {
			return nil, err
		}
		reqBody = bytes.NewReader(raw)
	}
	full := c.baseURL + path
	if len(query) > 0 {
		full += "?" + query.Encode()
	}
	if err := c.throttle(ctx); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, wrapUpstreamErr(ErrUpstreamNetwork, 0, err.Error())
		}
		return nil, wrapUpstreamErr(ErrUpstreamNetwork, 0, err.Error())
	}
	req, err := http.NewRequestWithContext(ctx, method, full, reqBody)
	if err != nil {
		return nil, wrapUpstreamErr(ErrUpstreamNetwork, 0, "构造请求失败")
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if c.userId > 0 {
		req.Header.Set("New-Api-User", strconv.FormatInt(c.userId, 10))
	}
	req.Header.Set("User-Agent", "new-api-supply/"+common.Version)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, wrapUpstreamErr(ErrUpstreamNetwork, 0, "请求超时或已取消")
		}
		return nil, wrapUpstreamErr(ErrUpstreamNetwork, 0, "无法连接上游")
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, upstreamMaxBodyBytes))
	if err != nil {
		return nil, wrapUpstreamErr(ErrUpstreamNetwork, resp.StatusCode, "读取上游响应失败")
	}
	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if resp.StatusCode >= 400 {
		return nil, classifyHTTPError(resp.StatusCode, contentType, raw)
	}
	// 非 JSON（例如 HTML 登录页/404 页面）说明对端不是兼容的 new-api 接口
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		if strings.Contains(contentType, "text/html") || bytes.HasPrefix(trimmed, []byte("<")) {
			return nil, wrapUpstreamErr(ErrUpstreamUnsupported, resp.StatusCode, "上游返回 HTML 页面，接口不兼容或端点配置错误")
		}
		return nil, wrapUpstreamErr(ErrUpstreamUnsupported, resp.StatusCode, "上游响应不是 JSON")
	}
	var env upstreamEnvelope
	if err := common.Unmarshal(trimmed, &env); err != nil {
		return nil, wrapUpstreamErr(ErrUpstreamUnsupported, resp.StatusCode, "上游响应不是合法 JSON")
	}
	if env.Success == nil {
		// 某些老接口只返回 {message, data}；有 message 且无 success 且 data 为空时视为失败
		if env.Message != "" && len(bytes.TrimSpace(env.Data)) == 0 {
			return nil, classifyMessageError(resp.StatusCode, env.Message)
		}
		return env.Data, nil
	}
	if !*env.Success {
		return nil, classifyMessageError(resp.StatusCode, env.Message)
	}
	return env.Data, nil
}

func classifyHTTPError(status int, contentType string, raw []byte) error {
	msg := extractMessage(raw)
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return wrapUpstreamErr(ErrUpstreamAuth, status, msg)
	case status == http.StatusNotFound:
		return wrapUpstreamErr(ErrUpstreamNotFound, status, msg)
	case status == http.StatusTooManyRequests:
		return wrapUpstreamErr(ErrUpstreamRateLimited, status, msg)
	case status == http.StatusMethodNotAllowed || status == http.StatusNotImplemented:
		return wrapUpstreamErr(ErrUpstreamUnsupported, status, msg)
	case status >= 500:
		if isHTMLResponse(contentType, raw) {
			return wrapUpstreamErr(ErrUpstreamUnsupported, status, "上游返回 HTML 页面，接口不兼容或端点配置错误")
		}
		return wrapUpstreamErr(ErrUpstreamServer, status, msg)
	case status >= 400:
		if isHTMLResponse(contentType, raw) {
			return wrapUpstreamErr(ErrUpstreamUnsupported, status, "上游返回 HTML 页面，接口不兼容或端点配置错误")
		}
		// 400 等客户端错误里也可能带鉴权提示
		if looksLikeAuthMessage(msg) {
			return wrapUpstreamErr(ErrUpstreamAuth, status, msg)
		}
		return wrapUpstreamErr(ErrUpstreamBadRequest, status, msg)
	default:
		return wrapUpstreamErr(ErrUpstreamBadRequest, status, msg)
	}
}

func classifyMessageError(status int, message string) error {
	if looksLikeAuthMessage(message) {
		return wrapUpstreamErr(ErrUpstreamAuth, status, message)
	}
	if status == 0 {
		status = http.StatusOK
	}
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return wrapUpstreamErr(ErrUpstreamAuth, status, message)
	case http.StatusNotFound:
		return wrapUpstreamErr(ErrUpstreamNotFound, status, message)
	case http.StatusTooManyRequests:
		return wrapUpstreamErr(ErrUpstreamRateLimited, status, message)
	}
	if status >= 500 {
		return wrapUpstreamErr(ErrUpstreamServer, status, message)
	}
	return wrapUpstreamErr(ErrUpstreamBadRequest, status, message)
}

func isHTMLResponse(contentType string, raw []byte) bool {
	if strings.Contains(contentType, "text/html") {
		return true
	}
	trimmed := bytes.TrimSpace(raw)
	return bytes.HasPrefix(trimmed, []byte("<"))
}

func extractMessage(raw []byte) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return ""
	}
	if trimmed[0] == '{' {
		var env struct {
			Message string `json:"message"`
			Error   string `json:"error"`
		}
		if err := common.Unmarshal(trimmed, &env); err == nil {
			if env.Message != "" {
				return env.Message
			}
			if env.Error != "" {
				return env.Error
			}
		}
	}
	return ""
}

func looksLikeAuthMessage(msg string) bool {
	lower := strings.ToLower(msg)
	keys := []string{
		"access token", "access_token", "unauthorized", "forbidden", "权限", "无权", "未登录",
		"new-api-user", "authenticate", "authentication", "令牌无效",
	}
	for _, k := range keys {
		if strings.Contains(lower, k) {
			return true
		}
	}
	return false
}

// ---- 返回类型 ----

// SelfInfo 上游 /api/user/self 结果。
type SelfInfo struct {
	Id       int64  `json:"id"`
	Username string `json:"username"`
	Role     int    `json:"role"`
	Status   int    `json:"status"`
}

// StatusInfo 上游 /api/status 中与换算相关的字段。
type StatusInfo struct {
	Version         string `json:"version"`
	QuotaPerUnit    int64  `json:"quota_per_unit"`     // 校验通过后的整数
	QuotaPerUnitRaw string `json:"quota_per_unit_raw"` // 上游原始值（字符串）
}

// GroupInfo 上游分组。
type GroupInfo struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// RemoteChannel 上游渠道（用于抄表与快照）。
type RemoteChannel struct {
	Id          int64  `json:"id"`
	Name        string `json:"name"`
	Type        int    `json:"type"`
	Status      int    `json:"status"`
	UsedQuota   int64  `json:"used_quota"`
	Models      string `json:"models"`
	Group       string `json:"group"`
	Priority    int64  `json:"priority"`
	Weight      int64  `json:"weight"`
	Tag         string `json:"tag"`
	Remark      string `json:"remark"`
	BaseURL     string `json:"base_url"`
	CreatedTime int64  `json:"created_time"`
}

// CreateChannelRequest 上游建渠道请求体（mode=single）。
type CreateChannelRequest struct {
	Name     string
	Key      string
	Type     int
	Models   string
	Group    string
	Priority int64
	Weight   uint
	Setting  string
}

// ---- 方法 ----

func (c *UpstreamClient) Self(ctx context.Context) (*SelfInfo, error) {
	data, err := c.doJSON(ctx, http.MethodGet, "/api/user/self", nil, nil)
	if err != nil {
		return nil, err
	}
	var info SelfInfo
	if err := common.Unmarshal(data, &info); err != nil {
		return nil, wrapUpstreamErr(ErrUpstreamUnsupported, 0, "解析 /api/user/self 响应失败")
	}
	if info.Id <= 0 {
		return nil, wrapUpstreamErr(ErrUpstreamUnsupported, 0, "上游 /api/user/self 未返回有效的用户 id")
	}
	return &info, nil
}

// Status 读取 /api/status 并校验 quota_per_unit 为正整数。
func (c *UpstreamClient) Status(ctx context.Context) (*StatusInfo, error) {
	data, err := c.doJSON(ctx, http.MethodGet, "/api/status", nil, nil)
	if err != nil {
		return nil, err
	}
	var rawMap map[string]json.RawMessage
	if err := common.Unmarshal(data, &rawMap); err != nil {
		return nil, wrapUpstreamErr(ErrUpstreamUnsupported, 0, "解析 /api/status 响应失败")
	}
	info := &StatusInfo{}
	if v, ok := rawMap["version"]; ok {
		var s string
		if err := common.Unmarshal(v, &s); err == nil {
			info.Version = s
		}
	}
	rawQuota, ok := rawMap["quota_per_unit"]
	if !ok || len(bytes.TrimSpace(rawQuota)) == 0 || string(bytes.TrimSpace(rawQuota)) == "null" {
		return nil, &UnitInvalidError{Raw: "", Reason: "缺少该字段或上游版本不兼容"}
	}
	quotaRaw := strings.TrimSpace(string(rawQuota))
	if strings.HasPrefix(quotaRaw, "\"") {
		var s string
		if err := common.Unmarshal(rawQuota, &s); err == nil {
			quotaRaw = strings.TrimSpace(s)
		}
	}
	info.QuotaPerUnitRaw = quotaRaw
	perUnit, reason := parsePositiveInt(quotaRaw)
	if reason != "" {
		return nil, &UnitInvalidError{Raw: quotaRaw, Reason: reason}
	}
	if perUnit > upstreamMaxPerUnit {
		return nil, &UnitInvalidError{Raw: quotaRaw, Reason: "超过允许上限 1e12"}
	}
	info.QuotaPerUnit = perUnit
	return info, nil
}

func parsePositiveInt(raw string) (int64, string) {
	if raw == "" {
		return 0, "空值"
	}
	if v, err := strconv.ParseInt(raw, 10, 64); err == nil {
		if v <= 0 {
			return 0, "必须为正整数"
		}
		return v, ""
	}
	rat, ok := new(big.Rat).SetString(raw)
	if !ok {
		return 0, "不是数字"
	}
	if !rat.IsInt() {
		return 0, "不是整数"
	}
	num := rat.Num()
	if !num.IsInt64() {
		return 0, "超出整数范围"
	}
	v := num.Int64()
	if v <= 0 {
		return 0, "必须为正整数"
	}
	return v, ""
}

// UserGroups 拉取上游可用分组：优先 /api/user/self/groups，失败回退 /api/group/。
func (c *UpstreamClient) UserGroups(ctx context.Context) ([]GroupInfo, error) {
	data, err := c.doJSON(ctx, http.MethodGet, "/api/user/self/groups", nil, nil)
	if err == nil {
		var m map[string]struct {
			Desc string `json:"desc"`
		}
		if jsonErr := common.Unmarshal(data, &m); jsonErr == nil && m != nil {
			out := make([]GroupInfo, 0, len(m))
			for name, v := range m {
				out = append(out, GroupInfo{Name: name, Description: v.Desc})
			}
			return out, nil
		}
	}
	// 回退：/api/group/
	data2, err2 := c.doJSON(ctx, http.MethodGet, "/api/group/", nil, nil)
	if err2 != nil {
		if err != nil {
			return nil, err
		}
		return nil, err2
	}
	var names []string
	if err := common.Unmarshal(data2, &names); err != nil {
		return nil, wrapUpstreamErr(ErrUpstreamUnsupported, 0, "解析上游分组响应失败")
	}
	out := make([]GroupInfo, 0, len(names))
	for _, n := range names {
		if strings.TrimSpace(n) != "" {
			out = append(out, GroupInfo{Name: n})
		}
	}
	return out, nil
}

// ModelsEnabled 拉取上游已启用模型：优先 /api/channel/models_enabled，失败回退 /api/channel/models。
func (c *UpstreamClient) ModelsEnabled(ctx context.Context) ([]string, error) {
	data, err := c.doJSON(ctx, http.MethodGet, "/api/channel/models_enabled", nil, nil)
	if err == nil {
		var names []string
		if jsonErr := common.Unmarshal(data, &names); jsonErr == nil {
			return names, nil
		}
	}
	data2, err2 := c.doJSON(ctx, http.MethodGet, "/api/channel/models", nil, nil)
	if err2 != nil {
		if err != nil {
			return nil, err
		}
		return nil, err2
	}
	var models []struct {
		Id string `json:"id"`
	}
	if err := common.Unmarshal(data2, &models); err != nil {
		return nil, wrapUpstreamErr(ErrUpstreamUnsupported, 0, "解析上游模型列表失败")
	}
	out := make([]string, 0, len(models))
	for _, m := range models {
		if strings.TrimSpace(m.Id) != "" {
			out = append(out, m.Id)
		}
	}
	return out, nil
}

// SearchChannels 分页拉取上游渠道：GET /api/channel/search?p=&page_size=&keyword=。
func (c *UpstreamClient) SearchChannels(ctx context.Context, page, pageSize int, keyword string) ([]RemoteChannel, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 100
	}
	if pageSize > 100 {
		pageSize = 100
	}
	q := url.Values{}
	q.Set("p", strconv.Itoa(page))
	q.Set("page_size", strconv.Itoa(pageSize))
	if keyword != "" {
		q.Set("keyword", keyword)
	}
	data, err := c.doJSON(ctx, http.MethodGet, "/api/channel/search", q, nil)
	if err != nil {
		return nil, 0, err
	}
	var parsed struct {
		Items []RemoteChannel `json:"items"`
		Total int             `json:"total"`
	}
	if err := common.Unmarshal(data, &parsed); err != nil {
		return nil, 0, wrapUpstreamErr(ErrUpstreamUnsupported, 0, "解析上游渠道搜索响应失败")
	}
	return parsed.Items, parsed.Total, nil
}

// GetChannel 读取上游单个渠道。
func (c *UpstreamClient) GetChannel(ctx context.Context, id int64) (*RemoteChannel, error) {
	if id <= 0 {
		return nil, wrapUpstreamErr(ErrUpstreamBadRequest, 0, "渠道 id 无效")
	}
	data, err := c.doJSON(ctx, http.MethodGet, "/api/channel/"+strconv.FormatInt(id, 10), nil, nil)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 || string(bytes.TrimSpace(data)) == "null" {
		return nil, wrapUpstreamErr(ErrUpstreamNotFound, 0, "上游渠道不存在")
	}
	var ch RemoteChannel
	if err := common.Unmarshal(data, &ch); err != nil {
		return nil, wrapUpstreamErr(ErrUpstreamUnsupported, 0, "解析上游渠道响应失败")
	}
	if ch.Id <= 0 {
		ch.Id = id
	}
	return &ch, nil
}

// CreateChannel 在上游创建单渠道（type 固定由调用方决定，一期固定 1）。
func (c *UpstreamClient) CreateChannel(ctx context.Context, req CreateChannelRequest) error {
	channel := map[string]any{
		"name":     req.Name,
		"type":     req.Type,
		"key":      req.Key,
		"models":   req.Models,
		"group":    req.Group,
		"status":   common.ChannelStatusEnabled,
		"auto_ban": 1,
		"base_url": "",
		"priority": req.Priority,
		"weight":   req.Weight,
	}
	if strings.TrimSpace(req.Setting) != "" && req.Setting != "{}" {
		channel["setting"] = req.Setting
	}
	body := map[string]any{
		"mode":    "single",
		"channel": channel,
	}
	_, err := c.doJSON(ctx, http.MethodPost, "/api/channel/", nil, body)
	return err
}

// SetChannelStatus 启停上游渠道：主路径 POST /api/channel/:id/status，回退 PUT /api/channel/。
func (c *UpstreamClient) SetChannelStatus(ctx context.Context, id int64, status int) error {
	if id <= 0 {
		return wrapUpstreamErr(ErrUpstreamBadRequest, 0, "渠道 id 无效")
	}
	_, err := c.doJSON(ctx, http.MethodPost, "/api/channel/"+strconv.FormatInt(id, 10)+"/status", nil, map[string]any{"status": status})
	if err == nil {
		return nil
	}
	if !errors.Is(err, ErrUpstreamUnsupported) && !errors.Is(err, ErrUpstreamBadRequest) && !errors.Is(err, ErrUpstreamNotFound) {
		return err
	}
	// 回退：PUT /api/channel/
	_, fallbackErr := c.doJSON(ctx, http.MethodPut, "/api/channel/", nil, map[string]any{"id": id, "status": status})
	if fallbackErr == nil {
		return nil
	}
	return err
}
