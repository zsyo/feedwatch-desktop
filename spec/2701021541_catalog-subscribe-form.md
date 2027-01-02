# 订阅中心统一订阅弹窗

## 目标

订阅中心不再为每种来源各显示一个订阅按钮，而是每个预设只显示一个订阅按钮；点击后弹出与「添加订阅」风格一致的弹窗，预填预设信息并允许修改名称、选择来源类型、配置通知方式、间隔、分组、发布范围与过滤规则等。单源与多源预设统一使用该弹窗。

## 方案要点

- `internal/ui/catalog.go`：
  - 每个预设右侧只显示一个入口：未订阅时为 `订阅` 按钮，已订阅时显示可点击的 `✓ 已订阅`（点击打开同一弹窗以修改或切换来源）。
  - 新增 `catalogSourceTypes`（按声明顺序去重返回预设支持的来源类型）、`catalogSourceURL`（按类型取预设来源地址）、`findCatalogSubscription`（按 `type+url` 查找已订阅条目，GitHub 地址忽略大小写）。
  - `catalogView` 不再直接调用 `UpsertRepo`，改为接收 `openSubscribe(preset)` 回调。
- `internal/ui/repo.go`：`repoForm` 增加 `catalogPreset` 信号参数，在订阅中心弹窗模式下：
  - 类型下拉选项限制为预设支持的来源类型，切换类型时把只读地址同步为该类型对应来源的地址。
  - 地址输入框改为只读（`ReadOnly(true)`），隐藏地址说明、自动发现按钮与发现结果。
  - 其余字段（名称、通知方式、间隔、分组、发布范围、token、过滤规则与测试）保持与添加订阅窗口一致。
- `internal/ui/window.go`：
  - 新增 `catalogPreset *catalog.Preset` 信号；`openCatalogForm` 打开弹窗时若预设已有来源被订阅，则回填该订阅（`formEdit` 设为现有名称，保存走 `UpdateRepo`），否则预填预设名称 `p.Name`、首个来源类型与地址，其余为默认值（发布范围全部）。
  - 普通添加/编辑入口重置 `catalogPreset` 为 `nil`。
  - `saveForm` 在订阅中心模式下从 `catalogSourceURL(preset, type)` 取地址；保存成功后刷新列表并提示 `已订阅 {name}`。
  - 表单校验在订阅中心模式下跳过地址必填检查（地址由预设来源提供）。
- `resources/locales/zh-Hans.json` / `en.json`：移除不再使用的 `catalogSubscribeSource`，重新生成 `catalog_gen.go`。
- 新增 `internal/ui/catalog_test.go`：测试 `catalogSourceTypes`、`catalogSourceURL`、`findCatalogSubscription`。

## 完成标准

- 所有内置预设（含单源与多源）只显示一个订阅按钮；点击弹出表单弹窗，名称、类型、只读地址、通知方式、间隔、分组、发布范围与过滤字段样式与添加订阅窗口一致，无自动发现按钮。
- 类型下拉仅包含该预设支持的来源类型，切换后地址只读展示对应来源地址。
- 新订阅保存为对应类型与 `owner/repo` 或 feed 地址；已订阅预设再次点击时回填现有订阅并保存为更新。
- `gofmt`、`go fix --diff ./...` 无输出；`go build ./...`、`go vet ./...`、`go test -count=1 ./...`、`go tool mygo i18n check` 通过。
