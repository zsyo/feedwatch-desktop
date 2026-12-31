# 发布历史保留上限可配置

## 目标

提高每个订阅默认保留的发布条数，并允许在设置页调整上限，配合发布搜索查看更早的版本。

## 方案要点

- `internal/config/config.go`：`PollConfig` 增加 `history_limit`，默认 100，范围 10–1000。
- `internal/watcher/watcher.go`：`Options` 增加 `HistoryLimit`，`compactReleases` 按该上限截断；`RunOnce`/`Run` 与手动检查均沿用配置值。
- `internal/app/app.go`：`newWatcher` 传入配置值；新增 `SetPollHistoryLimit` 校验、保存并重启 watcher 使新上限生效。
- `internal/ui/window.go`：设置页「偏好设置」增加「发布历史保留数量」选择（50/100/200/500），Controller 增加对应方法。

## 完成标准

- 每个订阅默认保留 100 条发布，设置页可切换保留数量。
- 新上限在下一轮轮询写入状态后生效，发布列表搜索可覆盖更多历史版本。
- 编译与现有测试通过。
