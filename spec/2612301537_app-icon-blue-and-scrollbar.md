# 应用图标、蓝色强调色与滚动条观感优化

## 目标

- 标题栏与侧栏品牌区改用程序已有的应用图标 `assets.WindowIcon()`。
- 强调色改为匹配应用图标主色调的蓝色。
- 改善滚动条叠加在列表内容上方、显得粗重突兀的问题。

## 方案要点

- 在 `newMainView` 里通过 `ui.DecodeBitmap(assets.WindowIcon())` 解码一次应用图标，传入 `customTitleBar` 与侧栏品牌区，用 `ui.Image(appIcon).Style(s.Size(...))` 显示；品牌区不再使用 RSS 线性图标。
- `appThemes()` 改为蓝色强调色：亮色 `#2563EB`（hover `#3B82F6`、pressed `#1D4ED8`），暗色 `#8AB6FF`（hover `#A3C8FF`、pressed `#5C9AFF`），与图标主蓝及 mygo 默认蓝色 Selection 协调；Selection 调淡（亮 `RGBA(37, 99, 235, 0.12)`、暗 `RGBA(96, 165, 250, 0.16)`）以配合卡片选中态。
- 在两套主题中设置 `ScrollbarStyle`：`TrackWidth 10`、`ThumbWidth 5`、圆角、半透明中性滑块，hover 加深、拖动为蓝色；比默认更细更轻。
- 给订阅列表与发布列表的 `ScrollView` 设置 `ScrollbarInsets` 并把内容列右侧留出滚动条空间，让滑块落在留白中而不是压住列表项文字或卡片边框；设置页与订阅中心的滚动视图设置适当 insets。

## 完成标准

- 标题栏与侧栏品牌区显示应用图标，所有强调色与选中态为蓝色系。
- 滚动列表不再出现滑块压住内容的情况，滑块更细更柔和。
- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 通过。
