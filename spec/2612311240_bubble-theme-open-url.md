# 通知牌堆主题与打开原发布页

## 目标

让通知牌堆窗口使用应用统一的主题配色，并在卡片上提供直接打开原发布页面的入口。

## 方案要点

- `internal/ui/bubble.go`：`NewBubbleView` 初始化时调用 `SetThemes(appThemes())`，与主窗口使用同一套浅色/深色主题和强调色。
- `sourceCard` 记录所属发布的首个链接，`groupSourceCards` 从通知条目的 `URL` 填入。
- `bubbleViewActions` 增加 `onOpenURL`，`BubbleManager.Show` 注入 `OpenURL` 系统浏览器打开；卡片在存在链接时显示「打开」按钮。

## 完成标准

- 通知牌堆的卡片、文字、按钮和滚动条样式与主窗口主题一致，深色模式下同步变暗。
- 带链接的通知卡片显示「打开」按钮，点击后在系统浏览器打开对应发布页，不触发卡片整体点击行为。
- 编译与现有测试通过。
