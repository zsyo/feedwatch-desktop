# 多语言支持与 data/locales 外部语言文件

## 目标

支持从 `<exeDir>/data/locales/` 读取外部语言文件（`<BCP 47>.json`），他人拷贝 `zh-Hans.json` 翻译成自己的语种即可被程序识别；中文作为内置源语言，所选语言文件被删除、缺键或文件损坏时回退中文；`go run` 等源码运行不读写仓库语言目录。

## 方案要点

- `mygo.json` 的 `i18n.source` 改为 `zh-Hans`，删除内置 `en.json`；`locales/zh-Hans.json` 为唯一内置语言文件（全部界面文案键 + 安装器/打包用的 `mygo.*` 覆盖键），运行 `mygo generate` 重建 `locales/catalog_gen.go`。mygo 的 i18n 仅支持 `i18n.dir` 根层 `<tag>.json`，安装器与主程序文案共存于同一源语言文件，不按子文件夹拆分。
- 新增 `internal/localepack`：扫描 `<exeDir>/data/locales`，校验文件名（canonical BCP 47、非伪语言、非源语言/内置语言）与 JSON 对象，跳过坏文件并记录告警；通过内存 FS 一次性调用 `locales.Catalog.Set` 加载，用 `locales.Catalog.Remove` 卸载已删除/失效的外部语言；`Reload` 幂等。提供 `PickLocale`/`EnsureLocale`：已选语言不可用时 `mygo.App.SetLocale("zh-Hans")`。提供 `EnsureTemplate`：目标 `zh-Hans.json` 不存在时从 `PathResources/data/locales` 复制模板，不覆盖已有文件。
- `main.go` 设置 `mygo.App.SetPath(mygo.PathUserData, <exeDir>/data)`，在 `WhenReady` 中初始化模板并调用 `App.ReloadLocales`；`internal/app` 持有 `localepack.Pack` 并通过 `Controller.ReloadLocales` 暴露给设置页。
- 设置页加入语言选择行（跟随系统 + 语言列表，名字用 `i18n.Autonym`）、语言目录路径与「重新扫描语言文件」按钮，切换调用 `mygo.App.SetLocale`；托盘菜单每次弹出按当前语言构造，Tooltip 随 `OnLocaleChanged` 更新。
- 文案迁移：将 `internal/ui`、`internal/app` 中的用户可见中文逐步抽到 `locales/zh-Hans.json`，使用生成函数 `locales.Xxx()`；直接传给 `ui.Text` 等控件可随语言变化原地刷新，动态拼接用占位符或 `func() string`。日志不翻译。
- 翻译模板放 `resources/data/locales/zh-Hans.json`（打包后落到产物 `data/locales/`），与源文件保持一致的测试。

## 完成标准

- 设置页可切换「跟随系统」或任一可用语言，切换后界面文案立即刷新；语言选择持久化在 `data/locale`。
- 在 `data/locales/` 放入合法 `<tag>.json` 后重新扫描或重启即可选择该语言；删除该文件后重新扫描或重启回退简体中文。
- 非法文件名、损坏 JSON 被跳过并记录日志，不影响界面；外部 `zh-Hans.json` 不会覆盖内置源语言。
- `go run .` 时源码树 `locales/`、`resources/` 无运行时写入，语言文件只出现在运行数据目录。
- 全部界面文案迁移完成；`mygo generate`、`mygo build -skip-installer`（产物含 `data/locales/zh-Hans.json`）、`go build`、`go vet`、`go test`、`go fix --diff ./...` 通过。
