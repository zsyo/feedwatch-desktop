# 接入 mygo 安装包打包

## 目标

为项目补齐 `mygo build` 打包配置，生成 Windows 安装包与主程序。

## 方案要点

- `go.mod` 通过 `tool github.com/egoist/mygo/cmd/mygo` 固定 mygo CLI 版本（v1.0.0-beta.13），可直接使用 `go tool mygo build`。
- 根目录新增 `mygo.json`：`name` 为 FeedWatch，`slug` 为 feedwatch，`identifier` 为 `top.aico.feedwatch`，`version` 为 `0.1.0`，输出目录为 `build`。
- 创建 `resources/icon.png`（复制现有 `internal/assets/feedwatch.png`），供 mygo build 生成应用图标与安装器图标。
- 「关于」页版本号优先读取 `mygo.App.Version()`（由 mygo.json 注入），未打包时回退到 `ui.AppVersion`（默认 `dev`）。
- `.gitignore` 增加 `/build/`，避免提交打包产物。
- README 补充 `go tool mygo build` 打包说明。

## 完成标准

- `go tool mygo build -platform windows/amd64` 成功生成 `build/windows-amd64/` 下的主程序与 `feedwatch-setup-0.1.0-amd64.exe`。
- `go fix --diff ./...` 无输出，`go vet ./...`、`go test ./...` 通过。
- 本地提交，不 push。
