package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"ytgo/internal/config"
	"ytgo/internal/storage"
	"ytgo/internal/yt"
)

type LoginService struct{}

var oauthState = "ytgo_oauth_state"

type oauthFlowState struct {
	mu      sync.Mutex
	status  string
	message string
	state   string
	gen     uint64
	codeCh  chan string
	server  *http.Server
}

var oauthFlow = &oauthFlowState{status: "idle"}

func setOAuthFlow(gen uint64, status, message string) {
	oauthFlow.mu.Lock()
	defer oauthFlow.mu.Unlock()
	if oauthFlow.gen != gen {
		return
	}
	oauthFlow.status = status
	oauthFlow.message = message
}

func newOAuthState() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func htmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&#39;")
	return r.Replace(s)
}

func exchangeAndStore(ctx context.Context, code string) error {
	tokenResp, err := yt.ExchangeCode(ctx, code)
	if err != nil {
		return err
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.OAuthToken = config.OAuthToken{
		AccessToken:  tokenResp.AccessToken,
		RefreshToken: tokenResp.RefreshToken,
		Expiry:       tokenResp.Expiry,
		TokenType:    tokenResp.TokenType,
	}
	if err := cfg.Save(); err != nil {
		return err
	}

	subs, err := yt.GetSubscriptions(ctx, tokenResp.AccessToken)
	if err != nil {
		log.Printf("[Login] import official subscriptions failed: %v", err)
		return nil
	}
	if err := storage.ReplaceOfficialSubscriptions(subs); err != nil {
		log.Printf("[Login] save official subscriptions failed: %v", err)
	}
	return nil
}

func (LoginService) GetAuthURL(ctx context.Context) (string, error) {
	if !yt.OAuthCredentialsConfigured() {
		return "", fmt.Errorf("請先在設定中填入 OAuth Client ID 與 Client Secret")
	}
	return yt.GetAuthURL(oauthState), nil
}

// OpenExternal opens a URL in the system default browser (not the app's
// WebView2). OAuth needs this: the WebView2 popup's network layer can eat
// localhost redirects (the "Server unavailable / 404" page), so the auth
// flow runs in a real browser instead.
func (LoginService) OpenExternal(ctx context.Context, url string) error {
	log.Printf("[Login] OpenExternal: %s", url)
	// explorer.exe is the most reliable way to open the default browser on Windows.
	// Fall back to rundll32 if explorer refuses.
	cmds := [][]string{
		{"explorer", url},
		{"rundll32", "url.dll,FileProtocolHandler", url},
	}
	var lastErr error
	for _, c := range cmds {
		log.Printf("[Login] trying external browser: %s", strings.Join(c, " "))
		cmd := exec.Command(c[0], c[1:]...)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		if err := cmd.Start(); err != nil {
			lastErr = err
			log.Printf("[Login] %s failed: %v", strings.Join(c, " "), err)
			continue
		}
		log.Printf("[Login] external browser launched OK")
		return nil
	}
	return lastErr
}

func (LoginService) StartOAuthLogin(ctx context.Context) (string, error) {
	if !yt.OAuthCredentialsConfigured() {
		return "", fmt.Errorf("請先在設定中填入 OAuth Client ID 與 Client Secret 並儲存設定")
	}
	cfg, err := config.Load()
	if err != nil {
		return "", err
	}
	redirect := cfg.OAuthRedirectURI
	if redirect == "" {
		redirect = "http://localhost:8080/callback"
	}
	u, err := url.Parse(redirect)
	if err != nil {
		return "", fmt.Errorf("重新導向 URI 無效: %w", err)
	}
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	callbackPath := u.Path
	if callbackPath == "" {
		callbackPath = "/callback"
	}

	state, err := newOAuthState()
	if err != nil {
		return "", err
	}

	oauthFlow.mu.Lock()
	gen := oauthFlow.gen + 1
	oauthFlow.gen = gen
	if oauthFlow.server != nil {
		_ = oauthFlow.server.Close()
		oauthFlow.server = nil
	}
	oauthFlow.state = state
	oauthFlow.status = "pending"
	oauthFlow.message = "等待瀏覽器完成 Google 授權…"
	oauthFlow.codeCh = make(chan string, 1)
	codeCh := oauthFlow.codeCh
	oauthFlow.mu.Unlock()

	mux := http.NewServeMux()
	mux.HandleFunc(callbackPath, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		log.Printf("[Login] OAuth callback: path=%s hasCode=%v stateMatch=%v error=%q",
			r.URL.Path, q.Get("code") != "", q.Get("state") == state, q.Get("error"))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if e := q.Get("error"); e != "" {
			log.Printf("[Login] OAuth callback Google error: %s %s", e, q.Get("error_description"))
			_, _ = io.WriteString(w, "<h2>授權失敗</h2><p>"+htmlEscape(e)+"</p><p>請關閉此視窗並返回 YTGo。</p>")
			setOAuthFlow(gen, "error", "Google 授權失敗: "+e)
			return
		}
		code := q.Get("code")
		if code == "" || q.Get("state") != state {
			log.Printf("[Login] OAuth callback rejected: codeEmpty=%v stateMismatch=%v", code == "", q.Get("state") != state)
			_, _ = io.WriteString(w, "<h2>授權失敗</h2><p>無效的授權回應，請返回 YTGo 重試。</p>")
			setOAuthFlow(gen, "error", "無效的 OAuth 回應，請重新登入")
			return
		}
		log.Printf("[Login] OAuth callback accepted, exchanging code for token")
		_, _ = io.WriteString(w, "<h2>授權成功</h2><p>請關閉此視窗並返回 YTGo。</p>")
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case codeCh <- code:
		default:
		}
	})

	ln, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Printf("[Login] callback server listen on :%s failed: %v", port, err)
		setOAuthFlow(gen, "error", "無法啟動本機回調伺服器: "+err.Error())
		return "", fmt.Errorf("無法監聽連接埠 %s（請確認沒有其他程式佔用）: %w", port, err)
	}
	log.Printf("[Login] callback server listening on :%s%s", port, u.Path)
	srv := &http.Server{Handler: mux}
	oauthFlow.mu.Lock()
	oauthFlow.server = srv
	oauthFlow.mu.Unlock()

	go func() { _ = srv.Serve(ln) }()
	go func() {
		select {
		case code := <-codeCh:
			log.Printf("[Login] OAuth code received, exchanging for token")
			ctx2, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			if err := exchangeAndStore(ctx2, code); err != nil {
				log.Printf("[Login] OAuth token exchange FAILED: %v", err)
				setOAuthFlow(gen, "error", "OAuth 登入失敗: "+err.Error())
			} else {
				log.Printf("[Login] OAuth token exchange OK")
				setOAuthFlow(gen, "success", "OAuth 登入成功，官方訂閱已匯入")
			}
			cancel()
		case <-time.After(5 * time.Minute):
			setOAuthFlow(gen, "error", "OAuth 登入逾時，請重試")
		}
		oauthFlow.mu.Lock()
		if oauthFlow.server == srv {
			oauthFlow.server = nil
		}
		oauthFlow.mu.Unlock()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = srv.Shutdown(shutdownCtx)
		cancel()
	}()

	return yt.GetAuthURL(state), nil
}

