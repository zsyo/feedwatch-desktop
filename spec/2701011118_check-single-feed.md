# 空数据处「立即检查」改为仅检查当前订阅

## 目标

发布数据空状态里的「立即检查」按钮只检查当前选中的订阅，不再带动所有订阅；订阅列表顶部与侧边栏快捷操作、托盘菜单的立即检查仍检查全部订阅。

## 方案要点

- `ui.Controller` 增加 `CheckFeed(name string)`；`internal/app/app.go` 实现单订阅检查：复用 `buildTasks` 后按名称过滤得到单个任务，用共享的 watcher 组装函数构造一次性 watcher 并 `RunOnce`，与周期轮询和其他检查共用 `pollMu` 锁。
- 状态库还不存在时（从未完成过任何基线周期），单订阅检查会回退到全量基线周期，避免保存只含单个订阅的状态导致其余订阅后续把全部历史当新发布通知。
- 空状态按钮改为调用 `CheckFeed(currentRepo().Name)`；其他立即检查入口保持 `CheckNow()`。

## 完成标准

- 空数据下的「立即检查」只更新当前订阅的数据、检查进度与通知，其他订阅不被请求。
- 全量检查入口行为不变；首次无状态时仍按完整基线流程处理。
- `go fix --diff`、`go build`、`go vet`、`go test` 通过。

## 实现记录

- `internal/ui/window.go`：`Controller` 增加 `CheckFeed(name string)`；右侧发布数据空状态的「立即检查」按钮改用 `ctrl.CheckFeed(currentRepo().Name)`，订阅列表顶部图标、侧边栏快捷操作与托盘仍调用 `CheckNow()`。
- `internal/app/app.go`：从 `newWatcher` 拆出 `newWatcherFor(tasks, cfg)` 复用 notifier、轮询参数与 GraphQL 预取钩子；新增 `CheckFeed(name)` 只保留目标订阅任务并异步 `RunOnce`，共用 `pollMu` 周期锁；加载状态为 `store.ErrNotFound` 时回退全量基线周期。
- 验证：`go fix --diff ./...` 无输出；`go build ./...`、`go vet ./...`、`go test -count=1 ./...` 全部通过（`gofmt -l` 仅报既有未改动的 `internal/app/installer_other.go`）。单订阅检查的桌面端交互未在 GUI 中手动验证。
