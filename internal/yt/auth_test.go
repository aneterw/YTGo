package yt

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, dir, clientID, secret, redirect string) {
	t.Helper()
	appDir := filepath.Join(dir, "YTGo")
	if err := os.MkdirAll(appDir, 0755); err != nil {
		t.Fatal(err)
	}
	data := fmt.Sprintf(`{"oauth_client_id":%q,"oauth_client_secret":%q,"oauth_redirect_uri":%q}`, clientID, secret, redirect)
	if err := os.WriteFile(filepath.Join(appDir, "ytgo_config.json"), []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestOAuthCredentialsConfigured(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("APPDATA", tmp)

	if OAuthCredentialsConfigured() {
		t.Fatal("empty config should not report configured credentials")
	}

	writeConfig(t, tmp, "YOUR_CLIENT_ID", "secret", "http://localhost:8080/callback")
	if OAuthCredentialsConfigured() {
		t.Fatal("placeholder client ID should not count as configured")
	}

	writeConfig(t, tmp, "real-id.apps.googleusercontent.com", "GOCSPX-secret", "http://localhost:8080/callback")
	if !OAuthCredentialsConfigured() {
		t.Fatal("valid client ID and secret should be configured")
	}
}

func TestGetSubscriptionsPaginatesAllPages(t *testing.T) {
	original := subscriptionsEndpoint
	defer func() { subscriptionsEndpoint = original }()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("pageToken") {
		case "":
			fmt.Fprint(w, `{"items":[{"snippet":{"resourceId":{"channelId":"c1"},"title":"One","thumbnails":{"high":{"url":"h1"}}}}],"nextPageToken":"p2"}`)
		case "p2":
			fmt.Fprint(w, `{"items":[{"snippet":{"resourceId":{"channelId":"c2"},"title":"Two","thumbnails":{"default":{"url":"d2"}}}}],"nextPageToken":"p3"}`)
		case "p3":
			fmt.Fprint(w, `{"items":[{"snippet":{"resourceId":{"channelId":"c3"},"title":"Three"}}]}`)
		default:
			t.Errorf("unexpected pageToken: %q", r.URL.Query().Get("pageToken"))
		}
	}))
	defer server.Close()
	subscriptionsEndpoint = server.URL

	subs, err := GetSubscriptions(context.Background(), "token")
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 3 {
		t.Fatalf("expected 3 subscriptions across all pages, got %d: %+v", len(subs), subs)
	}
	if subs[0].ChannelID != "c1" || subs[0].Avatar != "h1" {
		t.Fatalf("first subscription wrong: %+v", subs[0])
	}
	if subs[1].Avatar != "d2" {
		t.Fatalf("fallback thumbnail not used: %+v", subs[1])
	}
	if subs[2].ChannelID != "c3" {
		t.Fatalf("last page missing: %+v", subs[2])
	}
}

func TestGetSubscriptionsReportsAPIError(t *testing.T) {
	original := subscriptionsEndpoint
	defer func() { subscriptionsEndpoint = original }()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":"invalid token"}`)
	}))
	defer server.Close()
	subscriptionsEndpoint = server.URL

	_, err := GetSubscriptions(context.Background(), "bad")
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected HTTP 401 error, got %v", err)
	}
}

func TestSyncOAuthConfigUsesSavedCredentials(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("APPDATA", tmp)
	writeConfig(t, tmp, "saved-id", "saved-secret", "http://localhost:18080/cb")

	SyncOAuthConfig()
	if OAuth2Config.ClientID != "saved-id" || OAuth2Config.ClientSecret != "saved-secret" {
		t.Fatalf("OAuth2Config not synced: %+v", OAuth2Config)
	}
	if OAuth2Config.RedirectURL != "http://localhost:18080/cb" {
		t.Fatalf("redirect URL = %q", OAuth2Config.RedirectURL)
	}
}
