# 重定向到非 Atom/RSS 内容的错误徽章

## 目标

Atom 订阅源发生 301/302 等重定向且最终内容不是 Atom/RSS 时，显示红色「重定向错误」徽章，并在订阅列表显示最近失败时间，避免界面看起来正常、「最后检查」一直停在旧时间。真实订阅地址不写入 spec 或代码。

## 方案

- 日志中的表现是自动跟随重定向后拿到 HTML 页面，报 `atom: unsupported feed root <html>`，且该失败可能是间歇性的，因此不能永久跳过请求；只记录当前错误状态，下一轮照常重试，成功或 304 后清除。
- `internal/source` 新增 `RedirectContentError`：当 `http.Client` 跟随了 3xx 重定向（`resp.Request.URL` 与请求 URL 不同）且最终解析失败，或重定向次数超限时返回。`internal/source/atom` 在 `parseFeed` 失败且发生重定向时包装该错误。
- `domain.FeedState` 新增 `ErrorKind`、`ErrorAt` 持久化当前错误类别与最近失败时间；`storage.Store` 通过 `ensureColumn` 就地升级 `feed_state` 表并读写，`InvalidateFeed` 同时清除。已有的 `UnavailableCode`（404/410/451 永久跳过）保持不变，同时映射到错误类别以便 UI 统一展示。
- `watcher.outcome` 增加 `errorKind`：永久错误映射到 `not_found` / `gone` / `dmca`，重定向内容错误映射到 `redirect`；`commit` 记录错误类别与失败时间，不改写 `LastChecked`；成功或 304 清除错误状态。`baseline` 不被这类错误阻塞。
- `app.FeedErrors()` 返回 `map[string]domain.FeedError`（类别与失败时间）；UI 订阅列表与详情头显示红色徽章（含 `源不存在` / `源已删除` / `DMCA` / `重定向错误`），徽章 tooltip 说明原因与最近失败时间，列表第二行在出错时显示「检查失败 <时间>」。
- 增加测试覆盖重定向到 HTML 的错误识别、徽章状态持久化与恢复、以及永久错误不受影响。

## 完成标准

- 重定向到非 Atom/RSS 内容时显示红色「重定向错误」徽章与最近失败时间，不再无提示地停留在上次成功时间。
- 该错误不触发永久跳过；源恢复正常（成功或 304）后徽章自动消失，`LastChecked` 语义不变。
- 404/410/451 的徽章与跳过行为保持不变。
- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 通过，改动本地提交。
