# 订阅中心内置源支持多订阅方式

## 目标

内置订阅目录当前每个预设只有一个 GitHub 的 `releases.atom` 地址，用户只能以 Atom 方式订阅，且数据模型无法在后期维护时添加 Gitee、GitCode、CNB 等平台源。需要让预设支持多种订阅方式（`type` + `url`），当前内置预设同时提供 `github` 与 `atom` 两种方式供订阅时选择，并可直接通过数据维护增加 `gitcode`、`gitee`、`cnb.cool` 源。

## 方案要点

- `internal/catalog`：
  - 新增 `Source{Type, URL}` 与 `Preset.Sources []Source`；类别文件中的预设新增 `sources` 数组字段。
  - `Load` 校验每条来源（类型需为 `atom` 或 `config.IsReleasesSource` 支持的类型，URL 必填），相同 `type+url` 去重；预设数据由 `//go:embed presets/*.json` 编入二进制，不存在外部或远程目录，不保留顶层 `url` 字段与旧格式兼容逻辑（旧版本应用使用自身内置的数据，不受影响）。
- `internal/catalog/presets/*.json`：移除原有顶层 `url`，仅通过 `sources` 提供订阅方式：`github` 方式的地址为 `owner/repo`，`atom` 方式为原来的 `releases.atom` 地址；后续维护可直接追加 `gitee`、`gitcode`、`cnb.cool` 方式。
- `internal/ui/catalog.go`：
  - 订阅按钮按 `Preset.Sources` 逐个展示（`订阅 GitHub`、`订阅 Atom`），点击后以对应的 `Type`/`URL` 调用 `UpsertRepo`（发布范围默认全部）；已订阅状态按 `(Type, URL)` 逐方式判断，已订阅方式显示 `类型 · 已订阅`。
  - 卡片展示的地址取首个来源的 URL，搜索匹配扩展为同时匹配各来源的类型与地址。
- `resources/locales/zh-Hans.json` / `en.json`：新增 `catalogSubscribeSource`（`订阅 {type}` / `Subscribe to {type}`）并重新生成 `catalog_gen.go`。
- 新增 `internal/catalog/catalog_test.go` 校验内置数据：加载成功、每个预设至少一条来源、类型合法、键唯一、来源地址格式正确且展示 URL 非空。

## 完成标准

- 订阅中心每个内置条目显示 GitHub 与 Atom 两种订阅按钮，可分别订阅并正确显示各自已订阅状态。
- 后续在预设 `sources` 中加入 `{"type":"gitcode","url":"owner/repo"}`、`gitee`、`cnb.cool` 等方式即可在界面显示并订阅，无需改动 UI 代码。
- 预设数据仅使用 `sources` 字段，不再保留顶层 `url`。
- `gofmt`、`go fix --diff ./...` 无输出；`go build ./...`、`go vet ./...`、`go test -count=1 ./...` 通过；`go tool mygo i18n check` 通过。
