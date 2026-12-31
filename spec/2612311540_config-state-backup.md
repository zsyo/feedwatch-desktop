# 配置与状态导出/导入

## 目标

提供订阅、设置和已读记录的 JSON 导出/导入，便于备份数据和换机迁移。

## 方案要点

- `internal/storage/storage.go`：新增 `ReplaceState`，在同一事务中替换 `seen_id`、`feed_state` 和 `read_id`，使导入后的已读记录与备份完全一致；`Save` 保持原有只增不删 `read_id` 的行为。
- `internal/app/backup.go`：新增 `ExportBackup`/`ImportBackup`，备份文档包含版本号、导出时间、配置与完整状态；导入时在默认配置上解码并校验，保存配置与状态后应用主题、日志配置并重启 watcher。
- `internal/ui/backup.go`：设置页新增「数据备份与迁移」卡片，导出/导入按钮在后台 goroutine 中调用 `mygo.Dialog.Save/Open/Message`，写入文件或恢复数据后提示并调用 `mygo.App.Relaunch()` 重启应用。
- `internal/ui/window.go`：`Controller` 增加 `ExportBackup`/`ImportBackup`，设置页插入备份卡片。

## 完成标准

- 设置页可导出为 JSON 文件，文件含订阅、设置、发布历史与已读记录。
- 导入备份文件前有覆盖确认，导入成功后应用重启并显示导入的数据。
- 无效或非 FeedWatch 备份文件被拒绝并提示错误。
- 编译与现有测试通过。
