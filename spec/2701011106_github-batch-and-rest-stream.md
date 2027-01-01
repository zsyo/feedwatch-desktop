# GitHub 响应超限修复与 GraphQL 批量抓取接入

## 背景与目标

- Caddy 订阅的 GitHub releases 接口返回约 7.25 MB（其中 30 个 release 的 assets 元数据占约 7 MB），超过 `source/github` 的 4 MiB 响应体上限，每次轮询报 `github: body exceeds 4194304 bytes` 并跳过该订阅。
- `source/github` 已有 GraphQL 批量通道与 `watcher.SetPrefetch` 钩子，但应用层从未接入，配置 GitHub Token 后所有 GitHub 订阅仍逐个走 REST。

## 方案要点

- REST 抓取改为流式 JSON 解码，只物化 `restRelease` 的字段，解码时跳过庞大的 `assets`；`maxBodyBytes` 提高到 16 MiB 作为异常响应兜底，超限错误文案保持 `github: body exceeds N bytes`。
- `graphQLFirst` 调整为 30，与 REST 每页条数一致；`github.Source` 暴露实际使用的 `Token()`；`app.newWatcher` 按有效 token 分组构造 `GraphQLBatchFetcher`，通过 `SetPrefetch` 在每轮预取并写入 `github.WithCache`，无 token 的订阅继续走 REST。
- README / README_EN 补充 Token 启用 GraphQL 批量查询的说明。

## 完成标准

- 响应体大于 4 MiB 且包含大量 assets 的 GitHub REST 订阅可以正常解析。
- 配置全局或订阅 Token 后 GitHub 订阅走 GraphQL 批量通道，单仓库失败回退 REST；无 Token 时行为不变。
- `go fix --diff`、`go build`、`go vet`、`go test` 全部通过。

## 实现记录

- REST：`internal/source/github/parse.go` 的 `parseREST` 改为从 `io.Reader` 流式 `json.Decoder` 解码到 `restRelease`，`assets` 等未使用字段在解码时跳过；`countingReader` + `io.LimitReader(maxBodyBytes+1)` 在超过上限时保留 `github: body exceeds N bytes` 错误；`maxBodyBytes` 提高到 16 MiB（`github.go`）。新增 `TestFetchSkipsLargeAssets` 覆盖超过 4 MiB 且带大量 assets 的响应；实测 Caddy 的 REST 响应未压缩约 7.25 MB（其中 assets 元数据占绝大部分）。
- GraphQL：`batch.go` 的 `graphQLFirst` 调整为 30；`github.Source` 增加 `Token()`；`internal/app/app.go` 的 `newWatcher` 通过 `githubPrefetchHook` 按有效 token 分组构造 `GraphQLBatchFetcher` 并 `SetPrefetch`，每轮预取结果写入 `github.WithCache`，无 token 的订阅不进入批量，单个仓库或整批失败仍由 `source/github` 回退 REST。
- 文档：README.md 与 README_EN.md 的 `github_token` 说明补充 GraphQL 批量抓取。
- 验证：`go fix --diff ./...` 无输出；`go build ./...`、`go vet ./...`、`go test -count=1 ./...` 全部通过；`gofmt -l` 仅报既有未改动的 `internal/app/installer_other.go`。未在真实带 Token 环境下运行桌面端验证 GraphQL 请求，可检查运行日志（debug 级别下的 `github graphql rate limit` 等记录）确认。
