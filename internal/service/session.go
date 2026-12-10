package service

import (
	"context"

	"ytgo/internal/storage"
)

type SessionService struct{}

func (SessionService) SaveSession(ctx context.Context, s storage.AppSession) error {
	return storage.SaveSession(s)
}

func (SessionService) GetSession(ctx context.Context) (storage.AppSession, error) {
	return storage.LoadSession()
}