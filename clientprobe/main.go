// Command clientprobe compares what YouTube returns for a video across
// different yt-dlp player clients, to see how the client hint affects the
// number / kinds of formats (video vs audio) available.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

type rawFmt struct {
	FormatID string `json:"format_id"`
	Note     string `json:"format_note"`
	VCodec   string `json:"vcodec"`
	ACodec   string `json:"acodec"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Protocol string `json:"protocol"`
	Ext      string `json:"ext"`
}

type rawInfo struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	IsLive  bool     `json:"is_live"`
	Formats []rawFmt `json:"formats"`
}

const cookies = `C:\Users\Aneter-MiniPC\YTcookies.txt`

// Order matters: default first (what the app uses today), then the richer
// mobile/TV clients known to unlock more formats + separate audio.
var clients = []string{"default", "web", "mweb", "android", "ios", "tv", "android_vr"}

func probe(client, videoID string) (*rawInfo, string, error) {
	args := []string{
		"--dump-json", "--no-download", "--no-warnings", "--skip-download", "--no-check-formats",
		"--extractor-arg", "youtube:player_client=" + client,
	}
	if _, err := os.Stat(cookies); err == nil {
		args = append(args, "--cookies", cookies)
	}
	args = append(args, videoID)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "yt-dlp", args...).Output()
	if err != nil {
		msg := ""
		if ee, ok := err.(*exec.ExitError); ok {
			msg = string(ee.Stderr)
		}
		return nil, strings.TrimSpace(msg), err
	}
	var inf rawInfo
	if err := json.Unmarshal(out, &inf); err != nil {
		return nil, "", err
	}
	return &inf, "", nil
}

func summarize(inf *rawInfo) string {
	muxed, vidOnly, audOnly := 0, 0, 0
	audioSet := map[string]int{}
	maxH := 0
	for _, f := range inf.Formats {
		hasV := f.VCodec != "none" && f.VCodec != ""
		hasA := f.ACodec != "none" && f.ACodec != ""
		switch {
		case hasV && hasA:
			muxed++
		case hasV:
			vidOnly++
		case hasA:
			audOnly++
		}
		if hasA {
			audioSet[f.ACodec]++
		}
		if f.Height > maxH {
			maxH = f.Height
		}
	}
	acs := make([]string, 0, len(audioSet))
	for c, n := range audioSet {
		acs = append(acs, fmt.Sprintf("%s×%d", c, n))
	}
	return fmt.Sprintf("total=%-3d muxed=%-2d vidOnly=%-3d audOnly=%-3d maxH=%-5d audio=[%s]",
		len(inf.Formats), muxed, vidOnly, audOnly, maxH, strings.Join(acs, " "))
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: go run ./clientprobe <videoID> [videoID2 ...]")
		os.Exit(1)
	}
	for _, vid := range os.Args[1:] {
		fmt.Printf("=== %s ===\n", vid)
		var first *rawInfo
		for _, c := range clients {
			inf, stderr, err := probe(c, vid)
			if err != nil {
				msg := stderr
				if len(msg) > 160 {
					msg = msg[:160]
				}
				fmt.Printf("  %-12s ERR: %v", c, err)
				if msg != "" {
					fmt.Printf("  | %s", strings.SplitN(msg, "\n", 2)[0])
				}
				fmt.Println()
				continue
			}
			if first == nil {
				first = inf
			}
			fmt.Printf("  %-12s %s\n", c, summarize(inf))
		}
		if first != nil {
			fmt.Printf("  is_live=%v  title=%q\n", first.IsLive, truncate(first.Title, 50))
		}
		fmt.Println()
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
