package service

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"ytgo/internal/config"
	"ytgo/internal/storage"
	"ytgo/internal/yt"
)

type SubscriptionService struct{}

func (SubscriptionService) GetSubscriptions(ctx context.Context) ([]storage.Subscription, error) {
	all, err := storage.GetSubscriptions()
	if err != nil {
		return nil, err
	}
	subs := make([]storage.Subscription, 0, len(all))
	for _, s := range all {
		if !s.IsOfficial {
			subs = append(subs, s)
		}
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

	accessToken := cfg.OAuthToken.AccessToken
	if cfg.IsTokenExpired() {
		if cfg.OAuthToken.RefreshToken == "" {
			return nil, fmt.Errorf("OAuth 登入已過期且沒有 Refresh Token，請重新登入")
		}
		token, err := yt.RefreshAccessToken(ctx, cfg.OAuthToken.RefreshToken)
		if err != nil {
			return nil, fmt.Errorf("更新 OAuth 登入失敗: %w，請重新登入", err)
		}
		cfg.OAuthToken = config.OAuthToken{
			AccessToken:  token.AccessToken,
			RefreshToken: token.RefreshToken,
			Expiry:       token.Expiry,
			TokenType:    token.TokenType,
		}
		if err := cfg.Save(); err != nil {
			log.Printf("[Subscriptions] save refreshed token failed: %v", err)
		}
		accessToken = token.AccessToken
	}

	subs, err := yt.GetSubscriptions(ctx, accessToken)
	if err != nil {
		return nil, err
	}
	if err := storage.ReplaceOfficialSubscriptions(subs); err != nil {
		log.Printf("[Subscriptions] save official subscriptions failed: %v", err)
	}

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