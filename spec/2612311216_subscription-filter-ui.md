# 订阅过滤规则编辑与正则测试

## 目标

在 GitHub 订阅的添加/编辑表单中暴露现有的过滤规则（包含正则、排除正则、版本正则），提供基于 Go regexp 的规则测试，并修复编辑订阅时清空已有过滤规则的问题。

## 方案要点

- `internal/config`：`FilterConfig.Validate` 校验正则合法性，`Config.Validate` 对每个订阅调用；`App.UpsertRepo` 保存前校验。
- `internal/filter`：复用 `Keep` 的判定流程新增 `Test(r Rules, title string) (TestResult, error)`，返回是否保留、原因、解析版本与版本正则是否命中。
- `internal/ui`：表单增加三个过滤字段与测试标题/结果区（仅 GitHub 显示）；编辑时回填，保存时保留旧 `Filter` 中未展示的字段；非法正则在表单校验中拦截并提示。
- 说明文字提示使用 Go 正则（RE2，不支持环视与反向引用）。

## 完成标准

- 新增/编辑订阅可设置过滤规则；只改其他字段不会丢失过滤规则。
- 非法正则在保存前提示错误，不写入配置。
- 输入测试标题可看到解析版本与保留/忽略原因。
- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 通过。
