//go:build libmpv

// Command audprobe headlessly checks what the bundled libmpv engine can do
// with a given stream, without opening a window (vo=null). It reports:
//
//   - whether a video plays (playback-time advancing),
//   - whether a separate audio-file is attached ("audio" device not "no"),
//   - whether a subtitle .vtt sub-adds (sub track index).
//
// Usage (build with -tags libmpv):
//
//	go build -tags libmpv -o dist/audprobe.exe ./audprobe
//	dist\audprobe.exe <videoURL> [audioURL] [subtitle.vtt]
//
// It is a diagnostic tool for the two tricky cases in this app: live streams
// (a separate second live source does not attach via audio-file) and subtitle
// sub-add timing.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ytgo/internal/mpv"
)

func main() {
	if len(os.Args) < 2 || len(os.Args) > 4 {
		fmt.Println("usage: audprobe <videoURL> [audioURL] [subtitle.vtt]")
		os.Exit(1)
	}
	v := os.Args[1]
	var a, sub string
	if len(os.Args) >= 3 {
		if strings.HasSuffix(strings.ToLower(os.Args[2]), ".vtt") {
			sub = os.Args[2] // 2nd arg is the subtitle (no separate audio)
		} else {
			a = os.Args[2]
			if len(os.Args) >= 4 {
				sub = os.Args[3]
			}
		}
	}

	m, err := mpv.Create()
	if err != nil {
		fmt.Println("create:", err)
		os.Exit(1)
	}
	_ = m.SetOptionString("vo", "null")
	_ = m.SetOptionString("ao", "wasapi")
	_ = m.SetOptionFlag("force-window", false)
	_ = m.SetOptionFlag("keep-open", false)
	logFile := filepath.Join(os.TempDir(), "audprobe.mpv.log")
	_ = m.SetOptionString("log-file", logFile)
	// audio-file is a per-file startup option: set it BEFORE Initialize().
	if a != "" {
		_ = m.SetOptionString("audio-file", a)
	}
	if err := m.Initialize(); err != nil {
		fmt.Println("init:", err)
		os.Exit(1)
	}
	_ = m.Command("set", "pause", "no")

	if err := m.Command("loadfile", v, "replace"); err != nil {
		fmt.Println("loadfile:", err)
	}

	time.Sleep(5 * time.Second)
	audio, _ := m.GetPropertyString("audio")
	pt1, _ := m.GetPropertyDouble("playback-time")
	time.Sleep(4 * time.Second)
	pt2, _ := m.GetPropertyDouble("playback-time")
	audio2, _ := m.GetPropertyString("audio")

	fmt.Printf("audio(@5s)=%q audio(@9s)=%q\n", audio, audio2)
	fmt.Printf("playback-time: %.3f -> %.3f (%s)\n", pt1, pt2, advancing(pt1, pt2))
	if audio2 != "" && audio2 != "no" {
		fmt.Println("=> internal audio-file (set pre-init): audio device ACTIVE (sound expected)")
	} else {
		fmt.Println("=> internal audio-file (set pre-init): NO audio device")
	}
	if sub != "" {
		if serr := m.Command("sub-add", sub, "select"); serr != nil {
			fmt.Printf("sub-add FAILED: %v\n", serr)
		} else {
			if idx, perr := m.GetPropertyInt("sub"); perr == nil {
				fmt.Printf("sub-add OK; current sub index=%d\n", idx)
			} else {
				fmt.Println("sub-add OK (sub index read failed)")
			}
		}
	}
	fmt.Printf("(mpv log: %s)\n", logFile)
	m.Destroy()
}

func advancing(a, b float64) string {
	if b > a {
		return "advancing"
	}
	return "STUCK"
}
