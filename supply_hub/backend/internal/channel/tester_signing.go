package channel

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// 本文件对齐主站各渠道的签名/鉴权逻辑（仅用于连通性测试）：
//   - Zhipu V3：JWT（HS256，header{alg,sign_type,typ}）
//   - Tencent Hunyuan：TC3-HMAC-SHA256
//   - Baidu：OAuth access_token（client_credentials）
//   - Mistral：tool_call id 9 位随机字符
//   - Codex：OAuth JSON key 解析

// ---- Zhipu V3 JWT ----

const zhipuTokenExpSeconds int64 = 24 * 3600

// zhipuJWTToken 且不记录任何包含明文 key 的日志（与主站差异：主站会打印 invalid zhipu key）。
func zhipuJWTToken(apiKey string) string {
	split := strings.Split(apiKey, ".")
	if len(split) != 2 {
		return ""
	}
	id, secret := split[0], split[1]
	now := time.Now()
	expMillis := now.Add(time.Duration(zhipuTokenExpSeconds)*time.Second).UnixNano() / 1e6
	timestamp := now.UnixNano() / 1e6

	// header 与 payload 均按字母序排列（与主站 jwt 库输出一致）
	headerJSON := `{"alg":"HS256","sign_type":"SIGN","typ":"JWT"}`
	payloadJSON := fmt.Sprintf(`{"api_key":%s,"exp":%d,"timestamp":%d}`, mustJSONString(id), expMillis, timestamp)
	headerEnc := base64.RawURLEncoding.EncodeToString([]byte(headerJSON))
	payloadEnc := base64.RawURLEncoding.EncodeToString([]byte(payloadJSON))
	signingInput := headerEnc + "." + payloadEnc

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signingInput))
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signingInput + "." + signature
}

func mustJSONString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// ---- Tencent Hunyuan TC3-HMAC-SHA256 ----

type tencentAdaptorState struct {
	AppID     int64
	Action    string
	Version   string
	Timestamp int64
	Sign      string
}

func parseTencentConfig(config string) (appID int64, secretID, secretKey string, err error) {
	parts := strings.Split(config, "|")
	if len(parts) != 3 {
		return 0, "", "", errors.New("invalid tencent config")
	}
	appID, err = strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, "", "", errors.New("invalid tencent config")
	}
	return appID, parts[1], parts[2], nil
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func hmacSHA256Raw(data, key string) []byte {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

// getTencentSign 对齐主站 getTencentSign，返回 Authorization 头完整值。
func getTencentSign(req *tencentChatRequest, state *tencentAdaptorState, secretID, secretKey string) string {
	host := "hunyuan.tencentcloudapi.com"
	canonicalHeaders := fmt.Sprintf("content-type:%s\nhost:%s\nx-tc-action:%s\n", "application/json", host, strings.ToLower(state.Action))
	signedHeaders := "content-type;host;x-tc-action"
	payload, _ := json.Marshal(req)
	hashedRequestPayload := sha256Hex(string(payload))
	canonicalRequest := fmt.Sprintf("%s\n%s\n%s\n%s\n%s\n%s",
		"POST", "/", "", canonicalHeaders, signedHeaders, hashedRequestPayload)

	timestampStr := strconv.FormatInt(state.Timestamp, 10)
	date := time.Unix(state.Timestamp, 0).UTC().Format("2006-01-02")
	credentialScope := fmt.Sprintf("%s/%s/tc3_request", date, "hunyuan")
	stringToSign := fmt.Sprintf("%s\n%s\n%s\n%s", "TC3-HMAC-SHA256", timestampStr, credentialScope, sha256Hex(canonicalRequest))

	secretDate := hmacSHA256Raw(date, "TC3"+secretKey)
	secretService := hmacSHA256Raw("hunyuan", string(secretDate))
	secretSigning := hmacSHA256Raw("tc3_request", string(secretService))
	signature := hex.EncodeToString(hmacSHA256Raw(stringToSign, string(secretSigning)))

	return fmt.Sprintf("TC3-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		secretID, credentialScope, signedHeaders, signature)
}

// ---- Baidu OAuth ----

// baiduOAuthBaseURL 可在测试中替换为本地 httptest 服务。
var baiduOAuthBaseURL = "https://aip.baidubce.com"

type baiduAccessToken struct {
	AccessToken      string `json:"access_token"`
	Error            string `json:"error,omitempty"`
	ErrorDescription string `json:"error_description,omitempty"`
	ExpiresIn        int64  `json:"expires_in,omitempty"`
}

// getBaiduAccessToken 对齐主站 getBaiduAccessTokenHelper。
// 注意：OAuth 请求 URL 含 client_secret，任何错误信息都只返回内部错误文本，绝不带 URL。
func getBaiduAccessToken(apiKey string) (string, error) {
	parts := strings.Split(apiKey, "|")
	if len(parts) != 2 {
		return "", errors.New("invalid baidu apikey")
	}
	tokenURL := fmt.Sprintf("%s/oauth/2.0/token?grant_type=client_credentials&client_id=%s&client_secret=%s",
		strings.TrimRight(baiduOAuthBaseURL, "/"), parts[0], parts[1])
	req, err := http.NewRequest(http.MethodPost, tokenURL, nil)
	if err != nil {
		return "", errors.New("baidu oauth: invalid request")
	}
	req.Header.Add("Content-Type", "application/json")
	req.Header.Add("Accept", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		// *url.Error 会带完整 URL（含 client_secret），只保留内部错误
		return "", errors.New("baidu oauth request failed: " + sanitizeErr(err))
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	var token baiduAccessToken
	if err := json.Unmarshal(body, &token); err != nil {
		return "", errors.New("baidu oauth response decode failed")
	}
	if token.Error != "" {
		return "", errors.New(token.Error + ": " + token.ErrorDescription)
	}
	if token.AccessToken == "" {
		return "", errors.New("getBaiduAccessTokenHelper get empty access token")
	}
	return token.AccessToken, nil
}

// ---- Mistral tool_call id ----

const mistralKeyChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

func generateRandomCharsKey(length int) string {
	out := make([]byte, length)
	max := big.NewInt(int64(len(mistralKeyChars)))
	for i := range out {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			out[i] = mistralKeyChars[0]
			continue
		}
		out[i] = mistralKeyChars[n.Int64()]
	}
	return string(out)
}

// ---- Codex OAuth key ----

type codexOAuthKey struct {
	IDToken      string `json:"id_token,omitempty"`
	AccessToken  string `json:"access_token,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
	AccountID    string `json:"account_id,omitempty"`
	LastRefresh  string `json:"last_refresh,omitempty"`
	Email        string `json:"email,omitempty"`
	Type         string `json:"type,omitempty"`
	Expired      string `json:"expired,omitempty"`
}

func parseCodexOAuthKey(raw string) (*codexOAuthKey, error) {
	if raw == "" {
		return nil, errors.New("codex channel: empty oauth key")
	}
	var key codexOAuthKey
	if err := json.Unmarshal([]byte(raw), &key); err != nil {
		return nil, errors.New("codex channel: invalid oauth key json")
	}
	return &key, nil
}
