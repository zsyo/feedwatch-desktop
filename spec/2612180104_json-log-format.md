# JSON 行日志

## 目标

把 `logs/latest.log` 的内容改为 JSON Lines，每条记录一个独立 JSON 对象，便于脚本和日志系统解析处理。

## 方案

- 在 `internal/logging/logging.go` 中把 `slog.NewTextHandler` 换成 `slog.NewJSONHandler`，保留 `slog.LevelVar`、写入器、启动/零点轮转和 7 天清理逻辑不变。
- 在 `internal/logging/logging_test.go` 增加解析测试：逐行解码 JSON，确认包含 `time`、`level`、`msg` 字段。
- `README.md` 说明运行日志采用 JSON Lines；已归档的历史日志保持原内容，不重写。

## 完成标准

- `logs/latest.log` 每行都是一个可独立解析的 JSON 对象。
- 日志开关、等级、轮转与清理行为保持原有语义。
- 格式检查、`go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 全部通过。
- 本地提交，不执行远端操作。
