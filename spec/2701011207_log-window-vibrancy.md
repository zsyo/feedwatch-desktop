# 日志窗口启用 Vibrancy 与自绘标题栏以规避 NVIDIA 浮窗卡顿

## 目标

日志窗口打开时出现 NVIDIA 浮窗并卡顿；让它采用与主窗口相同的窗口组合，走 DirectComposition 渲染路径，同时统一标题栏观感。

## 方案要点

- `NewLogWindow` 的窗口选项与主窗口对齐：`TitleBarStyle: mygo.TitleBarHidden`、`HideWindowButtons: true`、`AutoHideMenuBar: true`、`Vibrancy: mygo.VibrancySidebar`；标题仍为 `locales.LogWindowTitle()`。
- 视图改用 `customTitleBar`（传窗口 getter、页面标题「运行日志」与应用图标），复刻主窗口的窗口按钮与拖动区域；按主窗口方式设置 `ctx.SetTooltipStyle`，并根据 `ctx.Vibrancy()` 让根背景透明（材质仅在标题栏透出，内容区保持 `Palette.Background` 不透明）。
- 自动滚动由平滑动画改为即时滚动 `scroll.ScrollTo(0, math.MaxFloat32)`，避免高频新行下连续动画叠加。

## 完成标准

- 日志窗口标题栏外观与主窗口一致，标题栏拖动、最小化/最大化/还原/关闭按钮正常。
- 打开日志窗口不再触发 NVIDIA 浮窗与卡顿（需实机验证）。
- `go fix --diff ./...` 无输出，`go vet ./...`、`go build ./...`、`go test -count=1 ./internal/ui` 通过。
