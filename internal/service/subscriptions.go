package service

import (
	"context"
	"strings"
	"time"

	"ytgo/internal/config"
	"ytgo/internal/storage"
	"ytgo/internal/yt"
)

type SubscriptionService struct{}

func (SubscriptionService) GetSubscriptions(ctx context.Context) ([]storage.Subscription, error) {
	subs, err := storage.GetSubscriptions()
	if err != nil {
		return nil, err
	}
	cfg, _ := config.Load()
	apiKey := cfg.APIKey
	for i := range subs {
		if subs[i].Avatar != "" && !strings.Contains(subs[i].Avatar, "/fs-face/") {
			continue
		}
		if apiKey != "" {
			info, err := yt.GetChannelInfo(ctx, subs[i].ChannelID, apiKey)
			if err == nil && info.Avatar != "" {
				_ = storage.UpdateSubscriptionInfo(subs[i].ChannelID, info)
				subs[i].Avatar = info.Avatar
			}
		}
	}
	return subs, nil
}

func (SubscriptionService) AddSubscription(ctx context.Context, channelID string) error {
	return storage.AddSubscription(channelID)
}

func (SubscriptionService) RemoveSubscription(ctx context.Context, channelID string) error {
	return storage.RemoveSubscription(channelID)
}

func (SubscriptionService) SyncSubscription(ctx context.Context, channelID string) ([]yt.VideoResult, error) {
	return storage.SyncSubscription(channelID)
}

func (SubscriptionService) SyncAllSubscriptions(ctx context.Context) (map[string][]yt.VideoResult, error) {
	return storage.SyncAllSubscriptions()
}

func (SubscriptionService) GetOfficialSubscriptions(ctx context.Context) ([]storage.Subscription, error) {
	cfg, _ := config.Load()
	if cfg.OAuthToken.AccessToken == "" {
		return nil, nil
	}

	if cfg.IsTokenExpired() {
		token, err := yt.RefreshAccessToken(ctx, cfg.OAuthToken.RefreshToken)
		if err != nil {
			return nil, err
		}
		cfg.OAuthToken = config.OAuthToken{
			AccessToken:  token.AccessToken,
			RefreshToken: token.RefreshToken,
			Expiry:       token.Expiry,
			TokenType:    token.TokenType,
		}
		_ = cfg.Save()
	}

	subs, err := yt.GetSubscriptions(ctx, cfg.OAuthToken.AccessToken)
	if err != nil {
		return nil, err
	}

	_ = storage.AddOfficialSubscriptions(subs)

	officialSubs := make([]storage.Subscription, 0, len(subs))
	now := time.Now()
	for _, s := range subs {
		officialSubs = append(officialSubs, storage.Subscription{
			ChannelID:    s.ChannelID,
			Name:         s.Name,
			Avatar:       s.Avatar,
			IsOfficial:   true,
			SubscribedAt: now,
		})
	}
	return officialSubs, nil
}

func (SubscriptionService) ClearOfficialSubscriptions(ctx context.Context) error {
	return storage.ClearOfficialSubscriptions()
}