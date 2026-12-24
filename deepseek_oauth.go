package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	deepseekPlatformOrigin  = "https://platform.deepseek.com"
	deepseekInferenceOrigin = "https://api.deepseek.com"
	deepseekTokenHeader     = "x-dsh-auth-token"
	deepseekMaxBodyBytes    = 65536
)

type DeepSeekAuthEvent struct {
	Status  string `json:"status"` // "waiting" | "exchanging" | "success" | "cancelled" | "error"
	Message string `json:"message,omitempty"`
	Label   string `json:"label,omitempty"`
}

type deepseekEnvelope struct {
	Code int `json:"code"`
	Data struct {
		BizCode int             `json:"biz_code"`
		BizData json.RawMessage `json:"biz_data"`
	} `json:"data"`
}

func randomBase64URL(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func randomUUIDv4() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// validateDeepSeekBrowserURL enforces strict origin + exact path pinning
// (mirrors deepseek-harness browserUrl: no arbitrary redirects, no credentials, no fragments).
func validateDeepSeekBrowserURL(raw, expectedPath string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", errors.New("invalid platform URL")
	}
	origin := u.Scheme + "://" + u.Host
	if origin != deepseekPlatformOrigin || u.Path != expectedPath || u.User != nil || u.Fragment != "" {
		return "", errors.New("untrusted platform browser destination")
	}
	return u.String(), nil
}

// isStrictDeepSeekInferenceOrigin ensures account tokens are NEVER sent to any third-party host.
func isStrictDeepSeekInferenceOrigin(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	return u.Scheme == "https" && strings.EqualFold(u.Host, "api.deepseek.com") && u.User == nil
}

func isValidPrintableASCIIToken(tok string) bool {
	if len(tok) < 8 || len(tok) > 4096 {
		return false
	}
	for i := 0; i < len(tok); i++ {
		if tok[i] < 0x21 || tok[i] > 0x7e {
			return false
		}
	}
	return true
}

func newStrictDeepSeekHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		// Disable HTTP redirects so tokens/verifiers can never leak to a redirected host
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func deepseekPlatformPost(ctx context.Context, method string, payload any, accountToken string) (json.RawMessage, error) {
	endpoint := deepseekPlatformOrigin + "/auth-api/v0/dsh/" + method
	if method == "logout" {
		endpoint = deepseekPlatformOrigin + "/auth-api/v0/users/logout"
	}
	var bodyReader io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bodyReader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-client-platform", "desktop-win")
	if accountToken != "" {
		req.Header.Set(deepseekTokenHeader, accountToken)
	}

	client := newStrictDeepSeekHTTPClient(15 * time.Second)
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("无法连接 DeepSeek 认证服务器")
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return nil, errors.New("DeepSeek 登录已过期")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("DeepSeek 认证服务响应异常 (HTTP %d)", resp.StatusCode)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, deepseekMaxBodyBytes+1))
	if err != nil || len(raw) > deepseekMaxBodyBytes {
		return nil, errors.New("DeepSeek 认证响应格式异常")
	}

	var env deepseekEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, errors.New("解析 DeepSeek 认证响应失败")
	}
	if env.Code == 40003 {
		return nil, errors.New("DeepSeek 登录已过期")
	}
	if env.Code != 0 || env.Data.BizCode != 0 {
		return nil, fmt.Errorf("DeepSeek 认证拒绝 (code=%d/%d)", env.Code, env.Data.BizCode)
	}
	return env.Data.BizData, nil
}

