# 窗口状态改存到应用数据库

## 目标

窗口大小、位置与所在屏幕不再写入 mygo 默认的 `window-state.json`，改为与配置和订阅状态一起保存在 `data/feedwatch.db` 中。

## 方案要点

- 在 `internal/storage` 新增 `window_state.go`，让 `*Store` 实现 `mygo.WindowStateStore`：
  - `LoadWindowStates()` 从 `kv` 表的 `window_states` 键读取 `map[string]mygo.WindowState`；无记录返回 `nil, nil`，让窗口使用默认选项。
  - `SaveWindowStates(states)` 将完整 map 序列化为 JSON，用 `INSERT ... ON CONFLICT DO UPDATE` 覆盖同一个键，复用 `SaveConfig` 的写法。
- 在 `main.go` 打开数据库后、创建第一个带 `StateKey` 的窗口前调用 `mygo.App.SetWindowStateStore(st)`。
- 保留 `WindowOptions.StateKey: "main"`，mygo 的捕获时机、显示器匹配与恢复逻辑不变，仅替换底层存储。

## 完成标准

- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 通过。
- 用户构建验证：调整窗口大小、移动到副屏、最大化后退出重启，状态恢复；安装目录不再产生 `window-state.json`。
