# Gitee/GitCode/CNB JSON releases 源

## 问题

目前订阅源只有 GitHub（REST）和 Atom 两种类型。Gitee、GitCode、CNB 都提供 JSON 形式的仓库 releases 接口，但没有可直接订阅的 Atom 发布 feed（Gitee 的 `releases.atom` 返回 404），用户无法订阅这些平台上的版本发布。

## 方案要点

- 新增 `internal/source/forge` 包，实现 Gitee、GitCode、CNB 三个独立的 `source.Source` 类型（`gitee`、`gitcode`、`cnb.cool`），不设通用 JSON 类型，避免用户把不支持的地址写入同一类型；每个类型只接受 `owner/repo` 或本站点仓库 URL（host 必须与类型匹配），共用 JSON 解析、条件请求、重试、release scope 与正文转换逻辑，平台差异集中在 API 地址、查询参数、认证方式与发布页 URL：
  - Gitee：`GET https://gitee.com/api/v5/repos/{owner}/{repo}/releases?direction=desc&per_page=30&page=1`，token 以 `access_token` 查询参数传递，发布页 `https://gitee.com/{owner}/{repo}/releases/tag/{tag}`。
  - GitCode：`GET https://api.gitcode.com/api/v5/repos/{owner}/{repo}/releases?per_page=30&page=1`，响应没有 `id`，使用 tag 作为稳定 ID，发布页 `https://gitcode.com/{owner}/{repo}/releases/tag/{tag}`。
  - CNB：`GET https://cnb.cool/{owner}/{repo}/-/releases?page=1&page_size=30`（`Accept: application/json`），owner 可包含点号（如 `dbxio.com`），发布页 `https://cnb.cool/{owner}/{repo}/-/-/releases/{tag}`。
  - JSON 字段兼容数字/字符串 `id`、`tag_name`、`name`、`body`、`prerelease`、`draft`、`created_at`、`published_at`、`updated_at`；草稿跳过，按 `prerelease` 与 `release_scope` 过滤，按有效时间倒序，ID 带平台前缀。
- `internal/config`：`Validate` 接受新类型；新增 `IsReleasesSource` 统一判定结构化发布源，`EffectiveReleaseScope` 对其默认 stable。
- `internal/app/app.go`：注册三个源工厂；结构化发布源传递 `release_scope` 并使用 `TrustSourceStability` 过滤；全局 GitHub Token 只回退给 GitHub 源。
- `internal/ui`：类型下拉增加 `gitee`/`gitcode`/`cnb.cool`，类型标签、图标、URL 输入框与说明、scope/过滤规则区块按 `IsReleasesSource` 适配；token 输入框仅 GitHub 显示。
- `internal/domain`：`FeedCandidate` 类型注释补充新类型。

## 完成标准

- 订阅 `owner/repo` 或对应仓库页 URL 时能拉取并解析三平台的 releases，稳定版/预发布 scope 与过滤行为与 GitHub 源一致。
- `gofmt`、`go fix --diff ./...` 无输出；`go build ./...`、`go vet ./...`、`go test -count=1 ./...` 通过。
