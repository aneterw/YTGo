# YTGo

**English** | [繁體中文](README.zh-TW.md)

> A native Windows YouTube client built with **Go** — fast, small, and AI-powered. No Electron, no webview bloat: a single ~15 MB executable with an embedded MPV player, dual-language subtitles, and LLM video summaries you can read aloud.

[![Windows x64](https://img.shields.io/badge/Windows-10%20%2F%2011%20x64-blue)](https://github.com/aneterw/YTGo/releases)
[![Go](https://img.shields.io/badge/Built%20with-Go%20%2B%20WebView2-green)](https://go.dev)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow)](LICENSE)

---

## About

YTGo is a desktop YouTube client for Windows written entirely in Go. The UI is a WebView2 page (via the [mygo](https://github.com/egoist/mygo) framework) that is embedded inside the executable, and the video engine is **MPV** — either the bundled `libmpv` or your own external MPV build. Everything else (search, subtitles, AI features, translation) runs natively in Go with no Electron runtime, no Node process, and no JavaScript backend.

**Version 0.7.0** — [see the release](https://github.com/aneterw/YTGo/releases/tag/v0.7.0).

## Features

### Core
- **Search & channels** — full-text video search, channel pages with paged video lists, watch history (resume-friendly), keyword history, and session restore (the app reopens where you left it).
- **Two playback modes**
  - *Internal*: MPV embedded in the window via libmpv (the release build ships `libmpv-2.dll`).
  - *External*: launch your own MPV/VLC-style player with custom arguments.
  - Quality/codec preference (AV1/AVC), hardware decoding (`d3d11va-copy`), GPU render backend, auto-play and volume — all in Settings.
- **Subscriptions** — manage a local subscription list (add/remove channels by URL or ID) and an official-subscriptions view when logged in via OAuth.
- **Sign in** — OAuth (YouTube Data API) with client-id/secret configuration, or a plain API key; cookie import for age-gated / region-locked content.

### Subtitles & translation
- **Auto-captions (ASR)** plus any manually uploaded subtitle track, cached locally per video.
- **Dual subtitles**: original ASR track side-by-side with a translated track. The translation engine is **written in Go** (no Python, no external service dependency at runtime):
  - unique lines are split evenly and translated **in parallel** by Google Translate and Caiyun (彩雲), with Youdao as a last-resort fallback;
  - results are cached line-by-line, so a re-read or re-open is instant;
  - output: a `dual-*.vtt` file rendered by the player.
- **Read-aloud** of the summary (below) uses the same "original + translated" text.

### AI 影片總結 (AI Video Summary)
- Summarizes any video **from its subtitles** with an OpenAI-compatible LLM you configure once (base URL / API key / model, e.g. NVIDIA NIM, local llama.cpp, OpenAI, …).
- Structured 7-section output: 內容結構圖 (ASCII tree) · 一句話總結 · 主要訴求 · 創作動機 · 重要內容 (6–12 key points) · 結論 · 對觀眾的啟示 — roughly 800–1500 characters, in your chosen language (zh-TW / zh-CN / en / ja).
- **Cached per video** (`summary.md` + meta): reopening is instant; "再次總結" forces regeneration; "清除" wipes the cache.
- The **last summary is auto-restored** on app start, so the 總結 tab is never a blank slate.
- Custom prompt override, thinking-level control (低/中/高/auto), and elapsed-time display.
- **Read-aloud (朗讀)** with Microsoft Edge's free neural TTS (no API key):
  - narrator voice picker per language group (中文 / English / 日本語), male or female;
  - speed control (0.85x – 1.5x);
  - long text is chunked (≈1000 CJK chars per request) and the MP3 streams are merged;
  - falls back to the system Web-Speech voice if the TTS service is unreachable.

### UI / i18n
- Full Traditional Chinese (default), Simplified Chinese, and English localization; dark theme; responsive grid.

## Download

Official builds live in [GitHub Releases](https://github.com/aneterw/YTGo/releases). Current: **v0.7.0**.

| Package | Description |
|---|---|
| `YTGo-Setup-0.7.0.exe` | Inno Setup installer — **asks you to read and agree to the [License & Disclaimer](installer/license.txt) before installing**, then installs to *Program Files* with Start-Menu + optional desktop shortcut. |
| `YTGo_0.7.0_portable.zip` | Portable folder (no install; run `ytgo.exe` directly). |

### Requirements
- Windows 10/11 (x64) with the **WebView2** runtime (preinstalled on Windows 11; on Windows 10 install the [Evergreen Bootstrapper](https://developer.microsoft.com/microsoft-edge/webview2/) if missing).
- [`yt-dlp`](https://github.com/yt-dlp/yt-dlp) on your `PATH` (used to download subtitle files; the app shows a status in Settings).
- Optional: an external MPV executable if you prefer the external player mode.
- Optional: an OpenAI-compatible LLM API key to enable AI summaries.
- No installation needed for the core app: search, playback, and (with yt-dlp) subtitles work out of the box.

## Quick start

1. **Install / unzip** and launch `ytgo.exe`.
2. (Optional) Sign in in Settings — OAuth or API key — to unlock channel metadata and official subscriptions.
3. Search for a video and play it. Pick quality/codec and hardware decoding to taste in **Settings → 播放器**.
4. Enable **雙字幕 (dual subtitles)** and pick the target language in **Settings → 字幕** — ASR auto-captions get a translated second line automatically.
5. Fill in **Settings → AI 影片總結** (LLM base URL / key / model / thinking level / summary language / custom prompt), then press the **AI 總結** badge on any video card. Watch the summary, or press **朗讀** to hear it in a neural voice (pick the narrator voice + speed in Settings).

## Settings reference

| Section | Keys |
|---|---|
| 播放器 | internal vs external mode, external player path + args, quality (≤1080), codec (av01/avc), hwdec, vo renderer, autoplay, volume |
| 登入 | OAuth client id / secret / redirect URI, cookies import |
| AI 影片總結 | LLM base URL / key / model, thinking level, summary language, custom prompt, **narrator voice**, **narration speed** |
| 字幕 | dual subtitles on/off, translation target language, default subtitle language, subtitle cache status |

Config is stored at `%APPDATA%\YTGo\ytgo_config.json`; subtitles and summaries under `%APPDATA%\YTGo\subtitles\<videoId>\`.

## Architecture

```
┌─────────────────────────────────────────────────────────┐
│  WebView2 UI (ui/*.html|js, embedded in the exe)        │
│    tabs: 搜尋 · 觀看歷史 · 訂閱 · AI 總結 · 設定          │
└───────────────▲────────────────────────────────────────┘
                │ mygo IPC (JSON, trusted bridge)
┌───────────────┴────────────────────────────────────────┐
│  Go services (internal/service)                         │
│   SearchService · HistoryService · SubscriptionService   │
│   SettingsService · SummaryService · TTSService · …     │
├─────────────────────────────────────────────────────────┤
│  internal/yt      YouTube Data API + yt-dlp (streams,   │
│                   subtitles, OAuth, cookies)            │
│  internal/translate  Go translator (Google∥Caiyun,     │
│                   Youdao fallback, line cache)          │
│  internal/llm     OpenAI-compatible client (thinking,   │
│                   429/5xx retry, reasoning fallback)    │
│  internal/tts     Edge TTS v2 protocol client           │
│                   (CS64 + modified SHA-256 token,       │
│                   chunked SSML, CBR merge)             │
│  internal/mpv     libmpv (cgo) or external mpv.exe      │
│  internal/storage history / settings persistence        │
└─────────────────────────────────────────────────────────┘
```

- Frontend is plain HTML/JS with zero framework; all heavy lifting is in Go.
- `internal/tts` implements Microsoft's **v2 Sec-MS-GEC token** (a CS64 checksum plus a modified SHA-256 digest, ported from the Python `edge_tts` reference) so neural voices work without any third-party TTS service.
- The translator deliberately avoids Python: two engines run in parallel goroutines and the Youdao backup only fires when both fail, keeping total latency to a few seconds for a 300-line subtitle.

## Development

```powershell
# Requirements: Go 1.22+, a C toolchain (for the libmpv build),
# and the MPV C SDK at C:\mpv (include/, lib/, bin/).
$env:PATH = "C:\mpv\bin;C:\mpv\lib;$env:PATH"

go test -count=1 ./...        # unit tests
go vet ./...

# Debug build (console visible for logs)
go build -tags libmpv -ldflags "-s -w" -o dist\ytgo.exe .

# Official build (no console window) + assets + portable zip
.\build.ps1 -Version 0.7.0

# Installer (requires Inno Setup 6: winget install -e --id JRSoftware.InnoSetup)
& "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe" installer\YTGo.iss
```

Key layout: `ui/` (frontend), `internal/` (all Go), `cmd/` (small CLIs such as `ttstest`), `installer/` (Inno script + license text), `dist/` (build output, not committed).

## License & disclaimer

- **YTGo** is licensed under [MIT](LICENSE).
- Bundled third-party components: **libmpv** (LGPL), **WebView2** (Microsoft).
- This project is **not** affiliated with or endorsed by Google/YouTube; it is **not** affiliated with Microsoft's Edge TTS service. See the full [License & Disclaimer](installer/license.txt) (the installer requires you to agree to it).
- AI features process your text with **your own** LLM key — you are responsible for that data and its cost.

## About

YTGo is a personal project by [aneterw](https://github.com/aneterw): a fast, offline-first, AI-augmented way to watch and *read* YouTube. The goal is to stay small (one Go binary + WebView2) while covering the daily 90%: search, play, subtitles in two languages, and a structured, speakable summary of every video.

Feedback, issues, and feature requests are welcome on [GitHub Issues](https://github.com/aneterw/YTGo/issues).
