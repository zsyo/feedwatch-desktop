# 安装器支持中文界面

## 目标

让 Windows 安装包在中文系统下显示中文安装界面，英文系统下仍显示英文。

## 方案

- mygo beta.15 的 NSIS 安装器根据 `i18n` 配置生成多条 `MUI_LANGUAGE`，按系统语言自动匹配，没有运行时语言选择框。
- `mygo.json` 增加 `"i18n": { "dir": "locales", "source": "en" }`。
- 新增 `locales/en.json` 与 `locales/zh-Hans.json`：源语言为英文，`zh-Hans` 提供 `mygo.desktopShortcut` 的中文文案（NSIS 完成页「创建桌面快捷方式」复选框），并按 mygo 约定提供应用名称与描述。
- `go tool mygo generate` 生成 `locales/` 下的 Go 目录访问器文件，随代码提交，保证 `go build ./...` 与打包一致。
- 安装向导主体文案由 NSIS 内置语言文件提供（`zh-Hans` 映射 `SimpChinese`），应用语言包只提供自定义文案。

## 完成标准

- 中文 Windows 上构建出的安装器显示中文界面，英文系统回退英文。
- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 与 Windows 安装包构建通过，改动本地提交。
