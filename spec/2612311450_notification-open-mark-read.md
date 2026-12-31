# 通知卡片打开发布页时自动标记已读

## 目标

点击通知卡片上的「打开」按钮打开原发布页后，自动把该发布页面对应的版本标记为已读。单条更新标记该版本；同订阅多条更新时，打开的是与卡片一致的最新版本，因此只标记被打开的那一条。

## 方案要点

- `internal/ui/bubble.go`：`bubbleViewActions.onOpenURL` 带上卡片来源 `feed`；`BubbleManager` 增加 `SetRead` 回调，点击「打开」打开链接后调用该回调。
- `internal/app/app.go`：新增 `MarkNotificationRead(feed, url)`，在订阅已存储的发布列表中按 URL 找到对应发布并复用 `MarkReleaseRead` 标记已读，随后触发 UI 刷新回调。
- `main.go`：为牌堆设置已读回调，调用 `App.MarkNotificationRead`。

## 完成标准

- 点击通知卡片「打开」按钮后，被打开的原发布页对应版本在主窗口、侧栏未读标记与未读数中变为已读。
- 同订阅多条更新时只标记被打开的最新版本，其余版本保持未读。
- 编译与现有测试通过。
