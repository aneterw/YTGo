package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOAuthConfigPersistence(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("APPDATA", tmp)

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.OAuthRedirectURI != "http://localhost:8080/callback" {
		t.Fatalf("default redirect URI = %q", cfg.OAuthRedirectURI)
	}
	if cfg.OAuthClientID != "" || cfg.OAuthClientSecret != "" {
		t.Fatalf("expected empty OAuth credentials, got %q / %q", cfg.OAuthClientID, cfg.OAuthClientSecret)
	}

	cfg.OAuthClientID = "test-id"
	cfg.OAuthClientSecret = "test-secret"
	cfg.OAuthRedirectURI = "http://localhost:18080/cb"
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}

	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.OAuthClientID != "test-id" || got.OAuthClientSecret != "test-secret" || got.OAuthRedirectURI != "http://localhost:18080/cb" {
		t.Fatalf("OAuth config not persisted: %+v", got)
	}

	path := filepath.Join(tmp, "YTGo", configFileName)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("config file missing: %v", err)
	}
}

func TestLoadReturnsIndependentDefault(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("APPDATA", tmp)

	first, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	first.OAuthClientID = "mutated"
	second, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if second.OAuthClientID != "" {
		t.Fatalf("Load returned shared default: %q", second.OAuthClientID)
	}
}
