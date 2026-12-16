# 单图标侧边栏与我的订阅左右分栏

## 目标

参考 FluxDown 的布局，做两处界面改版：

- 侧边栏改为窄条单图标形式，鼠标悬停显示 tooltip，设置图标放到底部。
- 「我的订阅」页面改为左侧订阅列表 + 右侧选中订阅的发布数据列表；添加/编辑订阅改用弹窗（`ui.Dialog`），不再在页面内展开表单。

## 已确认事实

- mygo `ui.Dialog(open, func(panel))` 提供模态弹窗、遮罩、Esc/点击外部关闭，面板自带主题样式（背景/边框/圆角/阴影/内边距）。
- mygo `Element.Tooltip(text)` + `TooltipPlacement(ui.Placement{Side: ui.SideRight, ...})` 可在悬停时显示提示。
- 现有 `domain.FeedState` 只保存 `SeenIDs`、校验器和 `LastVersion`，没有发布条目详情；右侧数据列表需要持久化每次抓取到的发布数据。
- `watcher.commit` 已拿到每个订阅过滤后的 `o.stable` 发布列表；`storage` 是单文件 SQLite（`feed_state` 表）。

## 方案要点

### 后端数据

- `domain.FeedState` 增加 `Releases []Release`（存最新一批发布，限量 50 条，去掉 `ContentHTML` 控制体积）；新增 `domain.FeedSnapshot{LastChecked, LastVersion, Releases}` 供 UI 读取。
- `watcher.commit` 在非 304 成功抓取后写入 `o.stable` 的紧凑副本（按时间倒序或源顺序，限量）；304 保留旧列表。
- `watcher.Options` 增加 `OnCycle func()`，在 `RunOnce` 结束时触发，供 app 通知 UI 刷新。
- `storage` 的 `feed_state` 表增加 `releases TEXT` 列，旧库通过 `PRAGMA table_info` 检查后 `ALTER TABLE` 补齐；Save/Load 序列化/反序列化该字段。
- `app.App` 实现 `FeedSnapshot(name)` 与 `OnUpdate(fn)`（Controller 接口新增），每次 watcher 周期结束后通知 UI。

### 侧边栏

- 宽度收窄为约 56px，顶部保留应用图标；中间只放「我的订阅」「订阅中心」图标，底部放「设置中心」图标。
- 每个图标是 40×40 可点击方块，悬停背景 `SurfaceHover`，选中背景 `Selection` 且图标用正文色；`.Tooltip(label)` 悬停提示，方位右侧。
- 未选中图标用 `TextMuted`。

### 我的订阅页

- 外层左右分栏，占满页面高度。
- 左侧约 248px：标题「我的订阅」+ 添加/立即检查两个图标按钮；下方可滚动订阅列表，每项显示名称、类型与地址，选中项高亮。
- 右侧：未选中时显示空状态；选中后显示订阅名称、类型徽章、地址、启用开关、编辑/删除图标按钮、最近检查时间，以及发布数据列表。
- 发布数据每行显示标题、版本徽章（与标题不同时）、发布时间、摘要（如有）与打开链接图标；点击整行打开 URL；空列表显示提示与「立即检查」按钮。
- 选中项/发布数据通过信号驱动；收到 `OnUpdate` 时通过捕获的 `ui.Context.Post` 回到主线程刷新。
- 添加/编辑订阅使用 `ui.Dialog(formOpen, ...)` 承载现有表单字段与校验，保存成功后刷新列表并选中该订阅；取消/关闭弹窗由 `formOpen.Set(false)` 处理。

## 完成标准

- 侧边栏只显示图标，悬停显示页面名称 tooltip，三页可切换。
- 我的订阅页左列表右数据列表；添加订阅以弹窗形式出现，可保存/取消；编辑、删除、启停、立即检查仍可用。
- 成功抓取后重启或切换订阅可看到发布数据；旧数据库自动补列不报错。
- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 通过；运行无崩溃。
- 按功能点本地提交，不 push。
