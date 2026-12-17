# 查询任务加锁

## 目标

同一时间只执行一个查询批次。手动「立即查询」与定时轮询重叠时，后触发的任务直接跳过，不再产生重复通知牌堆。

## 根因

`App.CheckNow` 每次创建新的 `watcher.Watcher` 并起 goroutine，定时轮询使用另一个 Watcher 实例。`RunOnce` 只在单个 Watcher 内部串行，实例之间没有互斥，因此多个批次可以同时读取同一份旧状态、发送同一批新版本通知。

## 方案

- `App` 持有唯一的 `sync.Mutex`，所有 Watcher（定时轮询与每次手动查询）共享它。
- `watcher.Options` 增加 `CycleLock`；`RunOnce` 在开头 `TryLock`，失败时记日志并直接返回，不执行查询、通知、落库，也不触发 `OnCycle`。
- 锁覆盖完整的 fetch → notify → commit/save 周期；锁在 `OnCycle` 之后释放。
- 增加并发测试：一个批次阻塞时，共享同一锁的另一批次必须立即跳过，且不产生通知。

## 完成标准

- 连续点击「立即查询」或手动与定时触发重叠时，只会出现一个牌堆。
- 格式检查、`go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 全部通过。
- 本地提交，不执行远端操作。
