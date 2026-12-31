# 多语言支持与 locales 外部语言文件

## 目标

支持从 `<exeDir>/locales/` 读取外部语言文件（`<BCP 47>.json`），他人拷贝 `zh-Hans.json` 翻译成自己的语种即可被程序识别；内置简体中文（源语言）与英文（`en`），所选语言文件被删除、缺键或文件损坏时回退中文；`go run` 等源码运行不读写仓库语言目录。

## 方案要点

- `mygo.json` 的 `i18n.source` 为 `zh-Hans`、`i18n.dir` 指向 `resources/locales`；`resources/locales/zh-Hans.json` 为源语言文件（全部界面文案键 + 安装器/打包用的 `mygo.*` 覆盖键），`resources/locales/en.json` 为内置英文翻译（无 `@` 元数据，占位符与源一致），运行 `mygo generate` 在该目录生成 `catalog_gen.go`。mygo 的 i18n 仅支持 `i18n.dir` 根层 `<tag>.json`，安装器与主程序文案共存于同一源语言文件，不按子文件夹拆分。语言文件位于 `resources/` 下，打包时随 `resources/` 自动复制到产物 `locales/`（mygo 打包忽略 `resources/` 中的 Go 源文件，只带语言 JSON），因此不需要在别处维护模板副本。
- 新增 `internal/localepack`：扫描 `<exeDir>/locales`，校验文件名（canonical BCP 47、非伪语言、非源语言/内置语言）与 JSON 对象，跳过坏文件并记录告警；通过内存 FS 一次性调用 `locales.Catalog.Set` 加载，用 `locales.Catalog.Remove` 卸载已删除/失效的外部语言；`Reload` 幂等。提供 `PickLocale`/`EnsureLocale`：已选语言不可用时 `mygo.App.SetLocale("zh-Hans")`。提供 `EnsureTemplate`：目标 `zh-Hans.json` 不存在时从 `PathResources/locales` 复制模板，不覆盖已有文件。
- `main.go` 设置 `mygo.App.SetPath(mygo.PathUserData, <exeDir>/data)`，在 `WhenReady` 中初始化模板并调用 `App.ReloadLocales`；`internal/app` 持有 `localepack.Pack` 并通过 `Controller.ReloadLocales` 暴露给设置页。
- 设置页加入语言选择行（跟随系统 + 语言列表，名字用 `i18n.Autonym`）、语言目录路径，切换调用 `mygo.App.SetLocale`；语言列表以普通函数传给 `ui.SelectNamed`，每次展开下拉框时调用 `ReloadLocales` 重新扫描 `<exeDir>/locales`（不再提供独立的「重新扫描语言文件」按钮），扫描失败时异步 Toast 提示并回退当前可用语言；托盘菜单每次弹出按当前语言构造，Tooltip 随 `OnLocaleChanged` 更新。
- 文案迁移：将 `internal/ui`、`internal/app`、`internal/filter`、`internal/config` 中的用户可见中文逐步抽到 `resources/locales/zh-Hans.json`，使用生成函数 `locales.Xxx()`；直接传给 `ui.Text` 等控件可随语言变化原地刷新，动态拼接用占位符或 `func() string`。日志不翻译。
- 语言文件为 `resources/locales/zh-Hans.json`（源语言）与 `resources/locales/en.json`（内置英文），打包后直接位于产物 `locales/`。

## 完成标准

- 设置页可切换「跟随系统」或任一可用语言，切换后界面文案立即刷新；语言选择持久化在 `data/locale`。
- 在 `locales/` 放入合法 `<tag>.json` 后展开语言下拉框（自动重新扫描）或重启即可选择该语言；删除该文件后重新扫描或重启回退简体中文。
- 非法文件名、损坏 JSON 被跳过并记录日志，不影响界面；外部 `zh-Hans.json` 不会覆盖内置源语言。
- `go run .` 时源码树 `locales/`、`resources/` 无运行时写入，语言文件只出现在运行数据目录。
- 全部界面文案迁移完成；内置简体中文与英文；`mygo generate`、`mygo i18n check`、`mygo build -skip-installer`（产物含 `locales/zh-Hans.json` 与 `locales/en.json`）、`go build`、`go vet`、`go test`、`go fix --diff ./...` 通过。

