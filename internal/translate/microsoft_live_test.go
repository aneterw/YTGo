package translate

import (
	"context"
	"os"
	"testing"
)

func TestMicrosoftLive(t *testing.T) {
	key := os.Getenv("TRANSLATOR_KEY")
	endpoint := os.Getenv("TRANSLATOR_ENDPOINT")
	region := os.Getenv("TRANSLATOR_REGION")
	if key == "" || endpoint == "" || region == "" {
		t.Skip("需設定 TRANSLATOR_KEY/ENDPOINT/REGION")
	}
	cfg := MicrosoftConfig{Key: key, Endpoint: endpoint, Region: region}
	ctx := context.Background()
	lines := []string{"桌面的捷径突然都不见了，要如何处理让它再次出现？"}
	result, err := MicrosoftTranslateForTest(ctx, "zh-Hans", "zh-Hant", lines, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Result: %v", result)
}