func (LoginService) GetOAuthLoginStatus(ctx context.Context) (map[string]string, error) {
	oauthFlow.mu.Lock()
	defer oauthFlow.mu.Unlock()
	return map[string]string{
		"status":  oauthFlow.status,
		"message": oauthFlow.message,
	}, nil
}

func (LoginService) CancelOAuthLogin(ctx context.Context) error {
	oauthFlow.mu.Lock()
	oauthFlow.gen++
	oauthFlow.status = "idle"
	oauthFlow.message = ""
	srv := oauthFlow.server
	oauthFlow.server = nil
	oauthFlow.mu.Unlock()
	if srv != nil {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = srv.Shutdown(shutdownCtx)
		cancel()
	}
	return nil
}

func (LoginService) HandleCallback(ctx context.Context, code, state string) (map[string]string, error) {
	if state != oauthState {
		return nil, fmt.Errorf("無效的 OAuth state")
	}
	if err := exchangeAndStore(ctx, code); err != nil {
		return nil, err
	}
	return map[string]string{"status": "success"}, nil
}

func (LoginService) RefreshTokenIfNeeded(ctx context.Context) (*config.OAuthToken, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}

	if cfg.OAuthToken.RefreshToken == "" {
		return nil, fmt.Errorf("無 Refresh Token，請重新登入")
	}

	if !cfg.IsTokenExpired() {
		return &cfg.OAuthToken, nil
	}

	log.Printf("[Login] Refreshing access token...")
	tokenResp, err := yt.RefreshAccessToken(ctx, cfg.OAuthToken.RefreshToken)
	if err != nil {
		return nil, err
	}

	cfg.OAuthToken = config.OAuthToken{
		AccessToken:  tokenResp.AccessToken,
		RefreshToken: tokenResp.RefreshToken,
		Expiry:       tokenResp.Expiry,
		TokenType:    tokenResp.TokenType,
	}
	if err := cfg.Save(); err != nil {
		return nil, err
	}

	return &cfg.OAuthToken, nil
}

func (LoginService) GetAccountStatus(ctx context.Context) (map[string]any, error) {
	cfg, _ := config.Load()

	hasAPIKey := cfg.APIKey != ""
	hasOAuth := cfg.OAuthToken.AccessToken != ""
	hasCookies := len(cfg.CookiesAll) > 0

	status := map[string]any{
		"has_api_key": hasAPIKey,
		"has_oauth":   hasOAuth,
		"has_cookies": hasCookies,
		"is_logged_in": hasOAuth || hasCookies,
	}

	if hasOAuth && !cfg.IsTokenExpired() {
		status["oauth_valid"] = true
	} else if hasOAuth {
		status["oauth_valid"] = false
		status["oauth_expired"] = true
	}

	return status, nil
}

