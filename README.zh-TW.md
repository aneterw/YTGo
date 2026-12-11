# YTGo

[**繁體中文**](README.zh-TW.md) | **[English](README.md)**

> 以 **Go** 原生打造、輕量快速的 Windows YouTube 客戶端，內建 MPV 播放器與 AI 能力。沒有 Electron、沒有 bloat：單一約 15 MB 的可執行檔，內含雙語字幕與可朗讀的 LLM 影片總結。

[![Windows x64](https://img.shields.io/badge/Windows-10%20%2F%2011%20x64-blue)](https://github.com/aneterw/YTGo/releases)
[![Go](https://img.shields.io/badge/Built%20with-Go%20%2B%20WebView2-green)](https://go.dev)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow)](LICENSE)

---

## About（關於）

YTGo 是完全用 Go 撰寫的 Windows YouTube 桌面客戶端。介面是用 [mygo](https://github.com/egoist/mygo) 框架的 WebView2 頁面，**整個 UI 直接嵌入可執行檔**；影片引擎使用 **MPV**——可選擇內建 `libmpv` 或自帶的外部 MPV。其他功能（搜尋、字幕、AI、轉譯）全部以原生 Go 實作：沒有 Electron、沒有 Node 後端、沒有 JavaScript 服務層。

**版本 0.7.0** —— [到 Releases 下載](https://github.com/aneterw/YTGo/releases/tag/v0.7.0)。

## 功能

### 核心
- **搜尋與頻道**——全文影片搜尋、頻道頁（分頁影片清單）、觀看歷史（可從進度繼續）、關鍵字歷史、會話還原（重開 APP 回到上次位置）。
- **兩種播放模式**
  - *內建*：libmpv 直接嵌入視窗（正式安装包附 `libmpv-2.dll`）。
  - *外部*：用你指定的 MPV／ VLC 等播放器執行檔與參數啟動。
  - 畫質／編碼偏好（AV1/AVC）、硬體解碼（`d3d11va-copy`）、GPU 渲染後端、自動播放與音量，全部可在設定調整。
- **訂閱**——本機訂閱清單（以頻道 URL 或 ID 增減）與登入後的官方訂閱檢視。
- **登入**——OAuth（YouTube Data API，自訂 client id/secret）或直接填 API key；並支援 cookie 匯入以處理 age-gate / 地區限制內容。

### 字幕與轉譯
- **自動字幕（ASR）**與任何手動上傳的字幕軌，皆按影片快取在本機。
- **雙字幕**：原文 ASR 與轉譯版並排顯示。轉譯引擎**以 Go 原生實作**（不用 Python、執行期無外部服務相依）：
  - 不重複行拆半，**並行**送 Google 與彩雲（Caiyun）兩引擎，有道為最後備援；
  - 逐行快取，重看或再開一次都是秒開；
  - 產出 `dual-*.vtt` 由播放器顯示。
- 摘要「朗讀」也使用相同的「原文＋轉譯」文字流。

### AI 影片總結
- 以影片**字幕**為內容來源，呼叫你設定的一次性 OpenAI 相容 LLM（base URL / API key / model；可用 NVIDIA NIM、本機 llama.cpp、OpenAI 等）產生摘要。
- 結構化七段輸出：內容結構圖（ASCII 樹）・一句話總結・主要訴求・創作動機・重要內容（6–12 重點）・結論・對觀眾的啟示——約 800–1500 字，語言可依設定（繁中／簡中／英／日）。
- **每影片快取**（`summary.md`＋meta）：重開瞬間顯示；「再次總結」強制重產；「清除」刪除快取。
- **開 APP 自動恢復最後一份摘要**，總結頁簽永遠不會全空白。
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
| `YTGo-Setup-0.7.0.exe` | Inno Setup 安裝包——**安裝前會要求您閱讀並同意［授權與免責聲明］**，同意後才繼續；安裝到 *Program Files*，附開始選單與選配桌面捷徑。 |
| `YTGo_0.7.0_portable.zip` | 可攜版資料夾（免安裝，直接執行 `ytgo.exe`）。 |

### 系統需求
- Windows 10/11（x64）與 **WebView2** runtime（Win11 已內建；Win10 若缺請裝 [Evergreen Bootstrapper](https://developer.microsoft.com/microsoft-edge/webview2/)）。
- `PATH` 中要有 [`yt-dlp`](https://github.com/yt-dlp/yt-dlp)（用於下載字幕檔；設定頁有狀態顯示）。
- 選配：外部 MPV 執行檔（若想用外部播放模式）。
- 選配：OpenAI 相容 LLM 的 API key（要啟用 AI 總結）。
- 核心功能（搜尋／播放）不需任何安裝與金鑰即可使用。

## 快速上手

1. **安裝或解壓**後執行 `ytgo.exe`。
2. （選配）到「設定」登入——OAuth 或 API key——解鎖頻道資料與官方訂閱。
3. 搜尋影片並播放；在「設定 → 播放器」調整畫質／編碼／硬解。
4. 「設定 → 字幕」開啟**雙字幕**並選目標語言——ASR 自動字幕會自動多出一列轉譯。
5. 填好「設定 → AI 影片總結」（LLM 網址／金鑰／模型／思考深度／摘要語言／自訂提示詞），點影片卡片上的 **AI 總結** 徽章即可產生摘要；按 **朗讀** 就用神經語音聽摘要（聲線與速度也在設定裡選）。

## 設定對照表

| 區塊 | 項目 |
|---|---|
| 播放器 | 內建／外部模式、外部播放器路徑與參數、畫質（≤1080）、編碼（av01/avc）、硬解、vo 後端、自動播放、音量 |
| 登入 | OAuth client id / secret / redirect URI、cookies 匯入 |
| AI 影片總結 | LLM 網址／金鑰／模型、思考深度、摘要語言、自訂提示詞、**朗讀聲線**、**朗讀速度** |
| 字幕 | 雙字幕開關、轉譯目標語言、預設字幕語言、字幕快取狀態 |

設定檔：`%APPDATA%\YTGo\ytgo_config.json`；字幕與摘要在 `%APPDATA%\YTGo\subtitles\<videoId>\`。

## 架構

```
┌─────────────────────────────────────────────────────────┐
│  WebView2 UI（ui/*.html|js，嵌入 exe）                   │
│    頁簽：搜尋・觀看歷史・訂閱・AI 總結・設定                 │
└───────────────▲────────────────────────────────────────┘
                │ mygo IPC（JSON、可信橋接）
┌───────────────┴────────────────────────────────────────┐
│  Go services（internal/service）                        │
│   SearchService・HistoryService・SubscriptionService      │
│   SettingsService・SummaryService・TTSService・…         │
├─────────────────────────────────────────────────────────┤
│  internal/yt      YouTube Data API＋yt-dlp（串流、字幕、  │
│                   OAuth、cookies）                      │
│  internal/translate  Go 轉譯器（Google∥彩雲並行、        │
│                   有備援、逐行快取）                     │
│  internal/llm     OpenAI 相容 client（thinking、          │
│                   429/5xx 重試、reasoning fallback）      │
│  internal/tts     Edge TTS v2 協定 client                │
│                   （CS64＋改良 SHA-256 token、           │
│                   SSML 切段、CBR 合併）                  │
│  internal/mpv     libmpv（cgo）或外部 mpv.exe            │
│  internal/storage 歷史／設定持久化                        │
└─────────────────────────────────────────────────────────┘
```

- 前端是純 HTML/JS、零 framework；所有重活都在 Go 端。
- `internal/tts` 實作 Microsoft 的 **v2 Sec-MS-GEC token**（CS64 檢查值＋改良 SHA-256 摘要，由 Python `edge_tts` 參考實作移植），讓神經語音不須任何第三方 TTS 服務即可使用。
- 轉譯器刻意避開 Python：兩引擎以並行 goroutine 執行、僅兩者都失敗才走有道備援，300 行字幕的總延遲只要幾秒。

## 開發建置

```powershell
# 需求：Go 1.22+、C 工具鏈（libmpv 建置用）、MPV C SDK 放 C:\mpv（include/、lib/、bin/）
$env:PATH = "C:\mpv\bin;C:\mpv\lib;$env:PATH"

go test -count=1 ./...        # 單元測試
go vet ./...

# 除錯版（保留控制台看 log）
go build -tags libmpv -ldflags "-s -w" -o dist\ytgo.exe .

# 正式版（無控制台視窗）＋assets＋portable zip
.\build.ps1 -Version 0.7.0

# 安裝包（需 Inno Setup 6：winget install -e --id JRSoftware.InnoSetup）
& "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe" installer\YTGo.iss
```

目錄結構：`ui/`（前端）、`internal/`（所有 Go）、`cmd/`（小工具 CLI，如 `ttstest`）、`installer/`（Inno 腳本＋授權文字）、`dist/`（建置產物，不進 repo）。

## 授權與免責

- **YTGo** 採 [MIT](LICENSE) 授權。
- 隨附第三方元件：**libmpv**（LGPL）、**WebView2**（Microsoft）。
- 本專案與 Google/YouTube **無**隸屬或背書關係；亦**非** Microsoft Edge TTS 之官方整合。完整條文見 [授權與免責聲明](installer/license.txt)（安裝包會要求您同意）。
- AI 功能是以**您自己的** LLM 金鑰處理您的文字——資料與費用皆由使用者自行負責。

## About（關於）

YTGo 是 [aneterw](https://github.com/aneterw) 的個人專案：一個快速、離線優先、AI 增強的 YouTube 收看與「閱讀」方式。目標是保持極小（單一 Go 可執行檔＋WebView2），同時覆蓋日常 90% 需求：搜尋、播放、雙語字幕、以及每支影片一份結構化、可朗讀的摘要。

回饋、issue 與功能建議歡迎到 [GitHub Issues](https://github.com/aneterw/YTGo/issues)。
