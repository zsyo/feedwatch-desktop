# 增加订阅抓取与配置变更的日志颗粒度

## 目标

让 `latest.log` 能定位某个订阅实际请求的 URL、重定向目标以及订阅地址变更，避免从日志无法区分「源自行恢复」和「用户改了正确地址」。

## 方案

- `watcher.FeedTask` 增加可选 `URL` 字段，由 `app.buildTasks` 从配置填充；`outcome` 同步携带 `url`。watcher 所有订阅相关日志（抓取开始、304、成功、过滤丢弃、错误、永久跳过、重定向错误、恢复、缓存更新）统一带 `feed` 与 `url`。
- `commit` 在订阅从错误状态恢复时输出 debug 日志，记录原错误类别、失败时间和当前 URL，便于与配置变更日志对照。
- `app.UpdateRepo` / `UpsertRepo` / `RemoveRepo` / `SetEnabled` 增加 Info 日志，记录订阅名、旧地址与新地址、`url_changed` 等字段；不输出 Token 等凭证。
- `source.RedirectContentError` 增加 `FinalURL` 字段；`atom` 与 `github` 的 source 层增加 debug 日志，记录请求 URL、最终 URL、响应状态码与是否发生重定向；重试日志带 URL。
- 增加测试验证日志中包含订阅地址与配置变更信息；真实订阅地址不写入 spec 或代码。

## 完成标准

- 日志中每条订阅相关记录都能看到对应地址；重定向错误能看到重定向目标地址。
- 用户在界面修改订阅地址后，日志明确记录旧地址、新地址及 `url_changed`。
- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 通过，改动本地提交。
