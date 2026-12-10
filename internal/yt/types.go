package yt

import "time"

type VideoResult struct {
	VideoID      string    `json:"video_id"`
	Title        string    `json:"title"`
	Cover        string    `json:"cover"`
	ChannelName  string    `json:"channel_name"`
	ChannelID    string    `json:"channel_id"`
	Duration     string    `json:"duration"`
	ViewCount    int       `json:"view_count"`
	LikeCount    int       `json:"like_count"`
	PublishedAt  time.Time `json:"published_at"`
	Description  string    `json:"description"`
}

type ChannelInfo struct {
	ChannelID   string `json:"channel_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Avatar      string `json:"avatar"`
	Subscribers int    `json:"subscribers"`
	VideoCount  int    `json:"video_count"`
}

type SearchPage struct {
	Results    []VideoResult `json:"results"`
	Page       int           `json:"page"`
	PageSize   int           `json:"page_size"`
	Total      int           `json:"total"`
	TotalPages int           `json:"total_pages"`
	NextToken  string        `json:"next_token"`
}

type Subscription struct {
	ChannelID string `json:"channel_id"`
	Name      string `json:"name"`
	Avatar    string `json:"avatar"`
}