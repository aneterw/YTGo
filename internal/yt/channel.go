package yt

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

func GetChannelInfo(ctx context.Context, channelID string, apiKey string) (*ChannelInfo, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("需要 YouTube Data API Key")
	}

	client := NewClient()
	params := map[string]string{
		"part":  "snippet,statistics,brandingSettings",
		"id":    channelID,
		"key":   apiKey,
	}

	u, _ := url.Parse("https://www.googleapis.com/youtube/v3/channels")
	q := u.Query()
	for k, v := range params {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()

	resp, err := client.R().SetContext(ctx).Get(u.String())
	if err != nil {
		return nil, err
	}

	var result struct {
		Items []struct {
			ID         string `json:"id"`
			Snippet    struct {
				Title       string `json:"title"`
				Description string `json:"description"`
				Thumbnails  struct {
					Default struct{ URL string } `json:"default"`
					Medium  struct{ URL string } `json:"medium"`
					High    struct{ URL string } `json:"high"`
				} `json:"thumbnails"`
			} `json:"snippet"`
			Statistics struct {
				SubscriberCount string `json:"subscriberCount"`
				VideoCount      string `json:"videoCount"`
			} `json:"statistics"`
		} `json:"items"`
	}

	if err := parseJSON(resp.Body(), &result); err != nil {
		return nil, err
	}

	if len(result.Items) == 0 {
		return nil, fmt.Errorf("channel not found")
	}

	item := result.Items[0]
	avatar := item.Snippet.Thumbnails.High.URL
	if avatar == "" {
		avatar = item.Snippet.Thumbnails.Medium.URL
	}
	if avatar == "" {
		avatar = item.Snippet.Thumbnails.Default.URL
	}

	subs, _ := strconv.Atoi(item.Statistics.SubscriberCount)
	videos, _ := strconv.Atoi(item.Statistics.VideoCount)

	return &ChannelInfo{
		ChannelID:   item.ID,
		Name:        item.Snippet.Title,
		Description: item.Snippet.Description,
		Avatar:      avatar,
		Subscribers: subs,
		VideoCount:  videos,
	}, nil
}

func GetChannelVideos(ctx context.Context, channelID string, page int, pageSize int, apiKey string) (*SearchPage, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("需要 YouTube Data API Key")
	}

	client := NewClient()
	params := map[string]string{
		"part":        "snippet",
		"channelId":   channelID,
		"type":        "video",
		"maxResults":  strconv.Itoa(pageSize),
		"order":       "date",
		"key":         apiKey,
	}

	u, _ := url.Parse("https://www.googleapis.com/youtube/v3/search")
	q := u.Query()
	for k, v := range params {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()

	resp, err := client.R().SetContext(ctx).Get(u.String())
	if err != nil {
		return nil, err
	}

	var result struct {
		Items          []rawSearchItem `json:"items"`
		NextPageToken  string          `json:"nextPageToken"`
		PrevPageToken  string          `json:"prevPageToken"`
		PageInfo       struct {
			TotalResults   int `json:"totalResults"`
			ResultsPerPage int `json:"resultsPerPage"`
		} `json:"pageInfo"`
	}

	if err := parseJSON(resp.Body(), &result); err != nil {
		return nil, err
	}

	results := toVideoResults(result.Items)
	total := result.PageInfo.TotalResults
	totalPages := (total + pageSize - 1) / pageSize
	if totalPages < 1 {
		totalPages = 1
	}

	return &SearchPage{
		Results:    results,
		Page:       page,
		PageSize:   pageSize,
		Total:      total,
		TotalPages: totalPages,
		NextToken:  result.NextPageToken,
	}, nil
}