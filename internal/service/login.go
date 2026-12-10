package service

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ytgo/internal/config"
	"ytgo/internal/storage"
	"ytgo/internal/yt"
)

type LoginService struct{}

var oauthState = "ytgo_oauth_state"

func (LoginService) GetAuthURL(ctx context.Context) (string, error) {
	return yt.GetAuthURL(oauthState), nil
}

func (LoginService) HandleCallback(ctx context.Context, code, state string) (map[string]string, error) {
	if state != oauthState {
		return nil, fmt.Errorf("無效的 OAuth state")
	}

	tokenResp, err := yt.ExchangeCode(ctx, code)
	if err != nil {
		return nil, err
	}

	cfg, err := config.Load()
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

	subs, err := yt.GetSubscriptions(ctx, tokenResp.AccessToken)
	if err == nil {
		_ = storage.AddOfficialSubscriptions(subs)
	}

	return map[string]string{
		"access_token":  tokenResp.AccessToken,
		"refresh_token": tokenResp.RefreshToken,
	}, nil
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
	// 簡單的本地 HTTP 伺服器接收 OAuth 回調
	// 實際上 mygo 可能有更好的方式，這裡先留接口
	return "", fmt.Errorf("請使用外部瀏覽器完成 OAuth")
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
	return &OAuthConfig{
		ClientID:     "YOUR_CLIENT_ID",
		ClientSecret: "YOUR_CLIENT_SECRET",
		RedirectURI:  "http://localhost:8080/callback",
	}, nil
}

func (LoginService) SetOAuthConfig(ctx context.Context, cfg *OAuthConfig) error {
	// 更新 yt.OAuth2Config
	yt.OAuth2Config.ClientID = cfg.ClientID
	yt.OAuth2Config.ClientSecret = cfg.ClientSecret
	yt.OAuth2Config.RedirectURL = cfg.RedirectURI
	return nil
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

func StartLocalCallbackServer(port int) (string, error) {
	codeChan := make(chan string, 1)
	errChan := make(chan error, 1)

	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		code := r.URL.Query().Get("code")
		state := r.URL.Query().Get("state")
		if code != "" && state == oauthState {
			codeChan <- code
			w.Write([]byte("登入成功！請關閉此視窗並返回 YTGo。"))
		} else {
			errChan <- fmt.Errorf("無效的回調參數")
			http.Error(w, "Invalid callback", 400)
		}
	})

	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", port),
		Handler: mux,
	}

	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errChan <- err
		}
	}()

	select {
	case code := <-codeChan:
		server.Close()
		return code, nil
	case err := <-errChan:
		server.Close()
		return "", err
	case <-time.After(3 * time.Minute):
		server.Close()
		return "", fmt.Errorf("OAuth 逾時")
	}
}

func OpenBrowser(url string) error {
	return nil // mygo 會處理
}

func BuildOAuthURL() string {
	u, _ := url.Parse("https://accounts.google.com/o/oauth2/v2/auth")
	q := u.Query()
	q.Set("client_id", "YOUR_CLIENT_ID")
	q.Set("redirect_uri", "http://localhost:8080/callback")
	q.Set("response_type", "code")
	q.Set("scope", strings.Join([]string{
		"https://www.googleapis.com/auth/youtube.readonly",
		"https://www.googleapis.com/auth/youtubepartner",
	}, " "))
	q.Set("access_type", "offline")
	q.Set("prompt", "consent")
	q.Set("state", oauthState)
	u.RawQuery = q.Encode()
	return u.String()
}