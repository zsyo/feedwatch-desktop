# 升级 mygo 到 v1.0.0-beta.15

## 目标

把项目依赖从 `github.com/egoist/mygo v1.0.0-beta.14` 升级到 `v1.0.0-beta.15`，保持现有桌面通知、UI、音频与打包行为不变。

## 方案

- 对照 beta.14 → beta.15 的发布说明与本地模块源码差异，筛出本项目实际使用的 API 迁移点。
- beta.15 的破坏性变更涉及 `protocol`、`updater.SetHTTPClient`、`Element.Access`、`NewEngineVideoPlayer`、`ui/markdown.Options.OnLink`、`TreeElement`、`NumberInput`；本项目未使用这些 API，升级后再次验证。
- 更新 `go.mod` / `go.sum`，只改必要代码，不顺手重构无关功能。
- 升级后执行 `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 全量验证。
- 本地提交，不执行远端操作。

## 完成标准

- `go.mod` 使用 `v1.0.0-beta.15`，`go.sum` 同步更新且 `go mod tidy -diff` 无差异。
- 项目代码兼容新版 API。
- 全量格式检查、静态检查、构建和测试通过；工作区干净。