## 实现记录

- 基础设施：`mygo.json` 源语言 `zh-Hans`、删除 `en.json`、语言源文件承载主程序与安装器文案（原位于 `locales/`，现位于 `resources/locales/`）；新增 `internal/localepack`（`Reload`/`EnsureTemplate`/`PickLocale`/`EnsureLocale`）及测试；`main.go` 设置 `PathUserData` 并在 `WhenReady` 初始化模板与外部语言；`internal/app/locales.go`、托盘菜单与 Tooltip 跟随语言刷新。
- 设置页：语言选择行（跟随系统 + `App.Languages()`，显示名用 `i18n.Autonym`）、语言目录说明；`about.go` 的更新状态改为结构化的 `updateState` 以便切换语言后重绘。
- 文案迁移分批完成：设置/关于/备份/检查；订阅列表/详情/筛选/排序/发布对话框/表单/自动发现/订阅中心/标题栏；通知气泡、`filter` 规则测试原因、`config` 校验错误与 `app` 操作错误。日志与底层网络/解析诊断文本保留英文。
- 模板与文档：语言源文件为 `resources/locales/zh-Hans.json`（`mygo.json` 的 `i18n.dir` 指向该目录），打包时随资源复制到产物 `locales/`；README 增加「多语言与语言文件」说明；`TODO.md` 勾选「主界面多语言」。
- 目录布局调整：最初保留 `locales/` 作为 Go 语言包源目录、另复制模板到 `resources/data/locales/` 供打包，但 mygo 的 `resources` 资源复制只能以 `resources/` 为根保留子路径，导致同一文件两处维护；改为 `i18n.dir` 直接指向资源目录、删除 `locales/` 与一致性测试，语言文件只保留一份。最终布局为 `resources/locales/zh-Hans.json`（`i18n.dir` 指向它），打包后直接位于产物 `locales/`，程序运行时外部语言目录为 `<exeDir>/locales`（不再位于 `data/` 下）；项目根目录不再有 `locales/`，根 `.gitignore` 增加 `/locales/` 防止本地构建运行产物污染仓库。`mygo generate` 在源目录生成 `catalog_gen.go`（打包时被 mygo 忽略），Go 引用路径为 `feedwatch/resources/locales`；`mygo build -skip-installer` 产物 `locales/` 仅有 `zh-Hans.json`。
- 内置英文：新增 `resources/locales/en.json`，翻译全部 369 个消息键（与源文件键集合一致、每个键的 `{placeholder}` 集合一致、不含 `@` 元数据），避免 ICU 单引号转义问题（英文文案不含 `'`）；`mygo generate` 重新生成 `catalog_gen.go`（嵌入 `*.json`，注释列出 `zh-Hans, en`），`mygo i18n check` 输出 `366 messages in zh-Hans, en`（`mygo.*` 覆盖键不计入普通消息计数）；`localepack` 将内置语言（`Catalog.Languages()`，现为 `zh-Hans`、`en`）视为保留，外部同名文件被跳过。`go test ./...`、`go vet ./...`、`go fix --diff ./...` 通过；`mygo build -skip-installer` 产物 `locales/` 同时包含 `zh-Hans.json` 与 `en.json`。
- 扫描时机合并：移除独立的「语言文件 / 重新扫描语言文件」设置项及对应文案键（`settingsLanguageFilesTitle`、`settingsLanguageFilesSubtitle`、`settingsLanguageReload`、`settingsLanguageReloaded`），将 `ReloadLocales` 放到语言下拉框的选项函数中，展开下拉框即重新扫描并展示最新语言列表；刷新后的列表直接作为本次选项数据，不再维护单独的 `langList` 信号；扫描失败时通过 `ui.Current().Post` 延后弹出 `settingsLanguageReloadFailed` 提示并使用 `App.Languages()` 兜底显示。`settingsLanguageSubtitle` 更新为提示展开下拉框会重新扫描语言文件。
- 已知保留项：`internal/notifier` 的 `Message.Title` 仍为中文（该包按设计不依赖 mygo，仅测试/内部回退使用，实际卡片由 UI 层按当前语言生成）；`filter` 的 `Reason` 与 `config` 错误消息由 `locales` 生成，运行期间跟随当前语言。
