# 侧边栏多页面改版与订阅中心

## 目标

现有单页窗口过于简陋。改版为左侧固定侧边栏 + 右侧内容区，三个页面：「我的订阅」「订阅中心」「设置中心」，并使用 Bootstrap Icons 图标字体显示图标。

## 已确认事实

- mygo v1.0.0-beta.13 提供 `ui.RegisterFont(data, family)` / `s.Font(family)`；字体 TTF 已内嵌在 `internal/assets`（family = `bootstrap-icons`）。
- 字体是图标字体：字形在私用区，须用 `s.Font(assets.IconFontFamily)` + 对应 rune 显示，且要注册后（WhenReady 内、建窗口前）才生效。图标 rune 常量集中在 UI 层。
- `ui.Sidebar` 的 `SidebarItem(id, icon *SVG, label)` 图标只吃 SVG，不吃字体 rune；因此侧边栏图标不用内置 Sidebar，改为自绘可点击行（Row + Text 字体字形）以承载 Bootstrap 图标。
- 参考项目 `/g/code/go/feedwatch` 的订阅中心是只读预设目录：分类卡片、关键字/分类筛选、一键订阅。预设数据是其 `presets/*.json`（manifest + 4 个分类，共 22 条，全部是 `releases.atom`）。
- 单租户桌面端不需要管理/审核/导入导出/远程同步；数据只从内嵌预设源文件读取，更新靠替换 JSON。

## 方案要点

- 新增 `internal/catalog`：用 `//go:embed` 内嵌从参考项目复制的 `presets/*.json`，定义精简数据结构（category、preset 的 key/name/url/description/homepage），提供 `Load()` 解析。保留 `preset_key` 作为稳定订阅名。
- 注销逻辑放 UI 层：`ui.Controller` 增 `Subscribed(url string) bool`（按 URL 判断是否已在 Repos）。`app.App` 实现它。订阅动作复用现有 `UpsertRepo`，把预设转成 `RepoConfig{Name: preset_key, Type: atom, URL, Enabled:true, Filter.StableOnly:true}`。
- `window.go` 重构为三页：
  - 「我的订阅」：现有仓库列表 + 内联增删改表单，搬到独立构建函数。
  - 「订阅中心」：只读预设，按分类分组卡片；关键字搜索、分类筛选；每条显示名称/简介/主页/URL，按钮在「订阅」与「已订阅」间切换。
  - 「设置中心」：现有主题、检查间隔设置。
  - 侧边栏自绘：选中项高亮，图标用字体 rune + `s.Font`，点击切换 signal，内容区用 `ui.Show` 按 signal 显示对应页。
- `main.go`：`WhenReady` 开头调用一次 `assets.RegisterIconFont()`，失败仅记日志不致命。
- 预设订阅的 atom URL 能被现有 `internal/source/atom` 处理，无需改后端。

## 完成标准

- 三页可切换，图标为 Bootstrap 图标字形而非方框/万 SLOT 字符。
- 订阅中心只读展示 22 条预设，可搜索/筛选，一键订阅写入 Repos 并显示「已订阅」。
- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 通过。
- 运行无启动错误，不写 `%APPDATA%`。
- 按功能点本地提交，不 push。
