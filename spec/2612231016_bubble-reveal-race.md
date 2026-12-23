# 修复开机有声音无通知气泡

## 问题

开机登录自启检测到新发布时播放了提示音，但没有弹出通知气泡；有时未看到通知却在托盘和订阅列表看到未读标识。

## 原因

- `notifier.Desktop.Send` 对新发布先调用 `show(Render(n))` 再播放一次声音，因此有声音说明 `BubbleManager.Show` 已被调用，问题在气泡窗口的显示阶段。
- `BubbleManager.Show` 从 watcher 的后台 goroutine 创建 `Hidden: true` 窗口后，先跨主线程调用 `SetInputRegion(false)`，随后才注册 `win.OnReadyToShow(win.ShowInactive)`。mygo 的 `readyToShow` 只触发一次且不给晚注册的监听补发，窗口首帧在两次调用之间就绪时回调就会丢失，窗口永远保持隐藏。
- `newBubbleTimer` 在窗口创建时立即开始倒计时，而不是气泡真正可见后开始，进一步缩短可见时间并在窗口创建耗时较长时可能提前关闭。
- watcher 在 `Send` 成功后立即 `commit` 发布缓存与 `seen_id`，`read_id` 未标记，所以气泡不可见时托盘绿点和左侧“新”仍会出现，两个现象同源。

## 方案

- 在 `mygo.NewWindow` 返回后立即注册 `OnReadyToShow`，再设置输入区域，消除跨主线程竞态。
- 增加短兜底定时器：若首帧就绪事件丢失或延迟，主动调用 `ShowInactive` 显示窗口；两条路径通过 `sync.Once` 幂等合并。
- `bubbleTimer` 改为显式 `Start()`，只在气泡真正显示后启动展示倒计时；正确处理未启动时的 `Pause`/`Resume`/`Stop`。
- 为 `BubbleManager` 增加可选 logger 与关键节点日志：窗口创建（位置/尺寸/卡片数）、就绪回调、兜底显示、倒计时启动、关闭原因，便于后续定位启动阶段问题。

## 完成标准

- 新发布通知在开机登录自启且不显示主窗口的场景下也能弹出气泡。
- 展示时长从气泡可见时开始计算，鼠标悬停暂停、移出恢复的行为不变。
- 卡片查看、关闭、堆叠与移除后重排行为不变。
- `gofmt`、`go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./... -count=1` 全部通过。
