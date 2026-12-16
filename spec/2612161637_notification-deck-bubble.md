# 通知气泡牌堆样式与展示时长配置

## 目标

- 通知气泡改为牌堆样式：同一批更新中每个订阅源（feed）对应一张通知卡片，默认折叠展示最前一张卡片并露出叠层，鼠标悬停展开为纵向卡片列表。
- 展开时最多完整展示 5 张卡片，超出部分在气泡内滚动浏览。
- 鼠标悬停在牌堆上时暂停展示超时计时器，移出后按剩余时间继续倒计时。
- 设置中心增加「通知展示时长」配置项，默认 5 秒。

## 方案要点

- 配置：`config.Config` 增加 `Notify NotifyConfig`（`notify.duration`），`NotifyConfig.Duration` 复用 `config.Duration`；`Default` 为 5s，`ApplyDefaults` 补齐旧配置，`Validate` 要求为正数。
- `ui.Controller` 增加 `SetNotifyDuration(time.Duration) error`；`app.App` 保存配置并更新内存配置，不重启 watcher。`main.go` 创建 `BubbleManager` 时传入时长读取函数（读取 `App.Config().Notify.Duration`），每次展示气泡时取当前值。
- `ui.BubbleManager`：
  - 每个 `notifier.Message` 按 `Items` 的 `Feed` 分组，每个源生成一张 `sourceCard`（源名 + 该源新版本列表；无 Items 时回退为单张 Title/Body 卡片）。
  - 折叠态窗口高度为 `cardHeight + min(n-1, 2)*peek`，根节点绝对/相对定位绘制最多 3 层叠放背景层，最前卡片显示首个源、版本与「还有 N 个来源 · 悬停展开」提示；单源时不显示叠层与提示。
  - 悬停展开态窗口高度为 `min(n, 5)*cardHeight + (min(n, 5)-1)*gap`；卡片放入 `ui.ScrollView` 纵向排列，超过 5 张可滚动；鼠标移出恢复折叠态。
  - 展开/折叠时保持气泡右下角锚点固定（向上扩展/收起），并限制不超出工作区顶部；多个气泡仍按已占用高度向上堆叠。
  - 根节点 `OnHover` 驱动展开状态、窗口尺寸/位置调整与计时器暂停/恢复；点击卡片仍打开主窗口并关闭该气泡。
- 新增 `bubbleTimer`：记录剩余时长与绝对截止时间，支持 `Pause`/`Resume`/`Stop`；暂停时停止 `time.Timer` 并保留剩余时间，恢复时以剩余时间重新计时，到期后关闭气泡。
- 设置中心新增「通知设置」卡片，提供「通知展示时长」下拉选项（3s/5s/10s/15s/30s），修改立即生效并持久化；说明悬停会暂停倒计时。

## 完成标准

- 默认展示时长来自配置且默认 5 秒；设置中可修改并写入 SQLite，重启保留。
- 多源更新时每源一张卡片，默认折叠为牌堆；悬停展开，最多显示 5 张，更多可滚动；移出恢复折叠。
- 悬停期间倒计时暂停，移出后继续剩余时长；到期自动关闭。
- 老配置缺少 `notify` 字段时自动使用默认 5s，不破坏已有配置。
- `go fix --diff ./...` 无残留，`go vet ./...`、`go build ./...`、`go test ./...` 通过；运行无崩溃。
- 本地提交，不 push。
