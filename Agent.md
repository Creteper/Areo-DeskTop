# Areo DeskTop — Agent Guidelines

本文件定义在本仓库中进行开发、重构与协作时必须遵守的工程规范。

---

## 1. UI 与组件使用规范（HeroUI 优先）

- **优先使用 HeroUI 官方组件**：前端所有通用交互与界面元素（按钮、卡片、标签、开关、选项卡、输入框、弹窗、提示框、分隔线等）均应优先使用 `@heroui/react`（v3）自身提供的官方组件。
- **不确定时必须先网查确认**：当不确定 HeroUI 是否已提供某类组件或能力时，**必须先上网查阅 HeroUI 官方文档**（如 `https://heroui.com` / HeroUI v3 文档，同时可核对本地 `frontend/node_modules/@heroui/react` 导出），确认官方文档中确实没有对应组件后，才允许自行编写自定义组件实现。
- **主题约束**：默认采用 HeroUI 原生深色主题变量（`--background` / `--surface` / `--accent` / `--border`），**不开启 Vibrant Palette**，避免随意硬编码偏色背景覆盖默认主题。
- **克制文案原则**：不要在界面各处堆砌操作提示、引导语或教学浮条，**尽量不写操作提示**；保持界面干净克制，通过直观的图标、排版与自然交互让用户一眼即懂。

---

## 2. Git 分支、提交与 PR 工作流

- **大任务必须新建分支开发**：凡涉及新功能、架构调整、跨模块修改或较大规模的 UI 重构，不得直接在 `main` 分支上提交，必须先从最新 `main` 切出语义化分支（如 `feat/<feature-name>`、`fix/<issue-name>`、`refactor/<scope>`）并在新分支上进行 `commit`。
- **提交前完成基本验证**：提交前需确保后端测试与前端构建通过：
  - `go test ./...`
  - `npm --prefix frontend run build`
- **用户确认后再提 PR**：完成开发与本地验证后，先向用户展示变更并等待用户确认；**在用户明确确认此次更新完成后**，再将新分支推送至远端并创建 Pull Request 合入 `main`（例如使用 `gh pr create`）。

---

## 3. 项目结构速览

- **后端（Go + Wails v2）**：根目录 `*.go`（`main.go`、`app.go`、`launcher.go`、`launcher_window.go`、`win32_windows.go`、`icon_windows.go`、`colorpicker_windows.go`、`colorparse.go`、`store.go`、`models.go`）。
- **前端（React 19 + TypeScript + Tailwind CSS v4 + HeroUI v3）**：`frontend/src/`。
- **Windows 安装程序与发布**：`build/windows/installer/project.nsi`、`.github/workflows/release.yml`。
