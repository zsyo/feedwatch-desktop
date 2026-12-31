# 通知投递模式与全屏/进程规则

## 目标

让通知支持「仅声音（不弹卡片）」「静音暂停」等投递方式，并支持全局暂停、全屏游戏检测和指定进程检测自动调整通知方式。

## 方案要点

- `internal/config/config.go`：`NotifyConfig` 增加 `mode`（normal/sound/silent）、`fullscreen_mode`、`process_mode`、`processes`；`RepoConfig` 增加 `notify_mode` 覆盖全局模式；新增 `NormalizeNotifyMode` 并在 `Config.Validate` 校验。
- `internal/notifier/desktop.go`：`Desktop` 增加 `SetMode(ModeFunc)`，`Send` 按每个条目的订阅模式过滤：静音不弹卡片不响、仅声音只响不弹卡片，卡片内容只包含正常模式的条目。
- `internal/app/notify.go`：实现按订阅与全局规则解析投递模式：全局静音为总开关，订阅覆盖全局，全屏/进程规则取更严格模式叠加；检测结果缓存 2 秒。
- `internal/app/notify_windows.go`：进程列表匹配进程名（自动补 `.exe`）或完整路径；全屏检测基于前台窗口矩形是否覆盖所在显示器，以及 `SHQueryUserNotificationState` 的 D3D 全屏/演示状态，排除桌面与任务栏窗口。
- `internal/app/notify_other.go`：非 Windows 平台检测恒为 false。
- `internal/app/app.go`：`newWatcher` 为 notifier 安装模式回调；新增 Controller setter 持久化配置。

## 完成标准

- 全局与订阅的通知方式设置持久化并在下一轮通知生效，无需重启。
- 仅声音模式下仍播放提示音但不弹出卡片；静音模式下两者都不触发，且轮询与未读记录照常进行。
- 全屏/无边框全屏窗口在前台或指定进程运行时，按规则调整为仅声音或静音。
- 编译与现有测试通过。
