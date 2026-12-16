# 发版说明改为弹窗查看

## 目标

发版列表卡片不再直接展示发版说明（message/Summary），改为在卡片右侧新增「查看」按钮，点击后用弹窗显示完整发版说明，并保留其中的换行。

## 方案要点

- `domain.Release` 新增 `Message string`：完整发版说明纯文本，保留换行。
- `atom` 与 `github` 解析的 `fillBody` 在 text/html 策略下额外生成 `Message`：移除 script/style 与 HTML 标签，`<br>` 和块级标签转换为换行，HTML 实体反转义，合并多余空行并保留原始换行与缩进；`Summary` 原有行为（200 字截断、空白折叠）保持不变。
- `watcher` 持久化发布数据时保留 `Message`；若加载到旧缓存（有 `Summary` 但无 `Message`），清空一次 ETag/LastModified 以便下一轮抓取补齐完整说明。
- 列表卡片 `releaseRow` 去掉摘要文本与打开原链接图标；右侧只保留一个眼睛图标按钮（悬停提示「查看发版说明」），点击设置当前查看的发版并通过 `ui.DialogFor` 弹出对话框。点击卡片空白处仍直接打开原发布页。
- 弹窗展示标题、版本徽章、发布时间、可滚动的完整说明（`ui.Text` 保留 `\n` 换行，`.Selectable()` 便于复制；旧数据无 `Message` 时回退 `Summary`），底部提供「打开原链接」与「关闭」按钮；点击外部或 Esc 关闭。

## 完成标准

- 列表卡片不再显示发版说明文本，右侧出现「查看」按钮。
- 点击「查看」弹出对话框并保留 message 的换行；点击外部、Esc 或关闭按钮可关闭。
- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 通过；运行无崩溃。
- 本地提交，不 push。
