# 设置中心增加关于信息

## 目标

在设置中心增加「关于」卡片，信息结构参考 NetOw 关于页：项目主页、当前版本、更新渠道、检查更新，并提供前往主页与前往反馈入口。

## 方案要点

- 项目信息：项目主页 `https://github.com/zsyo/feedwatch-desktop`；点击「前往主页」用系统浏览器打开主页，点击「前往反馈」打开 `https://github.com/zsyo/feedwatch-desktop/issues/new`。
- 当前版本：`ui.AppVersion` 默认 `dev`（可用 `-ldflags "-X feedwatch/internal/ui.AppVersion=..."` 注入）；关于页显示「FeedWatch 正在运行的版本号」及版本值。当前尚未发版，不伪造版本号。
- 更新渠道：`config.Config` 增加 `Update UpdateConfig`（`update.channel`：`stable` 默认 / `prerelease`），新增 `config.NormalizeUpdateChannel` 校验；`ui.Controller` 增加 `SetUpdateChannel(string) error`，`app.App` 保存配置。关于页用 `ui.Segmented` 显示「预览版 / 正式版」（默认正式版），切换即保存并提示错误。
- 检查更新：`ui.Controller` 增加 `CheckUpdate(channel string, done func(string, error))`；`app.App` 在后台请求 GitHub Releases API（`/repos/zsyo/feedwatch-desktop/releases?per_page=20`），复用代理/GitHub Token/超时配置与 `buildHTTPClient`，按渠道过滤草稿与预发布（正式版仅非预发布；预览版包含预发布），返回最新版本标签或「暂无可用版本」，结果通过回调交回 UI 线程更新状态文本；网络/HTTP 错误显示失败原因。
- 关于卡片放在设置中心其他卡片之后，行布局为左侧标题/说明、右侧操作或值；检查更新时在按钮左侧显示状态文本。

## 完成标准

- 设置中心出现关于卡片，可打开项目主页与新建 issue 页面。
- 当前版本显示默认 `dev`（或注入的版本），更新渠道切换持久化到 SQLite。
- 检查更新按钮可异步查询，无 Release 时显示「暂无可用版本」，失败时显示错误信息。
- `go fix --diff ./...` 无输出，`go vet ./...`、`go build ./...`、`go test ./...` 通过；运行无崩溃。
- 本地提交，不 push。
