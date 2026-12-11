package yt

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	"ytgo/internal/config"
)

var (
	OAuth2Config = &oauth2.Config{
		ClientID:     "",
		ClientSecret: "",
		RedirectURL:  "http://localhost:8080/callback",
		Scopes: []string{
			"https://www.googleapis.com/auth/youtube.readonly",
		},
		Endpoint: google.Endpoint,
	}
)

var subscriptionsEndpoint = "https://www.googleapis.com/youtube/v3/subscriptions"

func SyncOAuthConfig() {
	cfg, err := config.Load()
	if err != nil {
		return
	}
	OAuth2Config.ClientID = cfg.OAuthClientID
	OAuth2Config.ClientSecret = cfg.OAuthClientSecret
	if cfg.OAuthRedirectURI != "" {
		OAuth2Config.RedirectURL = cfg.OAuthRedirectURI
	}
}

func OAuthCredentialsConfigured() bool {
	cfg, err := config.Load()
	if err != nil {
		return false
	}
	return cfg.OAuthClientID != "" && !strings.HasPrefix(cfg.OAuthClientID, "YOUR_") &&
		cfg.OAuthClientSecret != "" && !strings.HasPrefix(cfg.OAuthClientSecret, "YOUR_")
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	Expiry       int64  `json:"expiry"`
	TokenType    string `json:"token_type"`
}

func GetAuthURL(state string) string {
	SyncOAuthConfig()
	return OAuth2Config.AuthCodeURL(state,
		oauth2.AccessTypeOffline,
		oauth2.SetAuthURLParam("prompt", "consent"),
	)
}

func ExchangeCode(ctx context.Context, code string) (*TokenResponse, error) {
	SyncOAuthConfig()
	token, err := OAuth2Config.Exchange(ctx, code)
	if err != nil {
		return nil, err
	}
	return &TokenResponse{
		AccessToken:  token.AccessToken,
		RefreshToken: token.RefreshToken,
		Expiry:       token.Expiry.Unix(),
		TokenType:    token.TokenType,
	}, nil
}

func RefreshAccessToken(ctx context.Context, refreshToken string) (*TokenResponse, error) {
	SyncOAuthConfig()
	if OAuth2Config.ClientID == "" || strings.HasPrefix(OAuth2Config.ClientID, "YOUR_") {
		return nil, fmt.Errorf("尚未設定 OAuth Client ID，請先在設定中完成 OAuth 設定")
	}
	token := &oauth2.Token{
		RefreshToken: refreshToken,
		Expiry:       time.Now().Add(-time.Hour),
	}
	newToken, err := OAuth2Config.TokenSource(ctx, token).Token()
	if err != nil {
		return nil, err
	}
	return &TokenResponse{
		AccessToken:  newToken.AccessToken,
		RefreshToken: newToken.RefreshToken,
		Expiry:       newToken.Expiry.Unix(),
		TokenType:    newToken.TokenType,
	}, nil
}

