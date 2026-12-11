package storage

import (
	"testing"

	"ytgo/internal/yt"
)

func resetSubscriptions() {
	subscriptions = nil
	subLoaded = false
}

func TestReplaceOfficialSubscriptionsKeepsLocalAndReplacesOfficial(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("APPDATA", tmp)
	resetSubscriptions()

	subscriptions = []Subscription{
		{ChannelID: "local-1", Name: "Local", IsOfficial: false},
		{ChannelID: "official-old", Name: "Old", IsOfficial: true},
	}
	if err := saveSubscriptions(); err != nil {
		t.Fatal(err)
	}

	err := ReplaceOfficialSubscriptions([]yt.Subscription{
		{ChannelID: "official-new", Name: "New"},
	})
	if err != nil {
		t.Fatal(err)
	}

	resetSubscriptions()
	got, err := GetSubscriptions()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 subscriptions, got %d: %+v", len(got), got)
	}
	byID := map[string]Subscription{}
	for _, s := range got {
		byID[s.ChannelID] = s
	}
	if _, ok := byID["local-1"]; !ok {
		t.Fatal("local subscription was removed")
	}
	if _, ok := byID["official-old"]; ok {
		t.Fatal("stale official subscription was not removed")
	}
	newSub, ok := byID["official-new"]
	if !ok || !newSub.IsOfficial {
		t.Fatalf("new official subscription missing or not flagged: %+v", newSub)
	}
}

func TestReplaceOfficialSubscriptionsSkipsDuplicatesOfLocal(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("APPDATA", tmp)
	resetSubscriptions()

	subscriptions = []Subscription{{ChannelID: "same", Name: "Local", IsOfficial: false}}
	if err := saveSubscriptions(); err != nil {
		t.Fatal(err)
	}

	if err := ReplaceOfficialSubscriptions([]yt.Subscription{{ChannelID: "same", Name: "Official"}}); err != nil {
		t.Fatal(err)
	}

	resetSubscriptions()
	got, err := GetSubscriptions()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].IsOfficial {
		t.Fatalf("expected one local-only subscription, got %+v", got)
	}
}
