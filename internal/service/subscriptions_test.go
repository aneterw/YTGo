package service

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ytgo/internal/storage"
)

func writeSubscriptionsFile(t *testing.T, dir, data string) {
	t.Helper()
	appDir := filepath.Join(dir, "YTGo")
	if err := os.MkdirAll(appDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "subscriptions.json"), []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestSubscriptionSplitAndNoOAuthFetch(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("APPDATA", tmp)
	writeSubscriptionsFile(t, tmp, `[
		{"channel_id":"local-1","name":"Local","is_official":false},
		{"channel_id":"official-1","name":"Official","is_official":true}
	]`)

	ctx := context.Background()

	local, err := (SubscriptionService{}).GetSubscriptions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(local) != 1 || local[0].ChannelID != "local-1" {
		t.Fatalf("local list should exclude official subs, got %+v", local)
	}

	official, err := (SubscriptionService{}).GetOfficialSubscriptions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(official) != 0 {
		t.Fatalf("no OAuth token should return no official subs, got %+v", official)
	}

	data, err := os.ReadFile(filepath.Join(tmp, "YTGo", "subscriptions.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "official-1") {
		t.Fatal("subscriptions.json was modified even without OAuth")
	}

	if _, err := storage.GetSubscriptions(); err != nil {
		t.Fatal(err)
	}
}
