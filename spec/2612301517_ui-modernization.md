# 界面现代化重构与自绘标题栏

## 目标

消除当前界面偏原始、层级扁平的观感，参考 `echoVic/cleanzo`（中性基底、统一半透明侧栏、inset 分组列表、单一强调色、语义化红/琥珀）和 `echoVic/clipnest`（紫色强调色、圆角卡片分组、SVG 线性图标、自定义主题）的视觉语言，重构 FeedWatch 主窗口，并将系统标题栏改为与界面风格统一的自绘标题栏。

## 方案要点

- 保留 `Vibrancy: mygo.VibrancySidebar` 与 `StateKey: "main"`；窗口选项新增 `TitleBarStyle: mygo.TitleBarHidden`、`HideWindowButtons: true`、`AutoHideMenuBar: true`。Kero 使用同样的组合且不触发 NVIDIA 卡顿。
- 新增 `internal/ui/theme.go`：
  - 自定义明暗主题，强调色采用参考项目验证过的紫色系（亮 `#7864da`、暗 `#b0a0ef`，配 `AccentHover` / `AccentPressed`），保留 `InactiveAccent` 清空与 `Inverse` 设置。
  - 统一设计 token：页面底、半透明侧栏、卡片表面、细分隔线、圆角、阴影、徽章、按钮、设置行、输入框宽度。
  - 按 mygo Vibrancy 指南让根背景透明，使侧栏透出系统材质，内容区保持不透明卡片层次。
- 新增 `internal/ui/svg.go`：线性 SVG 图标集（窗口最小化/最大化/还原/关闭、导航、操作），与参考项目风格一致，不依赖现有 icon font 的语义色限制。
- 新增 `internal/ui/titlebar.go`：44px 顶部标题栏，`DragWindow()` 支持拖动与双击最大化；左侧品牌图标与当前页面标题，右侧自绘窗口按钮调用 `win.Minimize()` / `Maximize()` / `Unmaximize()` / `Close()`，最大化按钮调用 `Element.MaximizeButton()` 保留 Win11 snap layouts，关闭按钮 hover 显示危险色。
- 布局重构：顶部自绘标题栏 + 约 200px 宽侧栏（品牌区、带文字的圆角胶囊导航、底部状态/操作）+ 内容区。
  - 订阅页：搜索与排序工具栏、卡片化订阅列表与详情头部、未读高亮与错误/新徽章、发布行卡片与空态引导。
  - 设置页 / 关于卡片：分组卡片、图标标题与行间分隔，统一控件宽度与圆角。
  - 订阅中心与对话框：沿用同一套卡片、按钮和圆角样式。
- 所有业务行为、信号、Controller 接口、存储与安装器逻辑保持不变，仅调整视觉布局与窗口选项。

## 实施与提交节奏

1. 设计系统、SVG 图标与自绘标题栏，接入窗口选项与根布局。
2. 重构侧栏与订阅页视觉。
3. 统一设置页、订阅中心与对话框样式。

## 完成标准

- 自绘标题栏的拖动、双击最大化、最小化/最大化/还原/关闭按钮及 Win11 snap layouts 均正常。
- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 通过。
- 用户构建验证：整体视觉现代化、明暗主题一致、NVIDIA 卡顿规避仍有效、窗口状态恢复仍正常。
