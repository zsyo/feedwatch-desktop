# 自动发现支持 Gitea/Forgejo 发布 feed

## 问题

Gitea/Forgejo 实例（如 `https://git.example.com/owner/repo`）的仓库页面按 `Accept` 内容协商返回仓库动态 Atom（提交记录）；自动发现的 `fetch` 将 `application/atom+xml` 放在首位，`looksLikeFeed` 命中内容类型后直接把不带后缀的仓库页 URL 作为候选回填，导致订阅抓到的是 `/commit/*` 活动而不是版本发布。

## 方案要点

- `internal/discover/discover.go`：
  - `fetch` 的 `Accept` 改为优先 `text/html,application/xhtml+xml`，atom/rss/xml 降权，使内容协商型站点返回 HTML 页面。
  - 新增 `isGiteaPage`（检查页面前 64KB 是否含 `gitea` / `forgejo` 特征）、`repoPageURL`（两段路径 `/owner/repo` 的仓库页 URL，排除 `.atom/.rss/.xml/.json` 结尾）与 `probeFeed`（GET 并以 `looksLikeFeed` 校验）。
  - 解析页面时若为 Gitea/Forgejo 仓库页，优先探测 `/<owner>/<repo>/releases.atom` 并作为唯一候选返回；不存在时回退页面 `<link rel="alternate">` 提供的带 `.atom` 后缀的地址。
- `internal/discover/discover_test.go`：新增 `TestDiscoverGiteaReleases`（模拟内容协商，期望得到 `releases.atom`）与 `TestDiscoverGiteaWithoutReleasesFallsBackToAtomLink`（无 releases feed 时回退 `.atom` 链接）。

## 完成标准

- 对 Gitea/Forgejo 仓库页自动发现返回带 `.atom` 的发布 feed 地址；直接粘贴 feed 地址、GitHub 识别与常见路径探测行为不变。
- `gofmt`、`go fix --diff ./...` 无输出；`go build ./...`、`go vet ./...`、`go test -count=1 ./internal/discover/ ./internal/ui/` 通过。
