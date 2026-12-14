# License & Disclaimer / 授權與免責聲明

**Version / 版本：0.7.0 — 2026-12-14**

> By installing or using YTGo, you agree to the terms below.
> 透過安裝或使用 YTGo，即表示您同意以下條款。

**Language / 語言：** [English](#english) · [繁體中文](#繁體中文)

---

<a id="english"></a>

# English

## 1. Software License

YTGo is licensed under the **MIT License**:

```
MIT License

Copyright (c) 2026 Aneter (aneterw)

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## 2. Third-Party Components

The distribution includes third-party components under their own licenses:

| Component | License | Notes |
|---|---|---|
| **libmpv / mpv** | LGPL | Bundled as `libmpv-2.dll` for embedded playback |
| **Microsoft WebView2** | Microsoft license | Uses the runtime installed on your system |
| **OpenCC-go** | Apache-2.0 | Simplified → Traditional Chinese conversion (`github.com/ApesPlan/OpenCC-go`) |
| **mygo** | MIT | WebView2 Go framework (`github.com/egoist/mygo`) |

## 3. Disclaimer of Warranty

THIS SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.

## 4. Third-Party Services

- **YouTube** — YTGo is not affiliated with, endorsed by, or sponsored by Google/YouTube. YouTube and the YouTube logo are trademarks of Google LLC. Use in accordance with YouTube's Terms of Service.
- **AI video summary** — uses your own OpenAI-compatible LLM API key. All API costs, data processing, and prompt content are your responsibility.
- **Read-aloud (Edge TTS)** — uses Microsoft's free online Edge TTS endpoint via a reverse-engineered protocol, an unofficial integration whose availability and terms are outside the author's control.
- **Dual subtitles** — calls public translation services (Google Translate, Caiyun, Youdao, optional Microsoft Translator / DeepL with your own key), subject to each service's terms.

## 5. Limitation of Responsibility

The author is not responsible for:
- data loss, account restrictions, or content violations arising from how you use this tool;
- network, API, or service outages of any third-party service;
- misuse of AI-generated summaries (verify important information against the original video).

[回到繁體中文](#繁體中文)

---

<a id="繁體中文"></a>

# 繁體中文

## 1. 軟體授權

YTGo 採用 **MIT 授權條款**：

```
MIT License

Copyright (c) 2026 Aneter (aneterw)

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## 2. 第三方元件

本發行版包含以下第三方元件，各自採用其授權：

| 元件 | 授權 | 說明 |
|---|---|---|
| **libmpv / mpv** | LGPL | 以 `libmpv-2.dll` 隨附，用於內建播放 |
| **Microsoft WebView2** | Microsoft 授權 | 使用您系統上安裝的執行環境 |
| **OpenCC-go** | Apache-2.0 | 簡體轉繁體（`github.com/ApesPlan/OpenCC-go`） |
| **mygo** | MIT | WebView2 Go 框架（`github.com/egoist/mygo`） |

## 3. 免責聲明

本軟體「依原樣」提供，不提供任何明示或暗示之保證，包括但不限於適售性、特定用途適宜性與不侵權之保證。在任何情況下，作者或版權持有人概不負責因使用本軟體所生之任何直接或間接損失。

## 4. 第三方服務

- **YouTube** — YTGo 與 Google/YouTube 無任何隸屬、背書或贊助關係；YouTube 為 Google LLC 商標，請依 YouTube 服務條款使用。
- **AI 影片總結** — 使用您自備的 OpenAI 相容 LLM API 金鑰，相關費用、資料處理與提示詞內容皆由使用者自行負責。
- **影片朗讀（Edge TTS）** — 使用非官方協定連接 Microsoft 免費線上語音服務，其可用性與條款不受作者控制。
- **雙字幕轉譯** — 呼叫公開轉譯服務（Google、彩雲、有道，以及選配的自備金鑰 Microsoft Translator／DeepL），受各家服務條款限制。

## 5. 責任限制

作者不對以下事項負責：
- 因使用本工具所導致之資料遺失、帳號限制或內容違規；
- 任何第三方服務之網路、API 或服務中斷；
- AI 產生內容之誤用（重要訊息請自行對照原始影片）。

[回到 English](#english)
