# 通知规则设置界面

## 目标

在设置页暴露通知方式、全屏游戏规则与进程列表配置，并在订阅表单中支持按订阅覆盖通知方式。

## 方案要点

- `internal/ui/window.go`：`Controller` 增加 `SetNotifyMode`、`SetNotifyFullscreenMode`、`SetNotifyProcessMode`、`SetNotifyProcesses`。
- 设置页「通知设置」卡片增加「通知方式」选择；新增「通知规则」卡片，包含「全屏游戏时」「指定进程运行时」两个选择与进程列表文本域及保存按钮。
- `internal/ui/repo.go`：订阅添加/编辑表单增加「通知方式」选择（跟随全局/卡片+声音/仅声音/静音），保存到 `RepoConfig.NotifyMode`。

## 完成标准

- 设置页可切换全局通知方式、全屏规则、进程规则并编辑保存进程列表，保存后提示结果。
- 订阅表单可设置该订阅的通知方式，编辑时回填，保存后生效。
- 编译与现有测试通过。
