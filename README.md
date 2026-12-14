<div align="center">
  <img src="build/appicon.png" alt="Areo DeskTop" width="84" height="84" />
  <h1>Areo DeskTop</h1>
  <p><strong>一个软件搞定大部分快捷工具的 Windows 桌面效率软件。</strong></p>
  <p>
    <a href="https://github.com/Creteper/Areo-DeskTop/releases/latest"><img src="https://img.shields.io/github/v/release/Creteper/Areo-DeskTop?style=flat-square&color=006FEE" alt="Latest Release" /></a>
    <a href="#license"><img src="https://img.shields.io/badge/license-MIT-blue.svg?style=flat-square" alt="MIT License" /></a>
    <img src="https://img.shields.io/badge/platform-Windows%2010%2F11-0078D6.svg?style=flat-square" alt="Windows" />
    <img src="https://img.shields.io/badge/stack-Wails%20%C2%B7%20Go%20%C2%B7%20React%20%C2%B7%20HeroUI-18181b.svg?style=flat-square" alt="Tech Stack" />
  </p>
</div>

---

## 下载与安装

前往 [Releases](https://github.com/Creteper/Areo-DeskTop/releases/latest) 下载最新版本：

- **安装版（推荐）**：`Areo-DeskTop-*-windows-amd64-installer.exe`，支持自定义安装路径（自动创建 `Areo DeskTop` 子目录），安装完成后自动打开设置界面。
- **便携版**：`Areo-DeskTop-*-windows-amd64-portable.exe`，单文件免安装，开箱即用。

---

## 核心能力

### 1. 快速启动（Quick Launcher）
- **独立悬浮窗口**：默认 `Ctrl + Space`（支持预设与任意组合键自定义），屏幕居中偏上出现，输入结果后平滑上移。
- **极速本地检索**：纯 Go 内存索引开始菜单、桌面应用与系统工具，支持拼音/缩写模糊匹配、MRU 使用频率排序与原生高清图标提取。
- **更多操作菜单**：光标在最右按 `→` 逐项滑入更多菜单（支持菜单内检索、光标最左按 `←` 复原现场）：
  - 以管理员身份运行（UAC）
  - 打开文件所在文件夹
  - 隐藏指定项（设置内可一键恢复）
  - 在当前查询中置顶
- **内置效率工具**：
  - **快捷网页搜索**：`s ` 默认搜索（可配置引擎）以及 `b ` Bing、`g ` Google、`bd ` 百度、`bi ` Bilibili、`gh ` GitHub。
  - **实时数学计算**：直接输入算式（如 `(12 + 8) * 5`、`sqrt(144)`），回车复制结果。
  - **屏幕颜色吸管**：输入 `color` / `ys` / `颜色` / `yan s` 启动，自定义吸管光标 + 11×11 像素级放大镜，支持 `Tab` 切换 HEX/RGB 与方向键 1px 微调。
  - **快捷颜色预览**：输入 `color` / `ys` + HEX / RGB / HSL（或直接输入 `#006FEE`、`rgb(...)`、`hsl(...)`）实时预览并一键复制各格式色值。
- **外观配置**：基于 HeroUI 原生深色主题，支持选中样式、底色、圆角、宽度与最大条数实时调整。

### 2. 定时任务与任务提醒（Focus & Reminders）
- **全局置顶提醒**：按每日自定义时段准点弹窗提醒，支持休眠/锁屏唤醒自动补触发、延后稍候与柔和提示音。
- **双视图日程**：支持「列表视图」与「24 小时分层时间线视图」，内置单时段子任务与每日复盘结账本。
- **灵动迷你浮窗**：支持顶部与左右屏幕边缘磁吸停靠，鼠标移开自动收起为窄条，移入平滑展开。
- **系统托盘与自启**：支持 Windows 开机静默自启、托盘驻留及关闭按钮行为自定义。

---

## 快捷命令速查

| 输入 | 功能 |
| :--- | :--- |
| `s <关键词>` | 使用已配置的默认搜索引擎搜索 |
| `b` / `g` / `bd` / `bi` / `gh <关键词>` | Bing / Google / 百度 / Bilibili / GitHub 搜索 |
| `color` / `ys` / `颜色` / `yan s` | 启动屏幕颜色吸管与像素放大镜 |
| `ys #006FEE` / `color rgb(0,111,238)` | 快捷颜色预览与 HEX / RGB / HSL 互转复制 |
| `(12 + 8) * 5` | 实时数学计算并复制到剪贴板 |
| `→` / `←` | 进入选中项「更多菜单」 / 返回并复原搜索现场 |

---

## 本地开发与构建

环境要求：Windows 10/11、Go 1.22+、Node.js 20+、[Wails CLI v2](https://wails.io/)。

```bash
# 启动开发模式（支持前后端热重载）
wails dev

# 运行后端单元测试
go test ./...

# 构建正式版安装包 / 可执行文件（输出至 build/bin/）
wails build
```

---

## License

<a id="license"></a>
[MIT License](LICENSE) © 2026 Creteper
