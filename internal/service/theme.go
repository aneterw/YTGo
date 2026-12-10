package service

import (
	"context"

	"ytgo/internal/theme"
)

type ThemeService struct{}

func (ThemeService) GetThemes(ctx context.Context) ([]string, error) {
	return []string{"dark", "light", "auto"}, nil
}

func (ThemeService) GetThemeCSS(ctx context.Context, themeName string) (string, error) {
	return theme.GetCSS(themeName), nil
}