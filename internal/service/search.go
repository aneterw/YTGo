package service

import (
	"context"
	"fmt"
	"log"

	"ytgo/internal/config"
	"ytgo/internal/storage"
	"ytgo/internal/yt"
)

var BuildID string

type SearchService struct{}

func (SearchService) Search(ctx context.Context, keyword string, page int, pageToken string) (*yt.SearchPage, error) {
	log.Printf("[Search] called: keyword=%q page=%d", keyword, page)
	if page <= 0 {
		page = 1
	}
	const perPage = 30
	const maxCount = 180 // pages 1-6

	// Fast first page: fetch 30 now and top up to 180 in the background so the
	// UI can immediately show page 1 while pages 2-6 fill in.
	if page == 1 {
		if list, err := yt.YTDLPSearchCached(ctx, keyword, perPage); err == nil && len(list) >= perPage {
			go yt.YTDLPSearchCached(context.Background(), keyword, maxCount)
			// Enrich first 30 with like_count + published_at via YouTube Data API
			ids := make([]string, len(list))
			for i, v := range list {
				ids[i] = v.VideoID
			}
			cfg, _ := config.Load()
			if cfg.APIKey != "" {
				metas := yt.GetVideoMetas(ctx, ids, cfg.APIKey)
				for i := range list {
					if meta, ok := metas[list[i].VideoID]; ok {
						if meta.LikeCount > 0 {
							list[i].LikeCount = int(meta.LikeCount)
						}
						if meta.ViewCount > 0 {
							list[i].ViewCount = int(meta.ViewCount)
						}
						if !meta.PublishedAt.IsZero() {
							list[i].PublishedAt = meta.PublishedAt
						}
						if meta.Duration != "" {
							list[i].Duration = meta.Duration
						}
					}
				}
			}
			res := sliceSearchPage(list, keyword, 1, perPage, maxCount)
			// We're topping up to 180 in the background, so tell the UI more
			// pages exist even though this 30-result page looks complete.
			res.NextToken = "2"
			log.Printf("[Search] OK (fast p1): %d results, bg-filling %d", len(res.Results), maxCount)
			_ = storage.AddKeywordHistory(keyword)
			return res, nil
		}
	}

	list, err := yt.YTDLPSearchCached(ctx, keyword, maxCount)
	if err != nil {
		log.Printf("[Search] FAILED: %v", err)
		return nil, err
	}
	// Enrich all videos with like_count + published_at via YouTube Data API
	cfg, _ := config.Load()
	if cfg.APIKey != "" && len(list) > 0 {
		ids := make([]string, len(list))
		for i, v := range list {
			ids[i] = v.VideoID
		}
		metas := yt.GetVideoMetas(ctx, ids, cfg.APIKey)
		for i := range list {
			if meta, ok := metas[list[i].VideoID]; ok {
				if meta.LikeCount > 0 {
					list[i].LikeCount = int(meta.LikeCount)
				}
				if meta.ViewCount > 0 {
					list[i].ViewCount = int(meta.ViewCount)
				}
				if !meta.PublishedAt.IsZero() {
					list[i].PublishedAt = meta.PublishedAt
				}
				if meta.Duration != "" {
					list[i].Duration = meta.Duration
				}
			}
		}
	}
	res := sliceSearchPage(list, keyword, page, perPage, maxCount)
	log.Printf("[Search] OK: %d results, page %d/%d", len(list), res.Page, res.TotalPages)
	_ = storage.AddKeywordHistory(keyword)
	return res, nil
}

// sliceSearchPage slices a cached result list into `page` (1-based) and reports
// the next-token presence so the UI keeps paging until the list is exhausted.
func sliceSearchPage(list []yt.VideoResult, keyword string, page, perPage, maxPages int) *yt.SearchPage {
	if len(list) == 0 {
		return &yt.SearchPage{Results: []yt.VideoResult{}, Page: page, TotalPages: 1}
	}
	start := (page - 1) * perPage
	if start >= len(list) {
		return &yt.SearchPage{Results: []yt.VideoResult{}, Page: page, Total: len(list)}
	}
	end := start + perPage
	if end > len(list) {
		end = len(list)
	}
	totalPages := (len(list) + perPage - 1) / perPage
	if totalPages > maxPages {
		totalPages = maxPages
	}
	next := ""
	if page < maxPages && len(list) > end {
		next = fmt.Sprintf("%d", page+1)
	}
	return &yt.SearchPage{
		Results:    list[start:end],
		Page:       page,
		PageSize:   perPage,
		Total:      len(list),
		TotalPages: totalPages,
		NextToken:  next,
	}
}

func (SearchService) Ping(ctx context.Context) (string, error) {
	return "pong", nil
}

func (SearchService) BuildID(ctx context.Context) (string, error) {
	return BuildID, nil
}

func (SearchService) SearchChannel(ctx context.Context, keyword string, page int) ([]yt.ChannelInfo, error) {
	if page <= 0 {
		page = 1
	}
	// YouTube Data API doesn't have a direct channel search with pagination like this
	// We'll use search.list with type=channel
	return nil, nil // TODO: implement channel search
}

func (SearchService) GetChannelVideos(ctx context.Context, channelID string, page int) ([]yt.VideoResult, error) {
	if page <= 0 {
		page = 1
	}
	cfg, _ := config.Load()
	res, err := yt.GetChannelVideos(ctx, channelID, page, 40, cfg.APIKey)
	if err != nil {
		return nil, err
	}
	return res.Results, nil
}

func (SearchService) GetChannelVideosPaged(ctx context.Context, channelID string, page int) (*yt.SearchPage, error) {
	if page <= 0 {
		page = 1
	}
	const perPage = 30
	const maxCount = 180 // pages 1-6

	// Fast first page: fetch 30 now and top up to 180 in the background so the
	// channel grid appears immediately while later pages are still loading.
	if page == 1 {
		if list, err := yt.YTDLPChannelCached(ctx, channelID, perPage); err == nil && len(list) >= perPage {
			go yt.YTDLPChannelCached(context.Background(), channelID, maxCount)
			res := sliceSearchPage(list, "", 1, perPage, maxCount)
			res.TotalPages = maxCount / perPage
			res.NextToken = "2"
			log.Printf("[Channel] OK (fast p1): %d results, bg-filling %d", len(res.Results), maxCount)
			return res, nil
		}
	}

	list, err := yt.YTDLPChannelCached(ctx, channelID, maxCount)
	if err != nil {
		return nil, err
	}
	return sliceSearchPage(list, "", page, perPage, maxCount), nil
}

func (SearchService) GetChannelInfo(ctx context.Context, channelID string) (*yt.ChannelInfo, error) {
	cfg, _ := config.Load()
	return yt.GetChannelInfo(ctx, channelID, cfg.APIKey)
}

func (SearchService) GetLastResults(ctx context.Context) ([]storage.WatchHistoryItem, error) {
	return storage.GetLastResults()
}

func (SearchService) ClearLastResults(ctx context.Context) error {
	return storage.ClearLastResults()
}