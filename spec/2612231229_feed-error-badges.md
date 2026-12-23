# 订阅源错误徽章与自动跳过

## 目标

当订阅源返回明确无法再访问的 HTTP 状态码时，给该源显示红色错误徽章，并在后续轮询中自动跳过请求，避免持续无效请求。

## 方案

- 在 `internal/source` 定义统一的 `HTTPStatusError` 与 `PermanentError` / `PermanentErrorCode`：404（源不存在）、410（源已删除）、451（DMCA）视为永久不可达。401/403 可能由限流或临时凭证引起，不纳入永久跳过。
- `source/github`（含 GraphQL 批量错误）与 `source/atom` 统一返回 `HTTPStatusError`，替换各自包内私有的 `statusError`。
- `domain.FeedState` 新增 `UnavailableCode int`（`json:"unavailable_code,omitempty"`）持久化该状态；`storage.Store` 通过 `ensureColumn` 就地升级 `feed_state` 表并读写该列，同时在 `InvalidateFeed` 中清除它，以便编辑订阅后重新请求。仅测试使用的 `jsonfile` 存储因直接序列化 `SeenState` 自动兼容。
- `watcher` 在 `fetchOne` 前检查已持久化的 `UnavailableCode`：非零则跳过请求；抓取返回永久错误时把状态码写入 outcome。首次运行的 baseline 不被永久错误阻塞；`commit` 记录永久错误码并清空条件请求校验器，不更新 `LastChecked` / `SeenIDs` / `Releases`；成功或 304 时清除旧错误码。
- `app` 新增 `FeedErrors() map[string]int`，向 UI 暴露每个源的永久错误码；`ui.Controller` 增加对应方法，订阅列表项与详情头部显示红色徽章（404「源不存在」、410「源已删除」、451「DMCA」），随 `OnUpdate` 刷新。
- 增加针对性测试：HTTP 错误码识别、watcher 跳过与恢复、SQLite 持久化与 `InvalidateFeed` 清除。

## 完成标准

- 404/410/451 使对应源在订阅列表与详情头显示红色徽章，并持久化；后续周期不再发出 HTTP 请求。
- 编辑订阅（URL/类型/Token/范围等触发刷新）后清除错误状态，可重新请求；源恢复正常后徽章消失。
- 临时错误（429、5xx、网络超时等）不触发徽章与跳过。
- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 通过，改动本地提交。
