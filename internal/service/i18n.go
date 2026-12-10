package service

import (
	"context"

	"ytgo/internal/i18n"
)

type I18nService struct{}

func (I18nService) GetStrings(ctx context.Context, lang string) (map[string]string, error) {
	if err := i18n.Init(lang); err != nil {
		return nil, err
	}
	return i18n.GetAll(), nil
}

func (I18nService) SetLanguage(ctx context.Context, lang string) error {
	return i18n.SetLang(lang)
}

func (I18nService) GetLocales(ctx context.Context) ([]string, error) {
	return i18n.GetLocales(), nil
}

func (I18nService) GetCurrentLang(ctx context.Context) (string, error) {
	return i18n.GetLang(), nil
}