# 检查进度与结果反馈

## 目标

点击立即检查或周期轮询进行时，在界面显示本轮检查进度与各订阅的结果摘要，不再只有一次性 Toast 与最后检查时间。

## 方案要点

- `internal/domain/model.go`：新增 `FeedCheckStatus`（等待/正常/无变化/失败/跳过）、`FeedCheckResult` 与 `CheckProgress`。
- `internal/watcher/watcher.go`：`Options` 增加 `OnCheckStart`、`OnCheckFeed`、`OnCheckFinish` 回调；周期或手动检查取得周期锁后触发开始，每个订阅抓取完成后回调结果（永久不可用记为跳过，304 记为无变化，失败附带错误信息），周期结束触发完成。
- `internal/app/check.go`：`App` 维护检查进度状态，回调时更新并按订阅名累计完成数；每次更新与结束通过 `notifyUpdate` 通知 UI 刷新。`CheckProgress` 返回快照副本。周期与立即检查共用同一进度状态与周期锁。
- `internal/ui/check.go`、`window.go`：订阅列表页显示检查状态行（运行中显示 `正在检查 n/total`，完成后显示正常/无变化/失败/跳过计数），失败时标红；点击状态行打开「检查进度与结果」对话框查看每个订阅的状态与错误信息。`Controller` 增加 `CheckProgress`。

## 完成标准

- 立即检查或周期检查期间界面实时显示进度（n/total），完成后显示汇总计数。
- 对话框列出本轮每个订阅的检查结果；失败项显示错误摘要。
- 与周期检查互斥时不会产生卡在运行中的进度状态。
- 编译、`go fix --diff ./...` 与现有测试通过。