func (LoginService) ImportCookies(ctx context.Context, cookies map[string]string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	filtered := yt.FilterYouTubeCookiesFromMap(cookies)
	cfg.CookiesAll = filtered
	return cfg.Save()
}

func (LoginService) ClearAuth(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.APIKey = ""
	cfg.OAuthToken = config.OAuthToken{}
	cfg.CookiesAll = nil
	return cfg.Save()
}

func (LoginService) ValidateAPIKey(ctx context.Context, apiKey string) error {
	if apiKey == "" {
		return fmt.Errorf("API Key 不能為空")
	}
	client := yt.NewClient()
	resp, err := client.R().SetContext(ctx).
		SetQueryParams(map[string]string{
			"part": "snippet",
			"key":  apiKey,
			"id":   "UC_x5XG1OV2P6uZZ5FSM9Ttw", // Google Developers channel
		}).
		Get("https://www.googleapis.com/youtube/v3/channels")
	if err != nil {
		return err
	}
	if resp.StatusCode() != 200 {
		return fmt.Errorf("API Key 無效: HTTP %d", resp.StatusCode())
	}
	return nil
}

func (LoginService) SaveAPIKey(ctx context.Context, apiKey string) error {
	if err := (LoginService{}).ValidateAPIKey(ctx, apiKey); err != nil {
		return err
	}
	return config.SetAPIKey(apiKey)
}

func (LoginService) StartOAuthServer(ctx context.Context) (string, error) {
	return (LoginService{}).StartOAuthLogin(ctx)
}

func (LoginService) ExchangeCode(ctx context.Context, code string) (map[string]string, error) {
	return (LoginService{}).HandleCallback(ctx, code, oauthState)
}

type OAuthConfig struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	RedirectURI  string `json:"redirect_uri"`
}

func (LoginService) GetOAuthConfig(ctx context.Context) (*OAuthConfig, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	return &OAuthConfig{
		ClientID:     cfg.OAuthClientID,
		ClientSecret: cfg.OAuthClientSecret,
		RedirectURI:  cfg.OAuthRedirectURI,
	}, nil
}

func (LoginService) SetOAuthConfig(ctx context.Context, oauthCfg *OAuthConfig) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.OAuthClientID = oauthCfg.ClientID
	cfg.OAuthClientSecret = oauthCfg.ClientSecret
	if oauthCfg.RedirectURI != "" {
		cfg.OAuthRedirectURI = oauthCfg.RedirectURI
	}
	if err := cfg.Save(); err != nil {
		return err
	}
	yt.SyncOAuthConfig()
	return nil
}

// CompleteOAuthManual lets the user finish OAuth by pasting the authorization
// code they got from the browser (after the Google consent page redirects to
// localhost:8080/callback). This bypasses the local callback server entirely,
// which is needed when the WebView2 popup or the system browser can't reach
// localhost (the "Server unavailable / 404" problem).
func (LoginService) CompleteOAuthManual(ctx context.Context, code string) (map[string]string, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, fmt.Errorf("授權 code 不能為空")
	}
	if err := exchangeAndStore(ctx, code); err != nil {
		log.Printf("[Login] manual code exchange FAILED: %v", err)
		return nil, err
	}
	log.Printf("[Login] manual code exchange OK")
	return map[string]string{"status": "success"}, nil
}

func (LoginService) GetVisitorData(ctx context.Context) (string, error) {
	cfg, _ := config.Load()
	cookies := cfg.CookiesAll
	if cookies["VISITOR_INFO1_LIVE"] != "" {
		return cookies["VISITOR_INFO1_LIVE"], nil
	}
	return "", fmt.Errorf("無 VISITOR_INFO1_LIVE cookie")
}

type LoginQRCodeResult struct {
	URL  string `json:"url"`
	Code string `json:"code"`
}

func (LoginService) GetQRCode(ctx context.Context) (*LoginQRCodeResult, error) {
	return nil, fmt.Errorf("YouTube 不支援 QR Code 登入，請使用 OAuth 2.0 或匯入 Cookies")
}

type LoginPollResult struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Code         int    `json:"code"`
		Message      string `json:"message"`
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		Expiry       int64  `json:"expiry"`
	} `json:"data"`
}

func (LoginService) PollQRCode(ctx context.Context, qrcodeKey string) (*LoginPollResult, error) {
	return nil, fmt.Errorf("不支援")
}

func OpenBrowser(url string) error {
	return nil // mygo 會處理
}

func BuildOAuthURL() string {
	cfg, _ := config.Load()
	u, _ := url.Parse("https://accounts.google.com/o/oauth2/v2/auth")
	q := u.Query()
	q.Set("client_id", cfg.OAuthClientID)
	redirect := cfg.OAuthRedirectURI
	if redirect == "" {
		redirect = "http://localhost:8080/callback"
	}
	q.Set("redirect_uri", redirect)
	q.Set("response_type", "code")
	q.Set("scope", "https://www.googleapis.com/auth/youtube.readonly")
	q.Set("access_type", "offline")
	q.Set("prompt", "consent")
	q.Set("state", oauthState)
	u.RawQuery = q.Encode()
	return u.String()
}