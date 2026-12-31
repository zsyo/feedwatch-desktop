# 添加订阅时自动发现 RSS/Atom 地址

## 目标

在添加或编辑订阅时粘贴项目主页或普通 URL，自动探测可用的订阅地址，减少手动寻找 releases.atom 的成本。

## 方案要点

- `internal/domain/model.go`：新增 `FeedCandidate`（类型、地址、标题）。
- `internal/discover/discover.go`：新增自动发现逻辑：
  - `owner/repo`、`github.com/owner/repo` 及仓库页面直接识别为 GitHub 订阅；GitHub 的 `releases.atom`、`tags.atom`、`commits.atom` 地址识别为 Atom 订阅。
  - 直接是 Atom/RSS 响应的 URL 返回自身候选与 feed 标题。
  - HTML 页面解析 `<link rel="alternate">` 中的 feed 类型链接，解析相对地址并最多返回 8 个候选。
  - 页面未声明 feed 时依次探测同级与站点根目录的常见路径：`feed`、`feed.xml`、`index.xml`、`atom.xml`、`rss.xml`。
- `internal/app/discover.go`：实现 `App.DiscoverFeed`，复用配置的代理、超时与 User-Agent。
- `internal/ui`：订阅表单地址字段增加「自动发现」按钮与状态提示；地址输入框失焦时自动探测；单一候选直接填入类型、地址和空名称，多候选列出按钮供选择；修改地址或类型时清除旧结果。`Controller` 增加 `DiscoverFeed`。

## 完成标准

- 粘贴 GitHub 仓库主页或 `owner/repo` 可直接识别为 GitHub 订阅；粘贴 `releases.atom` 或普通站点地址可发现 Atom 地址。
- 页面多个 feed 时用户可选择；未发现或探测失败有明确提示，不阻止手动填写。
- 自动发现复用代理与超时设置，不记录含敏感参数的输入地址。
- 编译、`go fix --diff ./...` 与现有测试通过。
