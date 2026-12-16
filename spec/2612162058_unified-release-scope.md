# 统一订阅发布范围设置

## 目标

- 添加订阅和编辑已有订阅时，表单都显示统一的「发布范围」三项下拉框：仅稳定版、仅预发布、全部。
- GitHub 订阅继续使用 GitHub API 的预发布标记过滤；Atom 订阅按发布标题的版本与预发布标识应用相同三项范围。
- 兼容已有订阅配置：旧的 Atom「仅稳定版」开关继续映射为稳定版或全部，GitHub 未填写发布范围时默认稳定版。

## 方案要点

- `config` 增加发布范围常量、规范化与 `RepoConfig.EffectiveReleaseScope()`；保存的 `release_scope` 对 GitHub 和 Atom 都生效，旧 Atom 配置在范围为空时按 `filter.stable_only` 推导（开启为 stable，关闭为 all）。
- `filter.Rules` 增加 `PrereleaseOnly`，用于仅预发布过滤；通过标题中的版本号与预发布标记识别预发布条目，避免把无版本号的普通标题当成预发布，并继续保留自定义 include/exclude 规则。
- `app.buildTasks` 对 Atom 订阅按发布范围生成过滤规则（stable -> StableOnly，prerelease -> PrereleaseOnly，all -> 不过滤）；GitHub 订阅仍由源按 `release_scope` 过滤。
- 表单 `repoForm` 始终渲染发布范围下拉框，Token 仅对 GitHub 类型显示；保存时两种类型都写入 `release_scope`，Atom 同步写入 `filter.stable_only` 以保持兼容。
- 订阅中心预设显式设置稳定版发布范围；README 同步说明统一后的行为。
- 更新订阅时若类型、地址、Token、发布范围或过滤规则发生变化，清除该订阅的 HTTP 校验缓存，确保下一轮轮询按新配置完整拉取并刷新列表。

## 完成标准

- 添加与编辑 GitHub、Atom 订阅时都显示「发布范围」三选项，选中项与已保存配置一致。
- Atom 订阅的仅稳定版、仅预发布、全部三种范围均可生效，预发布条目能显示且稳定版不会混入仅预发布范围。
- 切换发布范围后下一轮轮询即按新范围刷新列表，不会被旧的 ETag/304 缓存阻塞。
- 旧 Atom 配置（仅 StableOnly 开关）和旧 GitHub 配置（空发布范围）编辑时显示正确默认值并可正常保存。
- `go fix --diff ./...` 无输出，`go vet ./...`、`go build ./...`、`go test ./...` 通过。
