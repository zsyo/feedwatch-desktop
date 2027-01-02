# 自动发现支持 GitLab 与 Gitee/GitCode/CNB

## 问题

自动发现目前只对 GitHub 仓库和 Gitea/Forgejo 发布 feed 有专用规则。GitLab 项目页虽然有 `/-/releases.atom` 发布 feed，但没有被探测；Gitee、GitCode、CNB 的仓库地址没有对应候选，用户需要手工选择类型并填写 `owner/repo`。

## 方案要点

- `internal/discover/discover.go`：
  - 新增 `forgeCandidate`：识别 `gitee.com`、`gitcode.com`、`cnb.cool` 的仓库/发布页 URL（含无协议前缀与额外子路径，如 `/releases/tag/...`、`/-/releases`），无需网络直接返回对应源类型候选（`gitee`、`gitcode`、`cnb.cool`），地址为 `owner/repo`。
  - `fetch` 页面后若 `isGitLabPage`（host 含 `gitlab` 或页面前 64KB 含 `gitlab` 特征）命中，新增 `probeGitLabReleases`：截取第一个 `/-/` 之前的项目根路径（支持嵌套 namespace，如 `/group/sub/proj`），探测 `<项目根>/-/releases.atom`，通过 `looksLikeFeed` 校验后返回 Atom 候选；无发布 feed 时回退原有的页面 `<link>` 与常见路径探测。
  - 更新包注释与方法顺序说明。
- `internal/discover/discover_test.go`：新增 `TestForgeCandidate`（三类平台 URL 识别与排除其他站点）、`TestDiscoverGitLabReleases`（嵌套 group 与 `/-/tree/main` 子路径）、`TestDiscoverGitLabCustomHostByContent`（自建域名按页面内容识别）。

## 完成标准

- 粘贴 Gitee/GitCode/CNB 仓库 URL 时自动发现返回对应源类型和 `owner/repo`；粘贴 GitLab 项目 URL 时返回 `/-/releases.atom` 候选。
- 既有 GitHub、Gitea/Forgejo、HTML link 与常见路径发现行为不变。
- `gofmt`、`go fix --diff ./...` 无输出；`go build ./...`、`go vet ./...`、`go test -count=1 ./...` 通过。
