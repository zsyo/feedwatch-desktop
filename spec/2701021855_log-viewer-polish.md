# 日志查看窗口：划选复制、斑马纹与双击复制 JSON

## 目标

1. 日志文本支持鼠标划选，并可通过 Ctrl+C 或右键菜单复制。
2. 日志行采用斑马纹区分相邻行。
3. 双击日志行复制该行为三个 key 的 JSON（`time`、`level`、`message`）。

## 方案要点

- `internal/ui/log_window.go`：
  - 可见行 memo 改为返回 `logRow{entry, index}`，`index` 为可见行序号；过滤或级别变化后仍按相邻可见行交替。
  - 日志列表内层 `ui.Column()` 启用 `.Selectable()` 与 `.CopyData(...)`，使全部行的文本共享一个选区；`logCopyText`/`joinLogSelection` 将同一行的 `time`/`level`/`message` 以空格连接、不同行以换行连接，避免默认按文本元素逐个换行。
  - 每行记录三个文本元素的 `Element.ID()` 到行 `seq` 的映射供复制时分组；行销毁时通过 `ui.OnCleanup` 清理映射，避免随日志轮转无限增长。
  - 偶数索引行无背景，奇数索引行使用与发布说明弹窗一致的淡色背景（浅色/深色主题分别适配）加圆角。
  - 行容器使用 `ui.ObserveInput` 监听 `InputPointerDown`（主键、`Clicks == 2`），触发时通过捕获的窗口上下文 `WriteClipboard` 写入 `logCopyJSON(e)`。不使用 `OnClick`/`OnPointer`，因为它们会把行标记为可点击控件，导致 `Selectable` 容器跳过该行文本，破坏划选。
  - `logCopyJSON` 输出 `{"time":..., "level":..., "message":...}`；非 JSON 原文行的 `time`/`level` 为空字符串。
- 测试：新增 `internal/ui/log_window_test.go` 覆盖 JSON 复制（含非 JSON 行与转义）、选区分组拼行、rune 切片边界。

## 完成标准

- 日志区域可拖拽划选多行文本，复制结果为每行一条日志、行内三列以空格分隔。
- 相邻可见日志行背景交替。
- 双击任意日志行后剪贴板内容为该行 `time`/`level`/`message` 三键 JSON。
- `gofmt`、`go fix --diff ./...` 无输出；`go build ./...`、`go vet ./...`、`go test -count=1 ./...` 通过。
