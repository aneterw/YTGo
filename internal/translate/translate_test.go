package translate

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestChunkLinesRespectsCharLimit(t *testing.T) {
	lines := []string{}
	for i := 0; i < 300; i++ {
		lines = append(lines, "012345678901234567890123456789") // 30 chars
	}
	chunks := chunkLines(lines)
	if len(chunks) < 4 {
		t.Fatalf("expected at least 4 chunks for 300x30 chars, got %d", len(chunks))
	}
	for _, c := range chunks {
		total := 0
		for _, l := range c.lines {
			total += len(l) + 1
		}
		if total > maxChunkChars+40 {
			t.Fatalf("chunk too large: %d chars", total)
		}
	}
}

func TestTranslateWithParallelSplitAndFallback(t *testing.T) {
	lines := []string{"a", "b", "c", "d"}

	// Google handles its half; "a" (its first line) fails.
	google := func(ctx context.Context, from, to string, in []string) (map[string]string, error) {
		out := map[string]string{}
		for _, l := range in {
			if l == "a" {
				continue
			}
			out[l] = "G:" + l
		}
		return out, nil
	}
	// Caiyun translates its half, but "d" (its line) fails.
	caiyun := func(ctx context.Context, from, to string, in []string) (map[string]string, error) {
		out := map[string]string{}
		for _, l := range in {
			if l == "d" {
				continue
			}
			out[l] = "C:" + l
		}
		return out, nil
	}
	// Youdao is the backup and fills whatever is missing.
	youdao := func(ctx context.Context, from, to string, in []string) (map[string]string, error) {
		out := map[string]string{}
		for _, l := range in {
			out[l] = "Y:" + l
		}
		return out, nil
	}
	// Microsoft Translator config (empty = disabled)
	msCfg := MicrosoftConfig{}
	// DeepL config (empty = disabled)
	dlCfg := DeepLConfig{}

	got, err := translateWith(context.Background(), "en", "zh-Hant", lines, google, caiyun, youdao, msCfg, dlCfg)
	if err != nil {
		t.Fatal(err)
	}
	// Weighted buckets (DeepL/Microsoft disabled): google owns bucket 0 only;
	// caiyun owns buckets 1-9. So a->google, b/c/d->caiyun.
	// Direct: a fails (google), b=C:b, c=C:c, d fails (caiyun).
	// Chain for [a,d]: caiyun fills a=C:a, d still fails; google fills d=G:d.
	want := map[string]string{
		"a": "C:a",
		"b": "C:b",
		"c": "C:c",
		"d": "G:d",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestTranslateWithAllServicesFail(t *testing.T) {
	fail := func(ctx context.Context, from, to string, in []string) (map[string]string, error) {
		return nil, errors.New("down")
	}
	_, err := translateWith(context.Background(), "en", "zh-Hant", []string{"x"}, fail, fail, fail, MicrosoftConfig{}, DeepLConfig{})
	if err == nil {
		t.Fatal("expected error when all services fail")
	}
}

func TestDedupesEmptyAndDuplicateLines(t *testing.T) {
	calls := 0
	svc := func(ctx context.Context, from, to string, in []string) (map[string]string, error) {
		calls += len(in)
		out := map[string]string{}
		for _, l := range in {
			out[l] = "T:" + l
		}
		return out, nil
	}
	got, err := translateWith(context.Background(), "en", "zh-Hant",
		[]string{"dup", "", "dup", "dup"}, svc, svc, svc, MicrosoftConfig{}, DeepLConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 unique translation, got %d", len(got))
	}
	if calls != 1 { // single unique line -> google's half only
		t.Fatalf("expected 1 line sent across services, got %d", calls)
	}
}