func GetSubscriptions(ctx context.Context, accessToken string) ([]Subscription, error) {
	client := &http.Client{}
	subs := make([]Subscription, 0)
	pageToken := ""
	seenTokens := map[string]bool{}

	for page := 0; page < 100; page++ {
		u := subscriptionsEndpoint + "?part=snippet&mine=true&maxResults=50"
		if pageToken != "" {
			u += "&pageToken=" + url.QueryEscape(pageToken)
		}
		req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+accessToken)
		req.Header.Set("Accept", "application/json")

		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
			resp.Body.Close()
			return nil, fmt.Errorf("YouTube API 回傳 %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		}

		var result struct {
			Items []struct {
				Snippet struct {
					ResourceID struct {
						ChannelID string `json:"channelId"`
					} `json:"resourceId"`
					Title      string `json:"title"`
					Thumbnails struct {
						Default struct{ URL string } `json:"default"`
						High    struct{ URL string } `json:"high"`
					} `json:"thumbnails"`
				} `json:"snippet"`
			} `json:"items"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			resp.Body.Close()
			return nil, err
		}
		resp.Body.Close()

		for _, item := range result.Items {
			avatar := item.Snippet.Thumbnails.High.URL
			if avatar == "" {
				avatar = item.Snippet.Thumbnails.Default.URL
			}
			subs = append(subs, Subscription{
				ChannelID: item.Snippet.ResourceID.ChannelID,
				Name:      item.Snippet.Title,
				Avatar:    avatar,
			})
		}

		if result.NextPageToken == "" || seenTokens[result.NextPageToken] {
			break
		}
		seenTokens[result.NextPageToken] = true
		pageToken = result.NextPageToken
	}
	return subs, nil
}

func GetPlaylistItems(ctx context.Context, playlistID, accessToken string) ([]VideoResult, error) {
	client := &http.Client{}
	u := "https://www.googleapis.com/youtube/v3/playlistItems?part=snippet&playlistId=" + playlistID + "&maxResults=50"
	req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result struct {
		Items []struct {
			Snippet struct {
				ResourceID struct {
					VideoID string `json:"videoId"`
				} `json:"resourceId"`
				Title        string `json:"title"`
				ChannelTitle string `json:"channelTitle"`
				ChannelID    string `json:"channelId"`
				Description  string `json:"description"`
				PublishedAt  string `json:"publishedAt"`
				Thumbnails   struct {
					Medium struct{ URL string } `json:"medium"`
					High   struct{ URL string } `json:"high"`
				} `json:"thumbnails"`
			} `json:"snippet"`
		} `json:"items"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	videos := make([]VideoResult, 0, len(result.Items))
	for _, item := range result.Items {
		pubAt, _ := time.Parse(time.RFC3339, item.Snippet.PublishedAt)
		cover := item.Snippet.Thumbnails.High.URL
		if cover == "" {
			cover = item.Snippet.Thumbnails.Medium.URL
		}
		videos = append(videos, VideoResult{
			VideoID:     item.Snippet.ResourceID.VideoID,
			Title:       item.Snippet.Title,
			Cover:       cover,
			ChannelName: item.Snippet.ChannelTitle,
			ChannelID:   item.Snippet.ChannelID,
			PublishedAt: pubAt,
			Description: item.Snippet.Description,
		})
	}
	return videos, nil
}

func GetWatchHistory(ctx context.Context, accessToken string) ([]VideoResult, error) {
	return nil, fmt.Errorf("觀看歷史需要 InnerTube API")
}

func GetHistoryViaInnerTube(ctx context.Context, cookies map[string]string) ([]VideoResult, error) {
	return nil, fmt.Errorf("not implemented")
}

type InnerTubeContext struct {
	Client struct {
		ClientName    string `json:"clientName"`
		ClientVersion string `json:"clientVersion"`
		OSName        string `json:"osName"`
		OSVersion     string `json:"osVersion"`
		Platform      string `json:"platform"`
		UserAgent     string `json:"userAgent"`
	} `json:"client"`
	User struct {
		LockedSafetyMode bool `json:"lockedSafetyMode"`
	} `json:"user"`
	Request struct {
		UseSsl              bool   `json:"useSsl"`
		InternalExperimentFlags []string `json:"internalExperimentFlags"`
		ConsistencyTokenJars []interface{} `json:"consistencyTokenJars"`
	} `json:"request"`
}

func DefaultInnerTubeContext() *InnerTubeContext {
	return &InnerTubeContext{
		Client: struct {
			ClientName    string `json:"clientName"`
			ClientVersion string `json:"clientVersion"`
			OSName        string `json:"osName"`
			OSVersion     string `json:"osVersion"`
			Platform      string `json:"platform"`
			UserAgent     string `json:"userAgent"`
		}{
			ClientName:    "WEB",
			ClientVersion: "2.20241209.00.00",
			OSName:        "Windows",
			OSVersion:     "10.0",
			Platform:      "DESKTOP",
			UserAgent:     "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
		},
	}
}

func BuildInnerTubeRequest(ctx context.Context, endpoint string, payload map[string]interface{}, cookies map[string]string) (*http.Request, error) {
	body, _ := json.Marshal(payload)
	u := "https://www.youtube.com/youtubei/v1/" + endpoint + "?key=AIzaSyAO_FJ2SlqU8Q4STEHLGCilw_Y9_11qcW8"
	req, _ := http.NewRequestWithContext(ctx, "POST", u, strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Origin", "https://www.youtube.com")
	req.Header.Set("Referer", "https://www.youtube.com/")

	for name, value := range cookies {
		req.AddCookie(&http.Cookie{Name: name, Value: value, Domain: ".youtube.com"})
	}
	return req, nil
}