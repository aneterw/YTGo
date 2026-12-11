package storage

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"ytgo/internal/config"
	"ytgo/internal/yt"
)

type Subscription struct {
	ChannelID    string    `json:"channel_id"`
	Name         string    `json:"name"`
	Avatar       string    `json:"avatar"`
	Subscribers  int       `json:"subscribers"`
	VideoCount   int       `json:"video_count"`
	SubscribedAt time.Time `json:"subscribed_at"`
	LastSync     time.Time `json:"last_sync"`
	NewVideos    int       `json:"new_videos"`
	IsOfficial   bool      `json:"is_official"` // true = from YouTube account subscriptions
}

var (
	subscriptions []Subscription
	subMutex      sync.RWMutex
	subLoaded     bool
)

const subscriptionsFile = "subscriptions.json"

func loadSubscriptions() error {
	subMutex.Lock()
	defer subMutex.Unlock()

	if subLoaded {
		return nil
	}

	path, err := subscriptionsPath()
	if err != nil {
		return err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			subscriptions = nil
			subLoaded = true
			return nil
		}
		return err
	}

	return json.Unmarshal(data, &subscriptions)
}

func saveSubscriptions() error {
	data, err := json.MarshalIndent(subscriptions, "", "  ")
	if err != nil {
		return err
	}
	path, _ := subscriptionsPath()
	return os.WriteFile(path, data, 0644)
}

func subscriptionsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	appDir := filepath.Join(dir, "YTGo")
	if err := os.MkdirAll(appDir, 0755); err != nil {
		return "", err
	}
	return filepath.Join(appDir, subscriptionsFile), nil
}

func GetSubscriptions() ([]Subscription, error) {
	if err := loadSubscriptions(); err != nil {
		return nil, err
	}
	subMutex.RLock()
	defer subMutex.RUnlock()
	result := make([]Subscription, len(subscriptions))
	copy(result, subscriptions)
	return result, nil
}

func configCookies() map[string]string {
	cfg, err := config.Load()
	if err != nil {
		return nil
	}
	cookies := make(map[string]string)
	for k, v := range cfg.CookiesAll {
		if v != "" {
			cookies[k] = v
		}
	}
	return cookies
}

func AddSubscription(channelID string) error {
	if err := loadSubscriptions(); err != nil {
		return err
	}
	subMutex.Lock()
	defer subMutex.Unlock()

	for _, sub := range subscriptions {
		if sub.ChannelID == channelID {
			return nil
		}
	}

	info, err := yt.GetChannelInfo(context.Background(), channelID, config.GetAPIKey())
	if err != nil {
		return err
	}

	sub := Subscription{
		ChannelID:    channelID,
		Name:         info.Name,
		Avatar:       info.Avatar,
		Subscribers:  info.Subscribers,
		VideoCount:   info.VideoCount,
		SubscribedAt: time.Now(),
	}
	subscriptions = append(subscriptions, sub)
	return saveSubscriptions()
}

func RemoveSubscription(channelID string) error {
	if err := loadSubscriptions(); err != nil {
		return err
	}
	subMutex.Lock()
	defer subMutex.Unlock()

	for i, sub := range subscriptions {
		if sub.ChannelID == channelID {
			subscriptions = append(subscriptions[:i], subscriptions[i+1:]...)
			break
		}
	}
	return saveSubscriptions()
}

func UpdateSubscriptionInfo(channelID string, info *yt.ChannelInfo) error {
	if err := loadSubscriptions(); err != nil {
		return err
	}
	subMutex.Lock()
	defer subMutex.Unlock()

	for i, sub := range subscriptions {
		if sub.ChannelID == channelID {
			subscriptions[i].Name = info.Name
			subscriptions[i].Avatar = info.Avatar
			subscriptions[i].Subscribers = info.Subscribers
			subscriptions[i].VideoCount = info.VideoCount
			break
		}
	}
	return saveSubscriptions()
}

func SyncSubscription(channelID string) ([]yt.VideoResult, error) {
	if err := loadSubscriptions(); err != nil {
		return nil, err
	}

	subMutex.Lock()
	var sub *Subscription
	for i := range subscriptions {
		if subscriptions[i].ChannelID == channelID {
			sub = &subscriptions[i]
			break
		}
	}
	subMutex.Unlock()

	if sub == nil {
		return nil, nil
	}

	videos, err := yt.GetChannelVideos(context.Background(), channelID, 1, 50, config.GetAPIKey())
	if err != nil {
		return nil, err
	}

	subMutex.Lock()
	sub.LastSync = time.Now()
	sub.NewVideos = len(videos.Results)
	err2 := saveSubscriptions()
	subMutex.Unlock()

	return videos.Results, err2
}

func SyncAllSubscriptions() (map[string][]yt.VideoResult, error) {
	subs, err := GetSubscriptions()
	if err != nil {
		return nil, err
	}

	result := make(map[string][]yt.VideoResult)
	for _, sub := range subs {
		videos, err := SyncSubscription(sub.ChannelID)
		if err == nil && len(videos) > 0 {
			result[sub.ChannelID] = videos
		}
	}
	return result, nil
}

func GetOfficialSubscriptions() ([]Subscription, error) {
	return GetSubscriptions()
}

func AddOfficialSubscriptions(subs []yt.Subscription) error {
	if err := loadSubscriptions(); err != nil {
		return err
	}
	subMutex.Lock()
	defer subMutex.Unlock()

	existing := make(map[string]bool)
	for _, s := range subscriptions {
		existing[s.ChannelID] = true
	}

	for _, s := range subs {
		if existing[s.ChannelID] {
			continue
		}
		subscriptions = append(subscriptions, Subscription{
			ChannelID:    s.ChannelID,
			Name:         s.Name,
			Avatar:       s.Avatar,
			SubscribedAt: time.Now(),
			IsOfficial:   true,
		})
	}
	return saveSubscriptions()
}

func ClearOfficialSubscriptions() error {
	if err := loadSubscriptions(); err != nil {
		return err
	}
	subMutex.Lock()
	defer subMutex.Unlock()

	filtered := make([]Subscription, 0)
	for _, sub := range subscriptions {
		if !sub.IsOfficial {
			filtered = append(filtered, sub)
		}
	}
	subscriptions = filtered
	return saveSubscriptions()
}

func ReplaceOfficialSubscriptions(subs []yt.Subscription) error {
	if err := loadSubscriptions(); err != nil {
		return err
	}
	subMutex.Lock()
	defer subMutex.Unlock()

	kept := make([]Subscription, 0, len(subscriptions))
	existing := make(map[string]bool)
	for _, sub := range subscriptions {
		if sub.IsOfficial {
			continue
		}
		kept = append(kept, sub)
		existing[sub.ChannelID] = true
	}

	now := time.Now()
	for _, s := range subs {
		if s.ChannelID == "" || existing[s.ChannelID] {
			continue
		}
		kept = append(kept, Subscription{
			ChannelID:    s.ChannelID,
			Name:         s.Name,
			Avatar:       s.Avatar,
			SubscribedAt: now,
			IsOfficial:   true,
		})
		existing[s.ChannelID] = true
	}
	subscriptions = kept
	return saveSubscriptions()
}