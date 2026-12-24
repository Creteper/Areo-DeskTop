<div align="center">
  <img src="build/appicon.png" alt="Areo DeskTop" width="84" height="84" />
  <h1>Areo DeskTop</h1>
  <p><strong>一个软件搞定大部分快捷工具的桌面效率软件。</strong></p>
  <p>
    <a href="https://github.com/Creteper/Areo-DeskTop/releases/latest"><img src="https://img.shields.io/github/v/release/Creteper/Areo-DeskTop?style=flat-square&color=006FEE" alt="Latest Release" /></a>
    <a href="#license"><img src="https://img.shields.io/badge/license-MIT-blue.svg?style=flat-square" alt="MIT License" /></a>
    <img src="https://img.shields.io/badge/platform-Windows%20x64%2FARM64%20%C2%B7%20Linux%20x64-0078D6.svg?style=flat-square" alt="Platforms" />
    <img src="https://img.shields.io/badge/stack-Wails%20%C2%B7%20Go%20%C2%B7%20React%20%C2%B7%20HeroUI-18181b.svg?style=flat-square" alt="Tech Stack" />
  </p>
</div>

---

## 下载与自动更新

前往 [Releases](https://github.com/Creteper/Areo-DeskTop/releases/latest) 获取最新版本（提供 `SHA256SUMS.txt` 校验）：

- **Windows x64 / ARM64 安装版（推荐）**：`Areo-DeskTop-*-windows-<arch>-installer.exe`，支持自定义安装路径，安装后自动打开设置。
- **Windows x64 / ARM64 便携版**：`Areo-DeskTop-*-windows-<arch>-portable.exe`，单文件开箱即用。
- **Linux x64**：`Areo-DeskTop-*-linux-amd64.tar.gz`（GTK3 / WebKit2GTK 4.1）。
- **安全自动更新**：启动自动检测 GitHub 最新版本，下载后强制比对官方 `SHA256SUMS.txt` 哈希值，校验通过自动替换重启。

---

## 核心能力

### 1. 快速启动（Quick Launcher）
- **绝对置顶独立浮窗**：默认 `Ctrl + Space`（支持自定义与单键功能键），居中偏上弹出，有结果平滑上移。
- **极速本地检索**：Go 内存索引开始菜单、桌面应用与系统工具，支持拼音/缩写模糊匹配、MRU 频率排序与高清原生图标。
- **更多菜单（`→` / `←`）**：支持以管理员运行（UAC）、定位文件夹、隐藏与当前查询置顶，返回自动复原搜索现场。
- **内置效率命令**：快捷网页搜索（`s / b / g / bd / bi / gh`）、实时数学计算、屏幕颜色吸管（11×11 像素放大镜）、快捷颜色预览（HEX / RGB / HSL）与屏幕截图。

### 2. 屏幕截图、标注、OCR 与实时 AI 翻译
- **微信级截图体验**：默认 `Ctrl + Shift + A`（支持 `F1` / `PrintScreen` 等自定义），Per-Monitor DPI v2 1:1 物理像素捕获、自动识别窗口边界、自由拖拽与 11×11 像素放大镜、`Esc` 任意阶段秒退。
- **独立图层标注**：内置矩形、椭圆、箭头、画笔与原生中文输入法文字标注，支持 3 档粗细/字号与 6 色切换；每个绘制元素均为独立图层，支持点击选中、虚线框拖拽移动、4 角缩放、实时改色与 `Ctrl+Z` 撤销。
- **离线文字识别（OCR）**：基于 Windows 原生 `Windows.Media.Ocr` + 深色反色与 2×～3× 超采样预处理，分栏展示原图直接选字与「按图排版 / 纯文本」拖拽复制。
- **选区原位实时 AI 翻译**：截图工具栏一键触发，OCR 识别后交由已配置 AI 模型翻译，自动采样周边背景色将译文无缝贴回原图原处，并支持一键复制/保存译图。

### 3. AI 提供商管理与安全防护
- **多提供商支持**：内置 **OpenAI、Anthropic、Gemini、DeepSeek、Ollama**，支持新增 **自定义提供商**（OpenAI / Anthropic 协议，Base URL 与可选 API Key）。
- **DeepSeek 官方 PKCE 登录**：遵循 `deepseek-harness` 协议的浏览器授权登录（PKCE S256 + 256-bit State + 本机回环单次回调 + 严格域名锁定 + 禁用重定向）。
- **本地加密与动态模型拉取**：所有 API Key 与账号令牌均通过 Windows DPAPI（`CryptProtectData`）绑定当前用户加密落盘，原始令牌不暴露给前端；自动聚合可用提供商模型，未配置 Key 的内置提供商自动禁用。

### 4. 定时专注与任务提醒
- **全天可控提醒**：支持全局大弹窗与 5 方位桌面 Toast 提醒、跳过当前阶段、今日休息、休眠唤醒补触发与过时自动勾选。
- **双视图与月度活跃**：列表视图 + 24 小时分层时间线视图、每日复盘结账本、GitHub 风格月度专注热力图与磁吸灵动迷你浮窗。

---

## 快捷命令速查

| 输入 | 功能 |
| :--- | :--- |
| `截图` / `jt` / `screenshot` | 启动屏幕截图（支持自动框选、标注、OCR 与原位 AI 翻译） |
| `color` / `ys` / `颜色` / `yan s` | 启动屏幕颜色吸管与像素放大镜 |
| `ys #006FEE` / `color rgb(0,111,238)` | 快捷颜色预览与 HEX / RGB / HSL 互转复制 |
| `s <关键词>` | 使用默认搜索引擎搜索 |
| `b` / `g` / `bd` / `bi` / `gh <关键词>` | Bing / Google / 百度 / Bilibili / GitHub 搜索 |
| `(12 + 8) * 5` | 实时数学计算并复制结果 |
| `→` / `←` | 进入选中项「更多菜单」 / 返回并复原搜索现场 |

---

## 本地开发与构建

环境要求：Windows 10/11（或 Linux GTK3 / WebKit2GTK 4.1）、Go 1.24+、Node.js 22+、[Wails CLI v2](https://wails.io/)。

```bash
# 开发模式（前后端热重载）
wails dev

# 运行单元测试
go test -v ./...

# 构建安装包与可执行文件
wails build -nsis
```

---

## License

<a id="license"></a>
[MIT License](LICENSE) © 2026 [Creteper](https://github.com/Creteper)
