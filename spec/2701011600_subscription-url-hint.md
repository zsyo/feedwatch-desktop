# 缩短订阅表单地址占位文本并增加类型说明行

## 目标

添加/编辑订阅对话框里，Atom 类型的地址输入框占位文本过长被截断；缩短占位并补充说明，保证中英文都能完整显示格式提示。

## 方案要点

- `resources/locales/zh-Hans.json`：`formURLGitHubPlaceholder` 改为 `owner/repo 或仓库链接`，`formURLAtomPlaceholder` 改为 `https://example.com/feed.atom`；新增 `formURLGitHubNote`（支持 owner/repo 或完整仓库地址；自动发现可粘贴项目主页）与 `formURLAtomNote`（支持 releases.atom 地址或站点地址，可点击自动发现探测）。
- `resources/locales/en.json`：同步改为 `owner/repo or repo URL`、`https://example.com/feed.atom`，新增对应英文说明 `formURLGitHubNote`、`formURLAtomNote`。
- `internal/ui/repo.go`：在 URL 输入框下方、「自动发现」按钮行上方新增一行 11px 弱化说明文本，按当前类型（github / atom）响应式切换对应说明键。
- 执行 `go tool mygo generate` 重新生成 `resources/locales/catalog_gen.go`。

## 完成标准

- 中英文下 Atom 与 GitHub 占位文本均完整显示，说明行随类型切换。
- `go tool mygo i18n check` 通过；`gofmt`、`go fix --diff ./...` 无输出；`go build ./...`、`go vet ./...`、`go test -count=1 ./internal/ui/` 通过。
