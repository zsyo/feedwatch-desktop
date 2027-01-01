# 清理仅测试使用与无引用的代码

## 目标

清理静态排查确认的无用生产代码，保留生成代码（`resources/locales/catalog_gen.go`）与通过接口或编码钩子被调用的代码。清理后生产行为不变，测试继续覆盖真实生产路径。

## 清理范围

- `internal/notifier`：移除仅由测试构造的 `Multi`/`FailurePolicy` 多通道分发（`fanout.go`）及未被使用的注册表类型，只保留 `Notifier` 接口与桌面通知实现；删除 `internal/watcher/fanout_test.go`。
- `internal/store`：移除仅测试导入的 `jsonfile` 实现与未被使用的 `StoreSpec`/`Factory`/`Registry`；`internal/watcher/integration_test.go` 改用生产使用的 `storage.Store`（临时 SQLite）。
- `internal/source/github`：移除仅测试调用的 `PrefetchInto` 与 `repoSource`（生产预取钩子在 `internal/app/app.go` 中），并移除无引用的 `IsValidSourceType`、`APIPath`、`ContentPolicy`、`Limit`；保留批量预取本身与相关测试。
- `internal/ui`：移除未被调用的 `NewMainView`。
- `internal/pace`：移除仅用于测试断言的 `(*Gate).Spacing()`，相关断言改为读取包内字段或验证实际等待行为。

## 不做清理

- `resources/locales/catalog_gen.go` 等生成代码。
- `config.Duration.MarshalJSON/UnmarshalJSON`、`storage.Store.LoadWindowStates/SaveWindowStates`、`source.RedirectContentError.Unwrap` 等通过接口或 `encoding/json` 间接调用的方法。

## 完成标准

`gofmt`、`go fix --diff ./...`、`go build ./...`、`go vet ./...`、`go test -count=1 ./...` 全部通过。
