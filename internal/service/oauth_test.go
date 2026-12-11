package service

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOAuthLoginFlowReportsCallbackError(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("APPDATA", tmp)

	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	probe.Close()

	redirect := fmt.Sprintf("http://localhost:%d/cb", port)
	appDir := filepath.Join(tmp, "YTGo")
	if err := os.MkdirAll(appDir, 0755); err != nil {
		t.Fatal(err)
	}
	cfgData := fmt.Sprintf(`{"oauth_client_id":"id","oauth_client_secret":"secret","oauth_redirect_uri":%q}`, redirect)
	if err := os.WriteFile(filepath.Join(appDir, "ytgo_config.json"), []byte(cfgData), 0644); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	authURL, err := (LoginService{}).StartOAuthLogin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	state := u.Query().Get("state")
	if state == "" {
		t.Fatal("auth URL is missing state")
	}
	if u.Query().Get("prompt") != "consent" {
		t.Fatalf("auth URL missing prompt=consent: %s", authURL)
	}
	if u.Query().Get("access_type") != "offline" {
		t.Fatalf("auth URL missing access_type=offline: %s", authURL)
	}
	if u.Query().Get("redirect_uri") != redirect {
		t.Fatalf("redirect_uri = %q, want %q", u.Query().Get("redirect_uri"), redirect)
	}

	callback := fmt.Sprintf("http://127.0.0.1:%d/cb?error=access_denied&state=%s", port, url.QueryEscape(state))
	resp, err := http.Get(callback)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "授權失敗") {
		t.Fatalf("unexpected callback page: %s", body)
	}

	var status map[string]string
	for i := 0; i < 50; i++ {
		status, err = (LoginService{}).GetOAuthLoginStatus(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if status["status"] == "error" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if status["status"] != "error" {
		t.Fatalf("expected error status, got %+v", status)
	}
	if !strings.Contains(status["message"], "access_denied") {
		t.Fatalf("error message should mention access_denied, got %q", status["message"])
	}

	badCallback := fmt.Sprintf("http://127.0.0.1:%d/cb?code=fake&state=wrong", port)
	resp2, err := http.Get(badCallback)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	for i := 0; i < 50; i++ {
		status, err = (LoginService{}).GetOAuthLoginStatus(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(status["message"], "無效的 OAuth 回應") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(status["message"], "無效的 OAuth 回應") {
		t.Fatalf("invalid state was not rejected, status = %+v", status)
	}

	if err := (LoginService{}).CancelOAuthLogin(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestOAuthLoginRequiresCredentials(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("APPDATA", tmp)

	if _, err := (LoginService{}).StartOAuthLogin(context.Background()); err == nil {
		t.Fatal("expected error when OAuth credentials are missing")
	}
}
