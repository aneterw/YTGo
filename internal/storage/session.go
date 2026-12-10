package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type AppSession struct {
	View      string `json:"view"`       // "search" | "up" | "subscriptions" | "history"
	Tab       string `json:"tab"`
	Keyword   string `json:"keyword"`
	Page      int    `json:"page"`
	ChannelID string `json:"channel_id"` // YouTube channel ID instead of up_mid
	UpPage    int    `json:"up_page"`
	UpOrigin  string `json:"up_origin"` // "search" | "subscriptions"
}

const sessionFile = "session.json"

func sessionPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	appDir := filepath.Join(dir, "YTGo")
	if err := os.MkdirAll(appDir, 0755); err != nil {
		return "", err
	}
	return filepath.Join(appDir, sessionFile), nil
}

func SaveSession(s AppSession) error {
	path, err := sessionPath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func LoadSession() (AppSession, error) {
	var s AppSession
	path, err := sessionPath()
	if err != nil {
		return s, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return AppSession{}, nil
		}
		return s, err
	}
	_ = json.Unmarshal(data, &s)
	return s, nil
}