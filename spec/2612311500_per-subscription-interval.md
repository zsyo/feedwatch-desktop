# 每订阅独立检查间隔

## 目标

支持为单个订阅设置独立轮询间隔，未设置时跟随全局检查间隔。

## 方案要点

- `internal/config/config.go`：`RepoConfig` 增加 `interval`（Duration，零值跟随全局）；`Config.Validate` 拒绝负值。
- `internal/watcher/watcher.go`：`FeedTask` 增加 `Interval`；`Run` 改为按每个任务到期时间调度，仅执行到期任务，`RunOnce` 仍全量检查；首次调度周期覆盖全部任务以建立基线。
- `internal/app/app.go`：`buildTasks` 传入订阅的间隔。
- `internal/ui/repo.go` / `window.go`：订阅表单增加「检查间隔」选择（跟随全局或具体间隔），校验并保存；订阅列表项显示自定义间隔标记。

## 完成标准

- 订阅表单可选择跟随全局或指定检查间隔，保存并持久化。
- 巡检按各自间隔执行，到期的订阅被单独检查，间隔跟随全局的订阅保持原有节奏。
- 编译与现有测试通过。
