# GitHub GraphQL 元数据预取与 REST 正文回退

## 问题

实测 GraphQL 批量查询在请求 `descriptionHTML` 时，即使只有 6 个仓库也会在约 10.9 秒被 GitHub 网关返回 `502 Bad Gateway`（18 个仓库带 `descriptionHTML` 为 504/502）；仅去掉 `descriptionHTML` 保留 `description` 时，9 个仓库的单次请求耗时约 82 秒、响应约 2.2 MB，远超默认 15 秒客户端超时。当前查询语法本身有效（单仓库或只请求元数据字段均返回 200），REST 也正常。另外检查发现 `graphQLResponse` 的解析结构多包了一层 `repository`，与真实 GraphQL 响应的 `data.<alias>.releases` 结构不符，导致真实请求的每个仓库都被判为不存在并回退 REST。

## 方案要点

- `internal/source/github`：
  - GraphQL 批量查询只取元数据（`databaseId name tagName url isPrerelease isDraft publishedAt updatedAt`），不再请求 `description`/`descriptionHTML`；`batchSize` 调整为 15 以缩短单次请求时间。
  - 修正 `graphQLResponse` 解析：`data.<alias>` 直接是仓库对象（`{"releases":{"nodes":[...]}}`），没有 `repository` 包装层；同步修正测试 mock 与 `batch.go` 的空值判断。
  - `graphQLRelease` 更名为导出的 `ReleaseNode`；移除 `parseGraphQL`，新增 `MetadataIDs(nodes, scope, limit)` 按订阅的 scope 与 limit 返回与 REST 一致的 release ID。
  - `BatchResult` 增加 `Unchanged`，缓存条目仅在元数据表明该仓库所有订阅均无新版本时写入；`Source.Fetch` 命中 `Unchanged` 返回 `NotModified: true`（不重写历史与 REST validator），其余情况继续走 REST 获取完整正文。暴露 `Source.Limit()`。
- `internal/watcher`：prefetch 钩子签名增加 `domain.SeenState`，使钩子可按订阅的 `SeenIDs` 判断是否有新版本；`needsMessageRefresh` 移到 `domain.FeedState.NeedsMessageRefresh()` 供 watcher 与 app 共用。
- `internal/app`：`githubPrefetchHook` 先调用元数据预取，再按仓库聚合该仓库所有订阅的判断结果——任一订阅存在未见 release、缺少状态或历史需要刷新正文时，该仓库不写入缓存并回退 REST；全部订阅都已见过则写入 `Unchanged` 缓存。
- 测试：更新 `batch_test.go`，新增 `MetadataIDs`、`Unchanged` 缓存与 `allMetadataKnown` 判断的单元测试。

## 完成标准

- 带 Token 的常规轮询只发送不带描述字段的 GraphQL 元数据请求，无更新订阅不再触发 REST 请求或重复更新历史。
- 有新版本的仓库回退 REST 获取完整正文、更新历史与 ETag，新版本正常通知。
- 元数据批次失败、仓库不可用、首次运行或历史需要刷新正文时仍回退 REST。
- `gofmt`、`go fix --diff ./...` 无输出；`go build ./...`、`go vet ./...`、`go test -count=1 ./...` 通过。
