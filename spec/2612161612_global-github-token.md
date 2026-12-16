# 全局 GitHub Token 兜底配置

## 目标

在设置中心增加全局 GitHub Token 配置项：订阅未单独填写 Token 时，查询自动使用全局 Token；订阅仍可单独填写 Token 覆盖全局值，避免添加订阅时每次重复输入。

## 方案要点

- `config.Config` 增加 `GitHubToken string`（JSON `github_token,omitempty`），随现有配置 JSON 持久化到 SQLite，旧数据库缺省为空，无需迁移。
- `ui.Controller` 增加 `GitHubToken() string` 与 `SetGitHubToken(string) error`；`app.App` 实现：去除首尾空白后保存配置并重启 watcher 使新配置生效。
- `app.App.buildTasks` 构造订阅源选项时优先使用订阅自身 `Token`，为空则回退到 `cfg.GitHubToken`；两者都为空则不传 token。
- 设置中心新增「GitHub」配置卡片：密码输入框 + 保存按钮，Enter 或点击保存生效，显示当前是否已配置全局 Token；留空保存可清除。
- 添加/编辑订阅表单的 Token 字段保留用于可选覆盖，占位提示改为说明留空时使用全局 Token；新增订阅默认留空。
- 规格文档随提交一并提交，不 push。

## 完成标准

- 设置中心可保存/清除全局 GitHub Token，持久化到 SQLite 且在重启 watcher 后生效。
- 未单独设置 Token 的 GitHub 订阅查询时携带全局 Token；单独设置的 Token 优先于全局值。
- 添加订阅时不填写 Token 也能正常保存并依赖全局配置。
- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 通过；运行无崩溃。
- 本地提交，不 push。
