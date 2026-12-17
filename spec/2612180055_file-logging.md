# 文件日志系统

## 目标

把运行日志记录到程序安装目录 `logs/latest.log`，支持设置页开关与等级调整；启动和每天零轮转归档，旧日志保留 7 天，便于确认运行状态和排查问题。

## 方案

- 新增 `internal/logging` 包，提供基于 `log/slog` 的共享 logger：
  - 当前日志写入 `logs/latest.log`。
  - 启动时把已有 `latest.log` 重命名为 `2006-01-02_15-04-05.log` 归档，再创建新的 `latest.log`。
  - 本地时间每天零点触发同样的轮转，并重新调度下一次。
  - 清理日志目录中超过 7 天的归档；保留 `latest.log` 与 mygo 的 `crash.log`。
  - 支持运行时开关与等级变更；关闭时丢弃日志写入，等级用 `slog.LevelVar` 动态生效。
- `config.Config` 增加 `log.enabled` 与 `log.level`，默认启用、等级为 `info`；旧配置缺省值由 `ApplyDefaults` 补齐，等级纳入 `Validate`。
- `App` 持有日志管理器实例，设置开关和等级时先持久化配置，再即时重配 logger；不因日志设置重启轮询。
- `main.go` 在准备 logs 目录后创建 logger，把 slog logger 注入 App；启动、数据文件、图标字体等早期日志改走该文件日志。
- 设置页增加「日志」卡片：启用开关和等级下拉（调试/信息/警告/错误），沿用 `settingRow` 布局。
- README 数据存储与配置字段说明同步更新。

## 完成标准

- `logs/latest.log` 记录运行日志；每次启动和每天零点生成时间格式归档，7 天前归档自动删除。
- 设置页关闭日志后不再写入新的日志内容，等级变更立即生效。
- 格式检查、`go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 全部通过。
- 本地提交，不执行远端操作。
