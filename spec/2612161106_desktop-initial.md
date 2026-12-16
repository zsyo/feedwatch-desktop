# FeedWatch Desktop 初版规格

## 目标

用 mygo（v1.0.0-beta.13，原生 UI、非 webview）做一个 Windows 桌面应用：监听多个 GitHub 仓库的 releases，发现新版本时在屏幕右下角弹出自建通知气泡。参考 `G:/code/go/feedwatch` 基础版后端，但只保留桌面气泡这一种通知方式。

## 方案要点

- 后端原样移植参考项目的 `domain` / `filter` / `pace` / `source`(github+atom) / `store`(jsonfile) / `watcher`，仅重写 module import path；`notifier` 只保留接口与 `Multi`，新增 `desktop` 实现。
- 抓取源同时支持 REST（`github`）与 Atom（`atom`），按仓库配置；REST 带条件请求与可选 token。
- 配置层重写为 JSON，存于 `%APPDATA%/feedwatch-desktop`（config.json + state.json）。字段：repos 列表、poll、http、theme（light/dark/auto，默认 light）。
- 首轮静默建立基线，仅后续新 release 弹气泡，避免启动打扰。
- UI 全部用 mygo 原生控件 + 自绘，现代化风格：统一间距/圆角/阴影/语义色，浅色深色两套主题由 `s.Palette` 与 `s.LightDark` 驱动；主题选项 auto 时用 `mygo.Theme.SetSource(ThemeSystem)` 跟随系统。
- 右下角气泡：Frameless + Transparent + AlwaysOnTop(+Panel) + SkipTaskbar 的独立窗口，用 `Screen.PrimaryDisplay().WorkArea` 定位，超时自动关闭、多条向上堆叠、点击打开主窗口。
- 托盘保活：关闭主窗口隐藏到托盘；菜单含显示窗口 / 立即检查 / 退出。

## 完成标准

- `go build ./...`、`go test ./...` 通过。
- 主窗口可增删仓库、配置轮询间隔、切换三种主题且即时生效并持久化。
- 真实仓库验证：首轮不误报；新 release 时右下角弹出气泡，明暗主题样式正确、可堆叠、超时消失；304 条件请求不重复通知。
- 主题默认浅色；选择 auto 时随系统明暗切换；重启后配置保留。
- 视觉效果由用户在实机确认。

## 版本与风险

- mygo beta 版本 API 可能变动，固定 `@v1.0.0-beta.13`。
- Windows 透明/圆角依赖 DirectComposition，需实机确认。
