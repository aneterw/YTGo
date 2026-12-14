# YTGo

> A fast, lightweight native Windows YouTube client built with **Go** — embedded MPV player, dual-language subtitles, and AI video summaries you can read aloud. No Electron, no bloat.

> 以 **Go** 原生打造、輕量快速的 Windows YouTube 客戶端——內建 MPV 播放器、雙語字幕、可朗讀的 AI 影片總結。沒有 Electron、沒有 bloat。

[![Windows x64](https://img.shields.io/badge/Windows-10%20%2F%2011%20x64-blue)](https://github.com/aneterw/YTGo/releases)
[![Go](https://img.shields.io/badge/Built%20with-Go%20%2B%20WebView2-green)](https://go.dev)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow)](LICENSE)

---

**Language / 語言：** [English](#english) · [繁體中文](#繁體中文) · [简体中文](README.zh-CN.md)

> 本頁同時提供英文與繁體中文版本；點上方連結可直接跳轉。[A Chinese (Simplified) version is also available here.](README.zh-CN.md)

---

<a id="english"></a>

# English

## About

YTGo is a desktop YouTube client for Windows written entirely in Go. The UI is a WebView2 page (via the [mygo](https://github.com/egoist/mygo) framework) embedded in the executable, and the video engine is **MPV** — either the bundled `libmpv` or your own external MPV build. Everything else (search, subtitles, AI features, translation) runs natively in Go: no Electron runtime, no Node process, no JavaScript backend.

**Version 0.7.0** — [see the release](https://github.com/aneterw/YTGo/releases/tag/v0.7.0). [回到繁體中文](#繁體中文)

## Features

### Core
- **Search & channels** — full-text video search, channel pages with paged video lists, watch history (resume-friendly), keyword history, and session restore.
- **Three playback modes**
  - *Internal*: MPV embedded in the window via libmpv (the release build ships `libmpv-2.dll`).
  - *Native media*: the browser's own `<video>` engine in `/ui/native.html` — no MPV process at all. A same-origin `mygo://media/stream/` proxy feeds YouTube's DASH/HLS streams with Range support so segment fetches are not CORS-blocked. Subtitles are drawn by a custom letterbox-aware DOM overlay that shares the same font / size / color / position / background settings as MPV.
  - *External*: launch your own MPV/VLC-style player with custom arguments.
  - Quality/codec preference (AV1/AVC), hardware decoding (`d3d11va-copy`), GPU render backend, auto-play and volume — all in Settings.
- **Subscriptions** — a local subscription list (add/remove channels by URL or ID) plus an official-subscriptions view after OAuth sign-in.
- **Sign in** — OAuth (YouTube Data API, client id/secret) or a plain API key; cookie import for age-gated / region-locked content.
- **Publish-date sorting** — search results can be sorted by upload date, newest first.

### Subtitles & translation
- **Auto-captions (ASR)** plus any manually uploaded subtitle track, cached locally per video.
- **Dual subtitles**: original ASR track stacked with a translated second line. The translation engine is **written in Go** (no Python, no runtime service dependency):
  - unique lines are split and translated **in parallel** by Google Translate and Caiyun (彩雲), with Microsoft Translator / DeepL (BYOK) and Youdao as fallbacks;
  - Simplified Chinese results are converted to Traditional Chinese automatically via OpenCC when the target language is `zh-Hant`;
  - results are cached line-by-line, so a re-open is instant;
  - output: a `dual-*.vtt` file rendered by the player.
- Subtitle appearance (font / size / color / position / background) is configurable and shared between the MPV and native players.

### AI video summary
- Summarizes any video **from its subtitles** with an OpenAI-compatible LLM you configure once (base URL / API key / model, e.g. NVIDIA NIM, local llama.cpp, OpenAI).
- Structured 7-section output: content tree (ASCII) · one-line summary · main thesis · motivation · key points (6–12) · conclusion · takeaway — roughly 800–1500 characters, in your chosen language (zh-TW / zh-CN / en / ja).
- **Cached per video** (`summary.md` + meta): reopening is instant; "再次總結" forces regeneration; "清除" wipes the cache.
- **The last summary is auto-restored** on app start.
- Custom prompt override, thinking-level control (low/medium/high/auto), and elapsed-time display.
- **Read-aloud** with Microsoft Edge's free neural TTS (no API key):
  - narrator voice picker per language group (中文 / English / 日本語), male or female;
  - speed control (0.85x – 1.5x);
  - long text is chunked (≈1000 CJK chars) and MP3 streams merged;
  - falls back to the system Web-Speech voice if the TTS service is unreachable.

### UI / i18n
- Full Traditional Chinese (default), Simplified Chinese, and English localization; dark theme; responsive grid.

## Download

Official builds live in [GitHub Releases](https://github.com/aneterw/YTGo/releases). Current: **v0.7.0**.

| Package | Description |
|---|---|
| [`YTGo-Setup-0.7.0.exe`](https://github.com/aneterw/YTGo/releases/download/v0.7.0/YTGo-Setup-0.7.0.exe) | Inno Setup installer — asks you to read and agree to the [License & Disclaimer](installer/license.txt) before installing, then installs to *Program Files* with Start-Menu + optional desktop shortcut. |
| [`YTGo_0.7.0_portable.zip`](https://github.com/aneterw/YTGo/releases/download/v0.7.0/YTGo_0.7.0_portable.zip) | Portable folder (no install; run `ytgo.exe` directly). |

### Requirements
- Windows 10/11 (x64) with the **WebView2** runtime (preinstalled on Windows 11; on Windows 10 install the [Evergreen Bootstrapper](https://developer.microsoft.com/microsoft-edge/webview2/) if missing).
- [`yt-dlp`](https://github.com/yt-dlp/yt-dlp) on your `PATH` (used to download subtitle files; status shown in Settings).
- Optional: an external MPV executable for external player mode; an OpenAI-compatible LLM API key for AI summaries.
- Core features (search, playback) work out of the box with no install or keys.

## Quick start

1. **Install / unzip** and launch `ytgo.exe`.
2. (Optional) Sign in in Settings — OAuth or API key — to unlock channel metadata and official subscriptions.
3. Search for a video and play it. Pick quality/codec and hardware decoding in **Settings → 播放器**.
4. Enable **雙字幕 (dual subtitles)** and pick the target language in **Settings → 字幕** — ASR auto-captions get a translated second line automatically.
5. Fill in **Settings → AI 影片總結** (LLM URL / key / model / thinking level / summary language / custom prompt), then press the **AI 總結** badge on any video card. Press **朗讀** to hear it in a neural voice.

## Settings reference

| Section | Keys |
|---|---|
| 播放器 | internal vs external mode, player path + args, quality (≤1080), codec (av01/avc), hwdec, vo renderer, autoplay, volume |
| 登入 | OAuth client id / secret / redirect URI, API key, cookies import |
| AI 影片總結 | LLM base URL / key / model, thinking level, summary language, custom prompt, narrator voice, narration speed |
| 字幕 | dual subtitles on/off, translation target language, default subtitle language, font/size/color/position, cache status |

Config: `%APPDATA%\YTGo\ytgo_config.json`; subtitles & summaries: `%APPDATA%\YTGo\subtitles\<videoId>\`.

## Architecture

```
┌─────────────────────────────────────────────────────────┐
│  WebView2 UI (ui/*.html|js, embedded in the exe)        │
│    tabs: Search · History · Subscriptions · AI · Settings│
│    native.html: <video> + letterbox-aware subtitle overlay│
└───────────────▲────────────────────────────────────────┘
                │ mygo IPC (JSON, trusted bridge)
                │ mygo://media/stream/  (Range proxy, no CORS)
┌───────────────┴────────────────────────────────────────┐
│  Go services (internal/service): Search · History ·     │
│   Subscription · Settings · Summary · TTS · Player      │
├─────────────────────────────────────────────────────────┤
│  internal/yt       YouTube Data API + yt-dlp            │
│  internal/translate Go translator (Google∥Caiyun, MS/   │
│                   DeepL BYOK, Youdao fallback, OpenCC)  │
│  internal/llm      OpenAI-compatible client             │
│  internal/tts      Edge TTS v2 protocol client          │
│  internal/mpv      libmpv (cgo) or external mpv.exe     │
│  internal/storage  history / settings persistence       │
└─────────────────────────────────────────────────────────┘
```

## Development

```powershell
$env:PATH = "C:\mpv\bin;C:\mpv\lib;$env:PATH"
go test -count=1 ./...
go vet ./...
go build -tags libmpv -ldflags "-s -w" -o dist\ytgo.exe .
.\build.ps1 -Version 0.7.0
& "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe" installer\YTGo.iss
```

Layout: `ui/` (frontend), `internal/` (Go), `cmd/` (small CLIs), `installer/` (Inno script + license), `dist/` (build output, not committed).

## License & disclaimer

- **YTGo** is licensed under [MIT](LICENSE) — see the detailed [LICENSE.md](LICENSE.md).
- Bundled third-party components: **libmpv** (LGPL), **WebView2** (Microsoft), **OpenCC-go** (Apache-2.0).
- Not affiliated with or endorsed by Google/YouTube or Microsoft's Edge TTS. Full text: [installer/license.txt](installer/license.txt).
- AI features process your text with **your own** LLM key — you are responsible for that data and its cost.

YTGo is a personal project by [aneterw](https://github.com/aneterw). Feedback and feature requests: [GitHub Issues](https://github.com/aneterw/YTGo/issues). [回到繁體中文](#繁體中文)

---

<a id="繁體中文"></a>

# 繁體中文

## 關於

YTGo 是完全用 Go 撰寫的 Windows YouTube 桌面客戶端。介面是嵌入可執行檔的 WebView2 頁面（透過 [mygo](https://github.com/egoist/mygo) 框架）；影片引擎使用 **MPV**——可選內建 `libmpv` 或自帶外部 MPV。其他功能（搜尋、字幕、AI、轉譯）全部以原生 Go 實作：沒有 Electron、沒有 Node 後端、沒有 JavaScript 服務層。

**版本 0.7.0** — [到 Releases 下載](https://github.com/aneterw/YTGo/releases/tag/v0.7.0)。[回到 English](#english)

## 功能

### 核心
- **搜尋與頻道**——全文影片搜尋、頻道頁（分頁影片清單）、觀看歷史（可從進度繼續）、關鍵字歷史、會話還原。
- **三種播放模式**
  - *內建*：libmpv 直接嵌入視窗（正式安裝包附 `libmpv-2.dll`）。
  - *原生媒體*：直接用瀏覽器本身的 `<video>` 引擎播放（`/ui/native.html`），完全不啟動 MPV。同源的 `mygo://media/stream/` proxy 以支援 Range 的方式餵入 YouTube 的 DASH／HLS 串流，避免分段請求被 CORS 擋掉。字幕由自訂的 letterbox 感知 DOM 覆蓋層繪製，與 MPV 共用字型／大小／顏色／位置／背景設定。
  - *外部*：用你指定的 MPV／VLC 等播放器執行檔與參數啟動。
  - 畫質／編碼偏好（AV1/AVC）、硬體解碼（`d3d11va-copy`）、GPU 渲染後端、自動播放與音量，皆可在設定調整。
- **訂閱**——本機訂閱清單（以頻道 URL 或 ID 增減）與 OAuth 登入後的官方訂閱檢視。
- **登入**——OAuth（YouTube Data API，自訂 client id/secret）或直接填 API key；支援 cookie 匯入以處理 age-gate／地區限制內容。
- **發布日期排序**——搜尋結果可按上傳時間由新到舊排序。

### 字幕與轉譯
- **自動字幕（ASR）**與任何手動上傳的字幕軌，皆按影片快取在本機。
- **雙字幕**：原文 ASR 與轉譯第二行堆疊顯示。轉譯引擎**以 Go 原生實作**（不用 Python、執行期無外部服務相依）：
  - 不重複行並行送 Google 與彩雲（Caiyun），並有 Microsoft Translator／DeepL（自備金鑰）與有道備援；
  - 目標語言為 `zh-Hant` 時，簡體結果透過 OpenCC 自動轉為繁體；
  - 逐行快取，再開秒開；
  - 產出 `dual-*.vtt` 由播放器顯示。
- 字幕外觀（字型／大小／顏色／位置／背景）可調整，MPV 與原生播放器共用。

### AI 影片總結
- 以影片**字幕**為內容來源，呼叫你設定的一次性 OpenAI 相容 LLM（base URL／API key／model；可用 NVIDIA NIM、本機 llama.cpp、OpenAI 等）。
- 結構化七段輸出：內容結構圖・一句話總結・主要訴求・創作動機・重要內容（6–12 重點）・結論・對觀眾的啟示——約 800–1500 字，語言可選（繁中／簡中／英／日）。
- **每影片快取**（`summary.md`＋meta）：重開瞬間顯示；「再次總結」強制重產；「清除」刪除快取。
- **開 APP 自動恢復最後一份摘要**。
- 可自訂提示詞、思考深度（低／中／高／自動）、顯示生成耗時。
- **朗讀**使用 Microsoft Edge 免費神經語音（不需 API key）：
  - 依語言群組選擇聲線（中文／English／日本語，男聲女聲皆有）；
  - 速度 0.85x–1.5x；
  - 長文自動切段（每段約 1000 中文字）逐段合成再合併 MP3；
  - TTS 服務不通時 fallback 到系統 Web-Speech 語音。

### UI／國際化
- 繁體中文（預設）、簡體中文、英文完整本地化；深色主題；響應式格子。

## 下載

正式版本都在 [GitHub Releases](https://github.com/aneterw/YTGo/releases)。目前版本：**v0.7.0**。

| 檔案 | 說明 |
|---|---|
| [`YTGo-Setup-0.7.0.exe`](https://github.com/aneterw/YTGo/releases/download/v0.7.0/YTGo-Setup-0.7.0.exe) | Inno Setup 安裝包——安裝前會要求您閱讀並同意[授權與免責聲明](installer/license.txt)，同意後才繼續；安裝到 *Program Files*，附開始選單與選配桌面捷徑。 |
| [`YTGo_0.7.0_portable.zip`](https://github.com/aneterw/YTGo/releases/download/v0.7.0/YTGo_0.7.0_portable.zip) | 可攜版資料夾（免安裝，直接執行 `ytgo.exe`）。 |

### 系統需求
- Windows 10/11（x64）與 **WebView2** runtime（Win11 已內建；Win10 若缺請裝 [Evergreen Bootstrapper](https://developer.microsoft.com/microsoft-edge/webview2/)）。
- `PATH` 中要有 [`yt-dlp`](https://github.com/yt-dlp/yt-dlp)（用於下載字幕檔；設定頁有狀態顯示）。
- 選配：外部 MPV 執行檔（外部播放模式）；OpenAI 相容 LLM 的 API key（AI 總結）。
- 核心功能（搜尋／播放）不需任何安裝與金鑰即可使用。

## 快速上手

1. **安裝或解壓**後執行 `ytgo.exe`。
2. （選配）到「設定」登入——OAuth 或 API key——解鎖頻道資料與官方訂閱。
3. 搜尋影片並播放；在「設定 → 播放器」調整畫質／編碼／硬解。
4. 「設定 → 字幕」開啟**雙字幕**並選目標語言——ASR 自動字幕會自動多出一列轉譯。
5. 填好「設定 → AI 影片總結」（LLM 網址／金鑰／模型／思考深度／摘要語言／自訂提示詞），點影片卡片上的 **AI 總結** 徽章即可產生摘要；按 **朗讀** 就用神經語音聽摘要。

## 設定對照表

| 區塊 | 項目 |
|---|---|
| 播放器 | 內建／外部模式、播放器路徑與參數、畫質（≤1080）、編碼（av01/avc）、硬解、vo 後端、自動播放、音量 |
| 登入 | OAuth client id / secret / redirect URI、API key、cookies 匯入 |
| AI 影片總結 | LLM 網址／金鑰／模型、思考深度、摘要語言、自訂提示詞、朗讀聲線、朗讀速度 |
| 字幕 | 雙字幕開關、轉譯目標語言、預設字幕語言、字型／大小／顏色／位置、快取狀態 |

設定檔：`%APPDATA%\YTGo\ytgo_config.json`；字幕與摘要在 `%APPDATA%\YTGo\subtitles\<videoId>\`。

## 架構

```
┌─────────────────────────────────────────────────────────┐
│  WebView2 UI（ui/*.html|js，嵌入 exe）                   │
│    頁簽：搜尋・觀看歷史・訂閱・AI 總結・設定               │
│    native.html：<video>＋letterbox 感知字幕覆蓋層          │
└───────────────▲────────────────────────────────────────┘
                │ mygo IPC（JSON、可信橋接）
                │ mygo://media/stream/（Range proxy、無 CORS）
┌───────────────┴────────────────────────────────────────┐
│  Go services（internal/service）：搜尋・歷史・訂閱・      │
│   設定・AI 總結・TTS・播放器                             │
├─────────────────────────────────────────────────────────┤
│  internal/yt       YouTube Data API＋yt-dlp             │
│  internal/translate Go 轉譯器（Google∥彩雲並行、         │
│                   MS/DeepL 自備金鑰、有道備援、OpenCC）  │
│  internal/llm      OpenAI 相容 client                   │
│  internal/tts      Edge TTS v2 協定 client              │
│  internal/mpv      libmpv（cgo）或外部 mpv.exe          │
│  internal/storage  歷史／設定持久化                       │
└─────────────────────────────────────────────────────────┘
```

## 開發建置

```powershell
$env:PATH = "C:\mpv\bin;C:\mpv\lib;$env:PATH"
go test -count=1 ./...
go vet ./...
go build -tags libmpv -ldflags "-s -w" -o dist\ytgo.exe .
.\build.ps1 -Version 0.7.0
& "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe" installer\YTGo.iss
```

目錄結構：`ui/`（前端）、`internal/`（所有 Go）、`cmd/`（小工具 CLI）、`installer/`（Inno 腳本＋授權文字）、`dist/`（建置產物，不進 repo）。

## 授權與免責

- **YTGo** 採 [MIT](LICENSE) 授權——詳見 [LICENSE.md](LICENSE.md)。
- 隨附第三方元件：**libmpv**（LGPL）、**WebView2**（Microsoft）、**OpenCC-go**（Apache-2.0）。
- 本專案與 Google/YouTube 或 Microsoft Edge TTS **無**隸屬或背書關係。完整條文見 [installer/license.txt](installer/license.txt)。
- AI 功能是以**您自己的** LLM 金鑰處理您的文字——資料與費用皆由使用者自行負責。

YTGo 是 [aneterw](https://github.com/aneterw) 的個人專案。回饋與功能建議歡迎到 [GitHub Issues](https://github.com/aneterw/YTGo/issues)。[回到 English](#english)
