# 系统原生通知与通知方式切换

## 目标

除现有的自绘通知牌堆（气泡）外，新增系统原生通知方式，并在设置中心「通知」卡片提供通知方式切换（自绘气泡 / 系统原生通知）。系统原生通知通过 mygo 的 `mygo.NewNotification` 展示：使用平台通知中心（macOS 通知中心、Linux 桌面通知服务、Windows 通知区域气泡），支持系统通知留档并跟随系统勿扰模式；点击通知打开主窗口并定位到对应订阅。原有气泡通道、通知模式（卡片/仅声音/静音）、按订阅覆盖与全屏/进程规则保持不变。

## 方案要点

- 配置：`config.NotifyConfig` 新增 `Channel string`（JSON 字段 `channel,omitempty`），合法值为 `bubble`（默认，自绘通知牌堆）与 `native`（系统原生通知）。新增 `NormalizeNotifyChannel`（空值归一为 `bubble`）、常量 `NotifyChannelBubble` / `NotifyChannelNative`；`Default` 设置 `bubble`，`ApplyDefaults` 在缺省时补 `bubble`，`Validate` 校验非法值并返回 `configErrNotifyChannel`。旧配置无该字段时沿用自绘气泡。
- 分发：`internal/app` 新增 `nativeShow notifier.ShowFunc` 与 `SetNativeShow`，改为向 `notifier.NewDesktop` 传入 `a.notificationShow()`（`dispatchNotify` 在显示时读取当前配置的 `Notify.Channel` 选择 `show` 或 `nativeShow`，运行中切换立即生效，无需重启 watcher）。两个回调都未安装时保持原逻辑（不注册展示回调）。
- 原生通知展示：`internal/ui` 新增 `NativeNotifier`（与 `BubbleManager` 并列，`NewNativeNotifier(onOpen func(feed string))`、`SetLogger`、`Show(notifier.Message)`）。`Show` 按 `groupSourceCards` 为每个 feed 发一条系统通知：`ID` 为 `feedwatch:<feed>`（同一订阅的新通知替换旧通知），标题用 `locales.NotifyTitleScope(feed)`，正文为该订阅的新版本列表，`Silent: true`（声音仍由现有 `SoundEnabled` 与投递模式控制，避免与系统通知音叠加）。点击通知调用 `note.Close()` 并回调 `onOpen(feed)`（打开主窗口并选中该订阅）。`Show` 在后台 goroutine 异步调用 `note.Show()`，失败记录 warn 日志。
- `main.go` 创建 `NativeNotifier`（复用现有 `openFeed` 回调与日志），通过 `a.SetNativeShow(native.Show)` 安装；`a.SetShow(bubbles.Show)` 保持不变。
- 设置页：通知卡片顶部新增「通知方式」下拉（`ui.SelectNamed`，选项 `bubble` / `native`，名称用 `notifyChannelName`），切换调用 `Controller.SetNotifyChannel`；选择系统原生通知时隐藏仅作用于自绘牌堆的「通知展示时长」行（`ui.Show`），切回气泡时恢复。原有「卡片通知」行文案改为通用的「显示通知」（副标题同步改为「检测到新发布时显示通知…」），在两种通道下语义一致。
- 多语言：新增 `notifyChannelBubble`、`notifyChannelNative`、`settingsNotifyChannelTitle`、`settingsNotifyChannelSubtitle`、`settingsNotifyChannelLabel`、`settingsNotifyChannelFailed`、`configErrNotifyChannel` 及对应 `@` 元数据，`zh-Hans.json` 与 `en.json` 同步；更新 `settingsNotifyCardTitle` / `settingsNotifyCardLabel` / `settingsNotifyCardSubtitle` 的中英文文案；运行 `mygo generate` 与 `mygo i18n check`。

## 完成标准

- 设置中心「通知」卡片可选择「自绘气泡」与「系统原生通知」，保存后立即生效（不重启应用），选择原生通知时隐藏「通知展示时长」。
- 选择系统原生通知且检测到新发布时，按 feed 发送系统通知（标题与正文使用当前界面语言），点击通知打开主窗口并选中对应订阅；同一订阅再次通知替换旧通知；系统通知不额外播放系统提示音，应用内提示音开关与按订阅通知模式仍按原规则生效。
- 选择自绘气泡时行为与改动前一致；旧配置（无 `notify.channel`）默认使用自绘气泡；非法 `notify.channel` 被配置校验拒绝。
- 中文与英文语言文件键一致、占位符一致；`mygo generate`、`mygo i18n check`、`go build ./...`、`go vet ./...`、`go fix --diff ./...`、`go test ./...` 通过；`mygo build -skip-installer` 可构建。
- 更新 `README.md`、`TODO.md` 与本 spec 实现记录。

## 实现记录

- 配置：`internal/config/config.go` 增加 `NotifyChannelBubble` / `NotifyChannelNative`、`NormalizeNotifyChannel`、`NotifyConfig.Channel`（JSON `channel,omitempty`），`Default()` 默认 `bubble`，`ApplyDefaults` 为空时补 `bubble`，`Validate` 拒绝其他取值；新增 `configErrNotifyChannel` 文案。
- 分发：`App` 新增 `nativeShow`、`SetNativeShow`、`notificationShow`；`newWatcher` 用 `a.notificationShow()` 作为 `notifier.Desktop` 的展示回调，`dispatchNotify` 每次按实时配置选择 `show` 或 `nativeShow`，切换通道无需重启 watcher；仅当两个通道回调都未安装时返回 nil，保持原有静音行为。`SetNotifyChannel` 通过 `saveNotify` 校验并持久化。
- 原生通知：新增 `internal/ui/native_notify.go`，`NativeNotifier.Show` 按 `groupSourceCards` 为每个 feed 发一条系统通知（ID `feedwatch:<feed>` 替换同订阅旧通知、标题 `locales.NotifyTitleScope(feed)`、正文为版本列表、`Silent: true`），点击先 `Close()` 再调用 `openFeed` 打开主窗口并选中该订阅；`main.go` 创建并通过 `SetNativeShow(native.Show)` 安装。`Show` 以 goroutine 调用 `note.Show()`，失败写入 warn 日志。
- 设置页：通知卡片新增「通知方式」下拉（`notifyChannel` 信号 + `ui.SelectNamed`），切换调用 `SetNotifyChannel`；原生通道下用 `ui.Show` 隐藏「通知展示时长」；「卡片通知」相关中英文文案改为通用的「显示通知」并同步提示音副标题。`zh-Hans.json` 与 `en.json` 新增/修改对应键与 `@` 元数据，`mygo generate` 重新生成 `catalog_gen.go`（`mygo i18n check` 输出 `369 messages in zh-Hans, en`）。
- 验证：`go build ./...`、`go vet ./...`、`go fix --diff ./...`、`go test -count=1 ./...`、`mygo i18n check` 通过；跨平台原生通知展示与点击行为依赖系统通知服务，未自动化验证（GUI/系统托盘气泡需手动确认）。
