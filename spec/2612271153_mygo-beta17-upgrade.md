# 升级 mygo 到 v1.0.0-beta.17

## 目标

将 `github.com/egoist/mygo` 升级到 `v1.0.0-beta.17`，核对破坏性 API 与本项目是否相关，保持依赖处于最新状态，为后续功能开发做准备。

## 方案要点

- `go get github.com/egoist/mygo@v1.0.0-beta.17` 并 `go mod tidy`。
- 唯一破坏性变更是 `Element.DragAxis` 改为可变参数 `func(...style.Axis) Element`，仅影响把它作为具体函数类型值引用的代码；本项目未使用 `DragAxis`，直接调用也保持源码兼容。
- 与本项目直接相关的上游改进：Windows 退出（`Exiting`）阶段销毁托盘图标并停止后台 posts、托盘隐藏边界与通知生命周期清理、UTF-16 代理对处理，以及 `For` / `ForStore` / 虚拟列表的 O(N log N) LIS diff 与响应式图性能优化；均为依赖内生效，无需改应用代码。
- 无 Windows 安装器变更，应用侧安装器巡检逻辑保持不变。

## 完成标准

- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...`、`go tool mygo i18n check` 与 Windows 安装包构建通过，改动本地提交。
