# 升级 mygo 到 v1.0.0-beta.19

## 目标

将 `github.com/egoist/mygo` 从 `v1.0.0-beta.18` 升级到 `v1.0.0-beta.19`，连带 `go tool mygo` 一并更新。

## 方案要点

- 执行 `go get github.com/egoist/mygo@v1.0.0-beta.19`、`go mod tidy`。
- 核对破坏性 API：`ui.FindBar` 改为返回 `*FindBarElement`、`ui.TimeInput` 改为返回 `*TimeInputElement`；本项目均未使用，不受影响。
- 核对 Windows 相关变化：
  - `cmd/mygo/nsis.go` 无变化，安装器关闭应用的两轮检查逻辑不变。
  - 隐藏窗口释放 GPU 渲染器与共享 D3D11 设备（#4914），对本项目托盘常驻场景直接生效，可降低后台显存占用。
  - `gpu/d3d11` 统一使用 `IDXGISwapChain1::Present1`（#4880）、DirectManipulation 改用 `WM_TIMER`（#4889）、Windows UIA/TaskDialog 与 DirectWrite 并发修复。
  - `Vibrancy`、`StateKey`、`WindowStateStore`、`SetPath`、`RequestSingleInstanceLock` 等本项目依赖的接口保持不变。
- 通过编译与测试确认无 API 不兼容，并在构建后确认 `Vibrancy` 规避 NVIDIA 卡顿的效果仍保持。

## 完成标准

- `go.mod` 与 `go.sum` 固定到 `v1.0.0-beta.19`。
- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 通过。
