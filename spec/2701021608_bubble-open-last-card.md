# 通知弹窗打开按钮的关闭行为

## 目标

通知弹窗中点击「打开」打开来源链接时：只剩一张卡片时同时移除该卡片并关闭弹窗；存在多张卡片时保留弹窗，方便继续打开其他来源。

## 方案要点

- `internal/ui/bubble.go`：`NewBubbleView` 中 `openCard` 在调用 `onOpenURL` 后，若 `remaining.Peek()` 数量不超过 1，则调用 `removeCard(feed, false)`；剩余为空时触发既有 `onRemove` 路径关闭弹窗。多张卡片时保持现状，弹窗仍受 hover 暂停与超时自动消失约束。

## 完成标准

- 单张卡片点击「打开」后打开链接且弹窗关闭。
- 多张卡片点击「打开」后打开链接，弹窗与其余卡片保留。
- `gofmt`、`go fix --diff ./...` 无输出；`go build ./...`、`go vet ./...`、`go test -count=1 ./...` 通过。
