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
	var a string
	var subs []string
	for i := 2; i < len(os.Args); i++ {
		if strings.HasSuffix(strings.ToLower(os.Args[i]), ".vtt") {
			subs = append(subs, os.Args[i])
		} else {
			a = os.Args[i]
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
	// Subtitle switching test: add each .vtt in order, printing which track
	// is "current" after each (mpv shows only the current sub track).
	for i, s := range subs {
		if serr := m.Command("sub-add", s, "select"); serr != nil {
			fmt.Printf("sub[%d] add %s FAILED: %v\n", i, filepath.Base(s), serr)
			continue
		}
		idx, _ := m.GetPropertyInt("sub")
		fmt.Printf("sub[%d] add %s OK -> sub index=%d\n", i, filepath.Base(s), idx)
	}
	if len(subs) > 1 {
		for _, cmd := range [][]string{{"sub-select", "no"}, {"set", "sub", "no"}} {
			if err := m.Command(cmd...); err != nil {
				fmt.Printf("%s ERR: %v\n", strings.Join(cmd, " "), err)
			} else {
				idx, _ := m.GetPropertyInt("sub")
				fmt.Printf("%s OK -> sub index=%d\n", strings.Join(cmd, " "), idx)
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
