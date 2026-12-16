# 归档 Bootstrap Icons 字体以便后续使用

## 目标

用户在项目根目录放了 `bootstrap-icons.ttf`，要求处理并放到合适位置，供后续在界面中使用图标字体。本次只做资源归档与代码层可调用准备，不在界面里实际替换任何图标（那是后续功能点）。

## 已确认事实

- 文件是合法 TrueType（14 张表、2079 个字形），可被 `golang.org/x/image/font/sfnt` 解析，也可被 mygo 加载。
- 字体 family 名为 `bootstrap-icons`（name ID 1/4/6 一致）。
- 图标字形位于私用区 U+F101–U+F8FF；post 表带官方图标名（如 `alarm-fill` = U+F101）。
- mygo v1.0.0-beta.13 提供 `ui.RegisterFont(data []byte, family string) error`（`ui/window.go`），接受 TrueType/OpenType；文本侧用 `s.Font(family)` 选择，图标按 rune（如 `'\uF101'`）书写。

## 方案要点

- 字体文件从项目根移入 `internal/assets/fonts/bootstrap-icons.ttf`，与已有图标资源同处一个包。
- 在 `internal/assets` 包新增 `font.go`：用 `//go:embed` 内嵌 TTF，暴露
  - 常量 `IconFontFamily = "bootstrap-icons"`，
  - `IconFont() []byte` 返回字体字节，
  - `RegisterIconFont() error` 封装 `ui.RegisterFont(IconFont(), IconFontFamily)`。
- 图标字体不是 macOS 模板图标那类资源；注册一次即可全局按 family 使用。
- 不修改 `main.go` / UI 代码：本次只提供能力，不改变现有界面。

## 完成标准

- 字体文件脱离项目根，纳入 `internal/assets/fonts/`，运行时靠内嵌、不读外部文件，不写 `%APPDATA%`。
- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 全通过。
- 本地一个 `feat(assets)` 提交，不 push。

## 后续使用方式（本次不实施）

启动时调用一次 `assets.RegisterIconFont()`，随后文本用 `s.Font(assets.IconFontFamily)` 指定字体、内容写对应码位 rune（如 `'\uF101'` 显示 `alarm-fill`）。码位可从字体 post 表或 Bootstrap Icons 官方映射查得。
