# Linux 桌面环境通知定位区分

## 目标

- Windows：右下角向上展开（保持不变）。
- KDE：右下角向上展开。
- GNOME：顶部居中向下展开。
- macOS：右上角向下展开（保持不变）。
- 其他 Linux 桌面环境：右上角向下展开（保持上一版行为）。

## 方案要点

- 在 `internal/ui/bubble_platform.go` 定义 `bubbleAnchor` 与 `bubbleAnchorForPlatform()`，将定位方案抽象为右下角向上、右上角向下、顶部居中向下三种。
- Linux 通过 `XDG_CURRENT_DESKTOP`、`XDG_SESSION_DESKTOP`、`DESKTOP_SESSION` 识别桌面环境，兼容 `ubuntu:GNOME`、`KDE Plasma` 等常见值，并补充 `KDE_FULL_SESSION` 与 `GNOME_DESKTOP_SESSION_ID` 兜底。
- `BubbleManager.Show` 按锚点计算水平位置、纵向堆叠方向与悬停展开位置，顶部居中时水平居中并限制在工作区内；折叠叠层方向沿用展开方向镜像。
- 同步更新 `internal/ui/bubble.go` 注释、`main.go` 顶部说明与 README。

## 完成标准

- 三种锚点均可正确计算位置与展开方向，越界时仍限制在工作区内。
- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 通过。
