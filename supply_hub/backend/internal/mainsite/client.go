package mainsite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Client 调用 new-api 主站管理接口（方案 A：管理员 token 推送渠道）。
type Client struct {
	Endpoint string
	Token    string
	UserId   int64
	HTTP     *http.Client
}

func New(endpoint, token string, userId int64, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	return &Client{
		Endpoint: strings.TrimRight(strings.TrimSpace(endpoint), "/"),
		Token:    strings.TrimSpace(token),
		UserId:   userId,
		HTTP:     &http.Client{Timeout: timeout},
	}
}

// APIError 主站返回的业务错误。Status 为 HTTP 状态码；Retryable 表示是否值得自动重试。
type APIError struct {
	Status    int
	Message   string
	Retryable bool
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("主站 HTTP %d: %s", e.Status, e.Message)
	}
	return fmt.Sprintf("主站 HTTP %d", e.Status)
}

type apiEnvelope struct {
	Success bool            `json:"success"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	if c.Endpoint == "" {
		return errors.New("主站地址未配置")
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Endpoint+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	if c.UserId > 0 {
		req.Header.Set("New-Api-User", strconv.FormatInt(c.UserId, 10))
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return &APIError{Status: 0, Message: "网络错误: " + err.Error(), Retryable: true}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return &APIError{Status: resp.StatusCode, Message: "读取响应失败: " + err.Error(), Retryable: true}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(raw))
		if len(msg) > 512 {
			msg = msg[:512]
		}
		retryable := resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests
		return &APIError{Status: resp.StatusCode, Message: msg, Retryable: retryable}
	}
	var env apiEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return &APIError{Status: resp.StatusCode, Message: "解析主站响应失败: " + err.Error(), Retryable: false}
	}
	if !env.Success {
		msg := env.Message
		if msg == "" {
			msg = "主站返回 success=false"
		}
		// 主站对业务错误通常以 success=false 返回；这类错误不自动重试。
		return &APIError{Status: resp.StatusCode, Message: msg, Retryable: false}
	}
	if out != nil && len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return fmt.Errorf("解析主站 data 失败: %w", err)
		}
	}
	return nil
}

type StatusInfo struct {
	Version      string  `json:"version"`
	QuotaPerUnit float64 `json:"quota_per_unit"`
}

func (c *Client) Status(ctx context.Context) (*StatusInfo, error) {
	var info StatusInfo
	if err := c.do(ctx, http.MethodGet, "/api/status", nil, &info); err != nil {
		return nil, err
	}
	if info.QuotaPerUnit <= 0 {
		return nil, errors.New("主站 quota_per_unit 无效")
	}
	return &info, nil
}

type SelfInfo struct {
	Id       int64  `json:"id"`
	Username string `json:"username"`
	Role     int    `json:"role"`
	Status   int    `json:"status"`
}

func (c *Client) Self(ctx context.Context) (*SelfInfo, error) {
	var info SelfInfo
	if err := c.do(ctx, http.MethodGet, "/api/user/self", nil, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

// ChannelPayload 推送/更新的渠道字段（与 new-api 前端 transformFormDataToCreatePayload /
// transformFormDataToUpdatePayload 的 channel 结构及 model.Channel JSON 对齐）。
// 可空字段使用指针：创建时空值传 null；更新时前端显式传空串 "" 以清空 GORM 字段。
type ChannelPayload struct {
	Id                 int     `json:"id,omitempty"`
	Name               string  `json:"name"`
	Type               int     `json:"type"`
	Key                string  `json:"key,omitempty"`
	OpenAIOrganization *string `json:"openai_organization"`
	TestModel          *string `json:"test_model"`
	Status             *int    `json:"status,omitempty"`
	Weight             *int64  `json:"weight"`
	BaseURL            *string `json:"base_url"`
	Other              *string `json:"other"`
	Models             string  `json:"models"`
	Group              string  `json:"group"`
	ModelMapping       *string `json:"model_mapping"`
	StatusCodeMapping  *string `json:"status_code_mapping"`
	Priority           *int64  `json:"priority"`
	AutoBan            *int    `json:"auto_ban"`
	Tag                *string `json:"tag"`
	Setting            *string `json:"setting"`
	ParamOverride      *string `json:"param_override"`
	HeaderOverride     *string `json:"header_override"`
	Remark             *string `json:"remark"`
	Settings           *string `json:"settings"`
}

// AddChannelRequest 与 new-api controller.AddChannelRequest 对齐。
type AddChannelRequest struct {
	Mode                      string          `json:"mode"`
	MultiKeyMode              string          `json:"multi_key_mode,omitempty"`
	BatchAddSetKeyPrefix2Name bool            `json:"batch_add_set_key_prefix_2_name,omitempty"`
	Channel                   *ChannelPayload `json:"channel"`
}

// CreateChannel 调 POST /api/channel/ 创建渠道（single 模式）。主站成功响应不带 id，需调用 FindChannelIDByName 回查。
func (c *Client) CreateChannel(ctx context.Context, p *ChannelPayload) error {
	return c.AddChannel(ctx, AddChannelRequest{Mode: "single", Channel: p})
}

// AddChannel 调 POST /api/channel/，支持 new-api 的 single / batch / multi_to_single 三种创建方式。
func (c *Client) AddChannel(ctx context.Context, req AddChannelRequest) error {
	if req.Mode == "" {
		req.Mode = "single"
	}
	return c.do(ctx, http.MethodPost, "/api/channel/", req, nil)
}

// UpdateChannel 调 PUT /api/channel/ 更新渠道（请求体不含 status 字段，主站会拒绝带 status 的更新）。
func (c *Client) UpdateChannel(ctx context.Context, p *ChannelPayload) error {
	return c.do(ctx, http.MethodPut, "/api/channel/", p, nil)
}

// SetChannelStatus 调 POST /api/channel/:id/status，status=1 启用，2 手动禁用。
func (c *Client) SetChannelStatus(ctx context.Context, id int64, status int) error {
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/api/channel/%d/status", id), map[string]int{"status": status}, nil)
}

// DeleteChannel 调 DELETE /api/channel/:id。
func (c *Client) DeleteChannel(ctx context.Context, id int64) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/channel/%d", id), nil, nil)
}

type RemoteChannel struct {
	Id        int64  `json:"id"`
	Name      string `json:"name"`
	Type      int    `json:"type"`
	Status    int    `json:"status"`
	UsedQuota int64  `json:"used_quota"`
	Models    string `json:"models"`
	Group     string `json:"group"`
	BaseURL   string `json:"base_url"`
}

type searchResult struct {
	Items []*RemoteChannel `json:"items"`
	Total int64            `json:"total"`
}

// SearchChannels 调 GET /api/channel/search。
func (c *Client) SearchChannels(ctx context.Context, keyword string, page, pageSize int) ([]*RemoteChannel, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	q := url.Values{}
	if keyword != "" {
		q.Set("keyword", keyword)
	}
	q.Set("p", strconv.Itoa(page))
	q.Set("page_size", strconv.Itoa(pageSize))
	var res searchResult
	if err := c.do(ctx, http.MethodGet, "/api/channel/search?"+q.Encode(), nil, &res); err != nil {
		return nil, 0, err
	}
	return res.Items, res.Total, nil
}

// FindChannelIDByName 在搜索结果中找到名称完全匹配的渠道 id。
func (c *Client) FindChannelIDByName(ctx context.Context, name string) (int64, error) {
	items, _, err := c.SearchChannels(ctx, name, 1, 100)
	if err != nil {
		return 0, err
	}
	for _, it := range items {
		if it.Name == name {
			return it.Id, nil
		}
	}
	return 0, errors.New("主站未找到刚创建的渠道: " + name)
}

// GetChannel 调 GET /api/channel/:id，返回渠道（含 used_quota）。
func (c *Client) GetChannel(ctx context.Context, id int64) (*RemoteChannel, error) {
	var ch RemoteChannel
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/channel/%d", id), nil, &ch); err != nil {
		return nil, err
	}
	return &ch, nil
}

// ChannelModels 调 GET /api/models，返回主站按渠道类型 id 分组的静态模型列表
// （对应 new-api controller.DashboardListModels，按 API type 聚合各 adaptor 的 GetModelList）。
// 主站该接口走 UserAuth：Authorization: Bearer <token> + New-Api-User: <user id>。
func (c *Client) ChannelModels(ctx context.Context) (map[string][]string, error) {
	var res map[string][]string
	if err := c.do(ctx, http.MethodGet, "/api/models", nil, &res); err != nil {
		return nil, err
	}
	return res, nil
}