func extractDeepSeekUserLabel(rawUser json.RawMessage) string {
	if len(rawUser) == 0 {
		return "DeepSeek 账号"
	}
	var u map[string]any
	if err := json.Unmarshal(rawUser, &u); err != nil {
		return "DeepSeek 账号"
	}
	for _, k := range []string{"email", "mobile_number", "phone", "name", "nickname", "username"} {
		if v, ok := u[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return "DeepSeek 账号"
}

// DeepSeekOAuthManager coordinates a single active PKCE browser login attempt.
type DeepSeekOAuthManager struct {
	mu     sync.Mutex
	cancel context.CancelFunc
}

func (m *DeepSeekOAuthManager) Cancel() {
	m.mu.Lock()
	c := m.cancel
	m.cancel = nil
	m.mu.Unlock()
	if c != nil {
		c()
	}
}

// StartLogin executes the official DeepSeek Harness PKCE browser sign-in flow:
// 1. Bind ephemeral 127.0.0.1-only callback server
// 2. POST /auth-api/v0/dsh/auth_init with S256 PKCE challenge + 256-bit state
// 3. Open validated https://platform.deepseek.com/dsh/authorize in system browser
// 4. Verify constant-time state on single-use loopback callback
// 5. POST /auth-api/v0/dsh/auth_exchange with verifier -> receive account token
func (m *DeepSeekOAuthManager) StartLogin(
	deviceID string,
	onProgress func(DeepSeekAuthEvent),
	onSuccess func(token string, label string),
) error {
	m.Cancel()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	m.mu.Lock()
	m.cancel = cancel
	m.mu.Unlock()

	verifier, err := randomBase64URL(32)
	if err != nil {
		cancel()
		return err
	}
	state, err := randomBase64URL(32)
	if err != nil {
		cancel()
		return err
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	// Strictly loopback-only listener (unreachable from LAN/external interfaces)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		cancel()
		return fmt.Errorf("无法创建本地回调监听: %v", err)
	}
	addr := ln.Addr().String() // e.g. 127.0.0.1:54321
	redirectURI := fmt.Sprintf("http://%s/oauth/callback", addr)

	type callbackResult struct {
		code   string
		doneCh chan string // receives validated authorized_url (or "" on error)
	}
	codeCh := make(chan callbackResult, 1)
	var handled atomic.Bool

	mux := http.NewServeMux()
	mux.HandleFunc("/oauth/callback", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")

		// Strict Host, Method, single-param & constant-time state verification
		if r.Method != http.MethodGet || r.Host != addr {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		q := r.URL.Query()
		codes := q["code"]
		states := q["state"]
		if len(codes) != 1 || len(states) != 1 || codes[0] == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if len(states[0]) != len(state) || subtle.ConstantTimeCompare([]byte(states[0]), []byte(state)) != 1 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if !handled.CompareAndSwap(false, true) {
			w.WriteHeader(http.StatusGone)
			return
		}

		doneCh := make(chan string, 1)
		codeCh <- callbackResult{code: codes[0], doneCh: doneCh}

		select {
		case target := <-doneCh:
			if target != "" {
				http.Redirect(w, r, target, http.StatusFound)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("<!doctype html><meta charset='utf-8'><title>登录完成</title><body style='background:#111;color:#eee;font-family:sans-serif;text-align:center;padding:48px'><h3>登录已完成，可关闭此标签页返回 Areo DeskTop</h3></body>"))
		case <-time.After(15 * time.Second):
			w.WriteHeader(http.StatusGatewayTimeout)
		}
	})

	srv := &http.Server{Handler: mux}
	go func() {
		_ = srv.Serve(ln)
	}()

	go func() {
		var authorizeID string
		defer func() {
			shutCtx, shutCancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = srv.Shutdown(shutCtx)
			shutCancel()
			cancel()
		}()

		// Step 1: auth_init
		initData, err := deepseekPlatformPost(ctx, "auth_init", map[string]any{
			"code_challenge":        challenge,
			"code_challenge_method": "S256",
			"state":                 state,
			"redirect_uri":          redirectURI,
			"locale":                "zh_CN",
			"login_source":          "desktop",
		}, "")
		if err != nil {
			if ctx.Err() != nil {
				onProgress(DeepSeekAuthEvent{Status: "cancelled"})
			} else {
				onProgress(DeepSeekAuthEvent{Status: "error", Message: err.Error()})
			}
			return
		}

		var initResp struct {
			AuthorizeURL string `json:"authorize_url"`
			AuthorizeID  string `json:"authorize_id"`
			ExpiresIn    int    `json:"expires_in"`
		}
		if err := json.Unmarshal(initData, &initResp); err != nil || initResp.AuthorizeID == "" {
			onProgress(DeepSeekAuthEvent{Status: "error", Message: "DeepSeek 初始化响应异常"})
			return
		}
		authorizeID = initResp.AuthorizeID

		authURL, err := validateDeepSeekBrowserURL(initResp.AuthorizeURL, "/dsh/authorize")
		if err != nil {
			onProgress(DeepSeekAuthEvent{Status: "error", Message: "拒绝打开非官方授权地址"})
			return
		}

		// Step 2: Open official DeepSeek authorization page in system browser
		onProgress(DeepSeekAuthEvent{Status: "waiting", Message: "请在浏览器中完成 DeepSeek 授权登录"})
		if err := ShellExecuteOpen(authURL); err != nil {
			onProgress(DeepSeekAuthEvent{Status: "error", Message: "无法打开系统浏览器"})
			return
		}

		// Step 3: Wait for loopback callback or cancellation/timeout
		var cb callbackResult
		select {
		case cb = <-codeCh:
		case <-ctx.Done():
			if authorizeID != "" {
				bgCtx, bgCancel := context.WithTimeout(context.Background(), 5*time.Second)
				_, _ = deepseekPlatformPost(bgCtx, "auth_cancel", map[string]any{
					"authorize_id":  authorizeID,
					"code_verifier": verifier,
				}, "")
				bgCancel()
			}
			onProgress(DeepSeekAuthEvent{Status: "cancelled"})
			return
		}

		// Step 4: Exchange authorization code + PKCE verifier for account token
		onProgress(DeepSeekAuthEvent{Status: "exchanging"})
		if deviceID == "" {
			deviceID = randomUUIDv4()
		}
		exchData, err := deepseekPlatformPost(ctx, "auth_exchange", map[string]any{
			"code":          cb.code,
			"code_verifier": verifier,
			"redirect_uri":  redirectURI,
			"device_id":     deviceID,
			"device_model":  fmt.Sprintf("%s-%s", runtime.GOOS, runtime.GOARCH),
			"os_version":    runtime.GOOS,
		}, "")
		if err != nil {
			cb.doneCh <- ""
			onProgress(DeepSeekAuthEvent{Status: "error", Message: err.Error()})
			return
		}

		var exchResp struct {
			Token         string          `json:"token"`
			AuthorizedURL string          `json:"authorized_url"`
			User          json.RawMessage `json:"user"`
		}
		if err := json.Unmarshal(exchData, &exchResp); err != nil || !isValidPrintableASCIIToken(exchResp.Token) {
			cb.doneCh <- ""
			onProgress(DeepSeekAuthEvent{Status: "error", Message: "DeepSeek 令牌校验失败"})
			return
		}

		compURL, err := validateDeepSeekBrowserURL(exchResp.AuthorizedURL, "/dsh/authorized")
		if err == nil {
			if u, parseErr := url.Parse(compURL); parseErr == nil {
				q := u.Query()
				q.Set("login_source", "desktop")
				u.RawQuery = q.Encode()
				cb.doneCh <- u.String()
			} else {
				cb.doneCh <- ""
			}
		} else {
			cb.doneCh <- ""
		}

		label := extractDeepSeekUserLabel(exchResp.User)
		onSuccess(exchResp.Token, label)
		onProgress(DeepSeekAuthEvent{Status: "success", Label: label})
	}()

	return nil
}

// RevokeDeepSeekToken notifies DeepSeek Platform to revoke an account session token in the background.
func RevokeDeepSeekToken(token string) {
	if !isValidPrintableASCIIToken(token) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_, _ = deepseekPlatformPost(ctx, "logout", nil, token)
	}()
}
