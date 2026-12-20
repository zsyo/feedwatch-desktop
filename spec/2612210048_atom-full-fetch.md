# Atom 订阅固定全量获取

## 目标

Atom 订阅不再按标题猜测正式版/预发布，也不要求用户配置版本正则；所有 entry 一律获取并展示，避免两段版本、带后缀版本等格式导致漏数据。GitHub 订阅仍按发布标记和发布范围过滤。

## 方案

- Atom 源协议没有结构化的 stable/prerelease 字段，标题里的版本文本不可靠，因此运行时忽略 `release_scope`、`filter.stable_only`、`filter.version_pattern`。
- `app.buildTasks` 对 Atom 固定使用一套仅提取展示版本的过滤规则：用宽松数字版本正则设置 `Version` / `CoreVersion`，但不启用 `StableOnly`、`PrereleaseOnly`、include/exclude，所有 entry 都保留。
- 已保存的 Atom 订阅即使残留 `stable` 或旧正则，也在运行时被忽略；启动时对残留旧范围/旧正则/include/exclude 的 Atom 订阅调用 `InvalidateFeed`，把配置规范化为 `all` + 空过滤规则并保存，让下一次轮询重新抓取并回填发布列表，且迁移只执行一次。
- 订阅编辑表单移除 Atom 的“版本正则”字段；Atom 不再显示“发布范围”，保存时固定写入 `all` 与空过滤规则。GitHub 表单和过滤行为不变。
- README 的发布范围说明同步改为只有 GitHub 支持范围过滤，Atom 固定全量。
- 过滤测试覆盖宽松展示正则保留两段版本、预发布样式标题和无版本标题。

## 完成标准

- Leonida-Map-Tracker 这类两段版本 Atom feed 无需任何正则即可显示 10 条发布数据。
- Atom 订阅保存后不再出现版本正则/发布范围输入；旧配置也不会影响获取结果。
- GitHub 订阅的发布范围、Token、发布标记过滤保持原行为。
- `gofmt`、`go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 全部通过。
- 本地提交，不执行远端操作。
