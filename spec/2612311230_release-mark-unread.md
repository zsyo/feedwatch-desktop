# 单条发布标为未读

## 目标

在发布列表中允许把已读的发布条目重新标为未读，方便稍后再看。

## 方案要点

- `internal/storage/storage.go`：新增 `UnmarkReleaseRead(ctx, feed, id)`，删除对应的 `read_id` 记录。
- `internal/app/app.go`：新增 `UnmarkReleaseRead(feed, id)`，写入后触发未读变化通知。
- `internal/ui/window.go`：`ui.Controller` 增加 `UnmarkReleaseRead`；行内操作同步更新发布快照、行未读信号、订阅列表未读标记与侧栏未读状态。
- `internal/ui/repo.go`：已读行显示「标为未读」按钮，点击只触发该操作，不打开详情。

## 完成标准

- 已读发布行显示「标为未读」入口，点击后该行恢复未读高亮与「新」徽标，订阅与侧栏未读状态同步更新。
- 重启后状态从 SQLite 恢复。
- 编译与现有测试通过。
