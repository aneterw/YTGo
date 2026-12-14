# YTGo

> 以 **Go** 原生打造、轻量快速的 Windows YouTube 客户端——内建 MPV 播放器、双语字幕、可朗读的 AI 影片总结。没有 Electron、没有 bloat。

[![Windows x64](https://img.shields.io/badge/Windows-10%20%2F%2011%20x64-blue)](https://github.com/aneterw/YTGo/releases)
[![Go](https://img.shields.io/badge/Built%20with-Go%20%2B%20WebView2-green)](https://go.dev)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow)](LICENSE)

**语言：** [English](README.md) · [繁體中文](README.md#繁體中文) · **简体中文**

> 单页双语（英文＋繁中）版本见 [README.md](README.md)。

## 关于

YTGo 是完全用 Go 编写的 Windows YouTube 桌面客户端。界面是嵌入可执行文件的 WebView2 页面（通过 [mygo](https://github.com/egoist/mygo) 框架）；影片引擎使用 **MPV**——可选内建 `libmpv` 或自带外部 MPV。其他功能（搜索、字幕、AI、翻译）全部以原生 Go 实现：没有 Electron、没有 Node 后端、没有 JavaScript 服务层。

**版本 0.7.0** — [到 Releases 下载](https://github.com/aneterw/YTGo/releases/tag/v0.7.0)。

## 功能

### 核心
- **搜索与频道**——全文影片搜索、频道页（分页影片列表）、观看历史（可从进度继续）、关键字历史、会话还原。
- **三种播放模式**
  - *内建*：libmpv 直接嵌入窗口（正式安装包附 `libmpv-2.dll`）。
  - *原生媒体*：直接用浏览器本身的 `<video>` 引擎播放（`/ui/native.html`），完全不启动 MPV。同源的 `mygo://media/stream/` proxy 以支援 Range 的方式喂入 YouTube 的 DASH／HLS 串流，避免分段请求被 CORS 挡掉。字幕由自订的 letterbox 感知 DOM 覆盖层绘制，与 MPV 共用字体／大小／颜色／位置／背景设置。
  - *外部*：用你指定的 MPV／VLC 等播放器可执行文件与参数启动。
  - 画质／编码偏好（AV1/AVC）、硬件解码（`d3d11va-copy`）、GPU 渲染后端、自动播放与音量，皆可在设置调整。
- **订阅**——本机订阅列表（以频道 URL 或 ID 增减）与 OAuth 登录后的官方订阅视图。
- **登录**——OAuth（YouTube Data API，自定义 client id/secret）或直接填 API key；支持 cookie 导入以处理 age-gate／地区限制内容。
- **发布日期排序**——搜索结果可按上传时间由新到旧排序。

### 字幕与翻译
- **自动字幕（ASR）**与任何手动上传的字幕轨，皆按影片缓存在本机。
- **双语字幕**：原文 ASR 与翻译第二行堆叠显示。翻译引擎**以 Go 原生实现**（不用 Python、运行时无外部服务依赖）：
  - 不重复行并行送 Google 与彩云（Caiyun），并有 Microsoft Translator／DeepL（自备密钥）与有道后备；
  - 目标语言为 `zh-Hant` 时，简体结果透过 OpenCC 自动转为繁体；
  - 逐行缓存，再开秒开；
  - 产出 `dual-*.vtt` 由播放器显示。
- 字幕外观（字体／大小／颜色／位置／背景）可调整，MPV 与原生播放器共用。

### AI 影片总结
- 以影片**字幕**为内容来源，调用你设置的一次性 OpenAI 兼容 LLM（base URL／API key／model；可用 NVIDIA NIM、本机 llama.cpp、OpenAI 等）。
- 结构化七段输出：内容结构图・一句话总结・主要诉求・创作动机・重要内容（6–12 重点）・结论・对观众的启示——约 800–1500 字，语言可选（繁中／简中／英／日）。
- **每影片缓存**（`summary.md`＋meta）：重开瞬间显示；「再次总结」强制重产；「清除」删除缓存。
- **开 APP 自动恢复最后一份总结**。
- 可自定义提示词、思考深度（低／中／高／自动）、显示生成耗时。
- **朗读**使用 Microsoft Edge 免费神经语音（不需 API key）：
  - 依语言群组选择声线（中文／English／日本語，男声女声皆有）；
  - 速度 0.85x–1.5x；
  - 长文自动切段（每段约 1000 中文字）逐段合成再合并 MP3；
  - TTS 服务不通时 fallback 到系统 Web-Speech 语音。

### UI／国际化
- 繁体中文（预设）、简体中文、英文完整本地化；深色主题；响应式格子。

## 下载

正式版本都在 [GitHub Releases](https://github.com/aneterw/YTGo/releases)。目前版本：**v0.7.0**。

| 文件 | 说明 |
|---|---|
| [`YTGo-Setup-0.7.0.exe`](https://github.com/aneterw/YTGo/releases/download/v0.7.0/YTGo-Setup-0.7.0.exe) | Inno Setup 安装包——安装前会要求您阅读并同意[授权与免责声明](installer/license.txt)，同意后才继续；安装到 *Program Files*，附开始菜单与选配桌面快捷方式。 |
| [`YTGo_0.7.0_portable.zip`](https://github.com/aneterw/YTGo/releases/download/v0.7.0/YTGo_0.7.0_portable.zip) | 便携版文件夹（免安装，直接执行 `ytgo.exe`）。 |

### 系统需求
- Windows 10/11（x64）与 **WebView2** runtime（Win11 已内建；Win10 若缺请装 [Evergreen Bootstrapper](https://developer.microsoft.com/microsoft-edge/webview2/)）。
- `PATH` 中要有 [`yt-dlp`](https://github.com/yt-dlp/yt-dlp)（用于下载字幕文件；设置页有状态显示）。
- 选配：外部 MPV 执行文件（外部播放模式）；OpenAI 兼容 LLM 的 API key（AI 总结）。
- 核心功能（搜索／播放）不需任何安装与密钥即可使用。

## 快速上手

1. **安装或解压**后执行 `ytgo.exe`。
2. （选配）到「设置」登录——OAuth 或 API key——解锁频道资料与官方订阅。
3. 搜索影片并播放；在「设置 → 播放器」调整画质／编码／硬解。
4. 「设置 → 字幕」开启**双语字幕**并选目标语言——ASR 自动字幕会自动多出一行翻译。
5. 填好「设置 → AI 影片总结」（LLM 网址／密钥／模型／思考深度／总结语言／自定义提示词），点影片卡片上的 **AI 总结** 徽章即可产生总结；按 **朗读** 就用神经语音听总结。

## 设置对照表

| 区块 | 项目 |
|---|---|
| 播放器 | 内建／外部模式、播放器路径与参数、画质（≤1080）、编码（av01/avc）、硬解、vo 后端、自动播放、音量 |
| 登录 | OAuth client id / secret / redirect URI、API key、cookies 导入 |
| AI 影片总结 | LLM 网址／密钥／模型、思考深度、总结语言、自定义提示词、朗读声线、朗读速度 |
| 字幕 | 双语字幕开关、翻译目标语言、预设字幕语言、字体／大小／颜色／位置、缓存状态 |

配置文件：`%APPDATA%\YTGo\ytgo_config.json`；字幕与总结在 `%APPDATA%\YTGo\subtitles\<videoId>\`。

## 开发构建

```powershell
$env:PATH = "C:\mpv\bin;C:\mpv\lib;$env:PATH"
go test -count=1 ./...
go vet ./...
go build -tags libmpv -ldflags "-s -w" -o dist\ytgo.exe .
.\build.ps1 -Version 0.7.0
& "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe" installer\YTGo.iss
```

目录结构：`ui/`（前端）、`internal/`（所有 Go）、`cmd/`（小工具 CLI）、`installer/`（Inno 脚本＋授权文字）、`dist/`（构建产物，不进 repo）。

## 授权与免责

- **YTGo** 采用 [MIT](LICENSE) 授权——详见 [LICENSE.md](LICENSE.md)。
- 随附第三方组件：**libmpv**（LGPL）、**WebView2**（Microsoft）、**OpenCC-go**（Apache-2.0）。
- 本项目与 Google/YouTube 或 Microsoft Edge TTS **无**隶属或背书关系。完整条文见 [installer/license.txt](installer/license.txt)。
- AI 功能是以**您自己的** LLM 密钥处理您的文字——资料与费用皆由使用者自行负责。

YTGo 是 [aneterw](https://github.com/aneterw) 的个人项目。反馈与功能建议欢迎到 [GitHub Issues](https://github.com/aneterw/YTGo/issues)。
