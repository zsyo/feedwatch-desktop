# GraphQL 预取改为只查询本轮到期的任务

## 目标

不同检查间隔的订阅按各自到期时间运行批次时，GraphQL 批量预取只查询本周期到期的 GitHub 源，不再每轮查询全部启用的 GitHub 仓库。

## 方案要点

- `watcher.SetPrefetch` 的钩子签名改为 `func(context.Context, []FeedTask) context.Context`，`runTasks` 调用时传入本轮 `tasks`（`RunOnce` 全量或 `Run` 的到期子集），`CheckFeed` 的单订阅检查自然只会传入该订阅。
- `app.githubPrefetchHook` 在构造时仅检查是否存在带 token 的 GitHub 任务并准备共享 HTTP client 与按 token 缓存的 `GraphQLBatchFetcher`；每轮钩子内只对本轮传入的任务按 token 分组去重后调用 `Prefetch`，把结果写入当轮缓存并挂到 ctx；本轮没有可预取任务时返回原 ctx。

## 完成标准

- 自有间隔的订阅批次只预取该批次的 GitHub 仓库，未到期的 GitHub 源不发起 GraphQL 请求；到期批次仍按 token 合批查询。
- 单订阅手动检查只查询该订阅的仓库；无 token 的任务继续走 REST。
- `go fix --diff`、`go build`、`go vet`、`go test` 通过。

## 实现记录

- `internal/watcher/watcher.go`：`prefetch` 字段与 `SetPrefetch` 签名改为 `func(context.Context, []FeedTask) context.Context`；`runTasks` 调用钩子时传入本轮 `tasks`（`RunOnce` 为全部任务，`Run` 为本次到期子集，`CheckFeed` 为单订阅）。
- `internal/app/app.go`：`githubPrefetchHook` 构造时只检查是否存在带 token 的 GitHub 任务并保留 HTTP client 与按 token 复用的 `GraphQLBatchFetcher`；每轮在钩子内按传入任务重新分组、去重并调用 `Prefetch`，结果写入当轮 `github.NewCache()`；本轮没有可预取任务时直接返回原 ctx。
- 验证：`go fix --diff ./...` 无输出；`go build ./...`、`go vet ./...`、`go test -count=1 ./...` 全部通过（`gofmt -l` 仅报既有未改动的 `internal/app/installer_other.go`）。未新增时间调度单测，未在真实带 Token 环境中手动验证 GraphQL 请求数量。
