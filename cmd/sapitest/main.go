// Command sapitest feeds N characters of test text through the SAPI 5
// engine and reports what happens. Usage:
//
//	sapitest <chars> [voice]
//
// Example:
//	sapitest 500 Yunyang
//	sapitest 3000 HsiaoYu
//
// Increase <chars> until the audio stops or skips to find the Online
// engine's text-acceptance limit. The tool waits the estimated speaking
// time, then stops the engine and prints whether all pieces were
// queued. Listen carefully to confirm the audio played in full.
package main

import (
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"ytgo/internal/tts"
)

// sampleText returns n characters of numbered, distinct Chinese sentences
// (each ends with 。) so that, when SapiSpeak splits the text into
// ~300-char pieces, each piece carries a different range of sentence
// numbers. Each sentence is ~40 chars, so a 300-char piece holds about 7
// sentences. If the Online proxy advances through pieces you will hear
// the numbers climb well past the first piece's range; if it gets stuck
// you will hear only the first piece's numbers.
func sampleText(n int) string {
	var b strings.Builder
	i := 1
	for b.Len() < n {
		b.WriteString(fmt.Sprintf("這是第 %d 句測試內容。請特別留意，這一句的編號是 %d，跟上一句不同，數字應該持續增大而不是原地重複。", i, i))
		i++
	}
	s := b.String()
	if len(s) > n {
		s = s[:n]
	}
	return s
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "usage: sapitest <chars> [voice]\n")
		os.Exit(1)
	}
	n, err := parseN(os.Args[1])
	if err != nil {
		log.Fatalf("invalid char count %q: %v", os.Args[1], err)
	}
	voice := "Yunyang"
	if len(os.Args) >= 3 {
		voice = os.Args[2]
	}

	text := sampleText(n)
	fmt.Printf("testing SAPI with %d chars, voice=%s\n", len(text), voice)

	start := time.Now()
	if err := tts.SapiSpeak(text, voice, "1.0"); err != nil {
		log.Fatalf("SapiSpeak failed: %v", err)
	}
	elapsed := time.Since(start).Round(time.Millisecond)
	fmt.Printf("SapiSpeak returned after %s (non-blocking, audio queued)\n", elapsed)

	// Estimated speaking time: Chinese at 1.0× is roughly 4 chars/sec.
	// Wait the estimate plus a 10 s margin, then stop.
	estSec := len(text) / 4
	wait := time.Duration(estSec)*time.Second + 10*time.Second
	fmt.Printf("listening for %s (expected ~%d s of speech at 1.0×)…\n", wait.Round(time.Second), estSec)
	time.Sleep(wait)

	if err := tts.SapiStop(); err != nil {
		fmt.Printf("SapiStop: %v\n", err)
	}
	// Each test sentence is ~51 chars (including the number). Report the
	// expected sentence count so the user knows what to listen for.
	sentCount := len(text) / 51
	fmt.Printf("stopped. Total elapsed: %s. Expected ~%d sentences (each ~51 chars). Tell me the highest number heard.\n",
		time.Since(start).Round(time.Second), sentCount)
}

func parseN(s string) (int, error) {
	var n int
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("not a number")
		}
		n = n*10 + int(c-'0')
	}
	if n <= 0 {
		return 0, fmt.Errorf("must be > 0")
	}
	return n, nil
}
