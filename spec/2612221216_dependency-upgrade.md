# 依赖升级

## 目标

确认并提交当前依赖升级：`golang.org/x/mod` 从 `v0.42.0` 升级到 `v0.44.0`，`modernc.org/sqlite` 从 `v1.62.0` 升级到 `v1.64.0`，`golang.org/x/tools` 校验信息更新到 `v0.53.0`。

## 方案

- 使用项目固定 Go 工具链运行 `go mod tidy -diff`，确认 `go.mod` 与 `go.sum` 一致；如有差异则应用 tidy 结果。
- 运行 `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...`，确认升级后没有 API 或行为回归。
- 仅提交 `go.mod`、`go.sum` 与本次规格文档，不执行远端操作。

## 完成标准

- `go mod tidy -diff` 无差异。
- 静态检查、构建和全量测试通过。
- 依赖升级修改已本地提交，工作区无本次相关残留。
