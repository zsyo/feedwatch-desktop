# FeedWatch Desktop

简体中文 | [English](README_EN.md)

FeedWatch Desktop 是一个使用 Go 与 [mygo](https://github.com/egoist/mygo) 原生 UI 构建的跨平台桌面应用（支持 Windows、macOS 与 Linux），用于订阅 GitHub 仓库 Releases 或 Atom 订阅源。发现新版本时，默认在屏幕角落显示自绘的通知气泡（Windows 与 KDE 为右下角向上展开，GNOME 为顶部居中向下展开，macOS 及其他 Linux 桌面为右上角向下展开），也可在设置中心切换为系统原生通知。

## 功能

- 支持 GitHub REST（`owner/repo`）与 Atom/RSS 订阅源。
- 我的订阅：左右分栏展示订阅列表与最新发版数据，支持关键字筛选、分组筛选、按名称/订阅时间/最后更新排序；发布列表支持「只看未读」与搜索。
- 发布与发版说明：点击发布行弹窗查看完整发版说明（保留原始换行，文本可选中复制），同时标记该发布为已读；弹窗提供「打开原链接」按钮，已读发布可再次「标为未读」。
- 订阅管理：添加订阅时自动发现 Atom/RSS 地址，也可手动填写；可编辑发布范围（仅稳定版/仅预发布/全部）与包含/排除/版本正则过滤规则并即时测试；支持订阅分组与每订阅独立检查间隔。
- 订阅中心：内置只读目录，一键订阅常用项目。
- 检查与历史：支持立即检查、显示本轮检查进度与各订阅结果摘要；每订阅可保留的发布历史数量可配置。
- 通知气泡：牌堆样式，同批更新按来源（feed）分卡片，默认折叠，悬停展开，最多显示 5 张卡片，超出可滚动浏览；悬停时暂停展示倒计时。每张卡片提供「查看」（打开主窗口并在「我的订阅」中选中该订阅）与「关闭」（仅移除该卡片）操作。Windows 与 KDE 位于右下角并向上展开，GNOME 位于顶部居中并向下展开，macOS 及其他 Linux 桌面位于右上角并向下展开。
- 通知方式：可在设置中心切换「自绘气泡」（内置通知牌堆）或「系统原生通知」（通过系统通知中心展示，保留通知历史并跟随勿扰模式；点击通知打开主窗口并定位对应订阅）。
- 通知规则：可分别配置显示通知与播放提示音开关；支持按订阅覆盖通知模式（跟随全局/卡片+声音/仅声音/静音），以及在检测到全屏窗口或指定进程运行时切换为更严格的通知模式。
- 通知展示时长：自绘气泡适用，默认 5 秒，可在设置中心调整为 3/5/10/15/30 秒。
- 开机自启：可在设置中心开启或关闭，开启后登录系统时自动启动到托盘，不显示主窗口。
- 单实例运行：重复启动时不会打开第二个程序，而是唤起已运行实例的主窗口。
- 托盘保活：关闭主窗口后隐藏到系统托盘，有未读时托盘图标显示红点；双击图标可显示主窗口，单击或右键弹出菜单（显示主窗口、立即检查更新、通知设置子菜单的显示通知/播放提示音、打开实时日志、设置、退出）。通知设置的两个复选项点击后会原位重开托盘菜单，可在一次弹出过程中连续调整。
- 全局 GitHub Token：可在设置中心配置，作为未单独填写 Token 的订阅的兜底；单个订阅可单独填写 Token 覆盖全局值。
- 代理支持：可在设置中心配置 `http://` 或 `socks5h://` 代理（同时兼容 `https://`、`socks5://`）。
- 主题：浅色、深色、跟随系统，默认浅色。
- 多语言：内置简体中文（源语言）与英文，可在设置中心切换语言；复制 `<exe目录>/locales/zh-Hans.json` 或 `en.json` 翻译成其他语种放入同目录即可使用。
- 数据备份与迁移：可在设置中心导出或导入配置与状态 JSON（包含订阅、设置与已读记录）；导入后替换当前数据并自动重启应用。
- 记住窗口状态：记住上次窗口大小、位置与所在屏幕。
- 关于与更新：展示项目主页与反馈入口，支持选择正式版/预览版更新渠道并从 GitHub Releases 检查更新。

## 环境要求

- Windows、macOS 或 Linux
- Go 1.27.5 或更新版本（以 `go.mod` 为准）

## 构建与运行

以下以 Windows 为例：

```bash
go build -o feedwatch.exe .
```

构建时注入版本号（关于页面显示）：

```bash
go build -ldflags "-X feedwatch/internal/ui.AppVersion=v0.5.0" -o feedwatch.exe .
```

运行：

```powershell
.\feedwatch.exe
```

## 打包安装包

项目已接入 mygo 打包配置（`mygo.json`），使用 `go tool mygo` 构建主程序与 Windows 安装包：

```powershell
go tool mygo build -platform windows/amd64
```

产物输出到 `build/windows-amd64/`，包含主程序与 `feedwatch-setup-<version>-<arch>.exe` 安装程序。Windows 上首次打包时 mygo 会自动下载 NSIS 到 `%LOCALAPPDATA%\mygo`。安装程序默认安装到 `%LOCALAPPDATA%\Programs\FeedWatch`，无需管理员权限。

可指定版本或仅构建可执行文件：

```powershell
go tool mygo build -platform windows/amd64 -version 0.5.0
go tool mygo build -platform windows/amd64 -skip-installer
```

`mygo.json` 中的 `version` 会注入到应用与安装包，并在设置中心「关于」页显示。

### 自动发布

推送 `v*` tag 时，`.github/workflows/release.yml` 会在 macOS、Windows、Linux 三个平台构建安装包并创建 GitHub Release：

```bash
git tag -a v0.5.0 -m "FeedWatch 0.5.0"
git push origin v0.5.0
```

- 产物覆盖 `feedwatch-<version>.dmg`、`feedwatch-setup-<version>-amd64.exe` / `-arm64.exe` 以及 Linux 的 tar.gz / deb / rpm。
- 版本号含 `-` 的 tag（如 `v0.5.0-beta.1`）会自动标记为预发布。
- Release 正文优先使用 annotated tag 的 message，并叠加 GitHub 自动生成的变更列表。

## 数据存储

应用不会写入 `%APPDATA%`，所有运行数据都保存在可执行文件所在目录：

- 配置与订阅状态：`<exe目录>/data/feedwatch.db`（SQLite）
- 运行日志：`<exe目录>/logs/latest.log`
- 崩溃日志：`<exe目录>/logs/crash.log`
- 界面语言选择：`<exe目录>/data/locale`
- 外部语言文件：`<exe目录>/locales/<BCP 47>.json`

运行日志采用 JSON Lines，每条记录一行，包含 `time`、`level`、`msg` 及结构化字段，便于脚本或日志系统解析；默认启用，等级为 `info`。每次启动和每天零点会把当前 `latest.log` 重命名为 `2006-01-02_15-04-05.log` 归档并新建 `latest.log`；超过 7 天的归档自动清理，`crash.log` 不受清理影响。可在「设置中心 - 日志」关闭日志或调整为 `debug` / `info` / `warn` / `error`；日志卡片中的「查看日志」可打开独立窗口实时查看 `latest.log`（支持显示级别、自动滚动、关键字过滤、清空与窗口置顶），或直接在文件管理器中定位日志文件。

配置中的主要字段包括：

- `repos`：订阅列表、独立 Token、发布范围与过滤规则
- `github_token`：全局 GitHub Token；GitHub 订阅会使用全局或订阅自己的 Token 先通过 GraphQL 批量检查发布元数据，仅在有新版本时再用 REST 获取完整正文与更新历史，未配置 Token 的订阅直接走 REST
- `http.proxy`：代理地址
- `notify.channel`：通知方式（`bubble` 自绘气泡 / `native` 系统原生通知）
- `notify.duration`：自绘气泡的展示时长
- `notify.card_enabled` / `notify.sound_enabled`：显示通知与播放提示音开关
- `notify.fullscreen_mode` / `notify.process_mode` / `notify.processes`：全屏与进程通知规则
- `log.enabled`：是否写入文件日志
- `log.level`：日志等级（`debug` / `info` / `warn` / `error`）
- `poll`：轮询间隔、启动时运行、并发数、请求间隔与发布历史保留数量
- `update.channel`：更新渠道（`stable` / `prerelease`）
- `theme`：界面主题（`light` / `dark` / `auto`）

## 多语言与语言文件

内置语言为简体中文（源语言）与英文（`en`）。界面语言可在「设置中心 - 偏好设置 - 语言」选择「跟随系统」或任一可用语言；所选语言保存在 `<exe目录>/data/locale`，缺失或失效时回退简体中文。日志（`logs/` 下的 JSON Lines）不翻译。

新增语种只需在 `<exe目录>/locales/` 中放置语言文件：

1. 复制 `<exe目录>/locales/zh-Hans.json`（源语言）或 `<exe目录>/locales/en.json`（英文），以目标语言的 BCP 47 标签重命名，例如繁体中文 `zh-Hant.json`、日语 `ja.json`。文件名必须是合法的 BCP 47 标签（`zh-Hans`、`zh-CN` 这类写法；`zh_hans` 等非法文件名会被跳过）。
2. 翻译文件中的值；带 `{name}` 占位符的条目保留占位符名称，`@` 开头的元数据可按需同步修改（`description`、`placeholders` 类型；`en.json` 不含元数据，缺失键会回退源语言）。
3. 将文件放回 `<exe目录>/locales/`，在设置中心展开「语言」下拉框即可重新扫描，或重启应用。
4. 在该语言的选择项中选择新语言即可生效。

说明：`zh-Hans.json` 与 `en.json` 是内置语言模板，外部同名文件不会覆盖内置文案；每次展开设置中心的语言下拉框都会重新扫描语言目录，扫描失败时会弹出提示；文件名非法、JSON 损坏或缺少键位的语言文件会被跳过并记录到日志（`external language file skipped`），不影响其他语言和界面正常显示；某些未被翻译的键会回退源语言（简体中文）。`go run` 等源码运行方式下，运行时语言文件写入临时可执行文件目录的 `locales/`，不会修改仓库中的 `resources/locales/`。

## 使用说明

1. 在「我的订阅」或「订阅中心」添加订阅；粘贴项目主页或普通链接时会自动探测可用的 Atom/RSS 地址，也可直接输入 `owner/repo`（GitHub）或源地址。
2. GitHub 订阅可选择发布范围（仅稳定版/仅预发布/全部）并编辑包含/排除/版本正则过滤规则（可即时测试匹配结果）；Atom 订阅固定获取全部发布条目，不区分正式版和预发布。
3. 如需提高 GitHub API 限额，在「设置中心 - GitHub 全局配置」填写 Token；单独订阅需要不同 Token 时再单独填写。
4. 如需通过代理访问 GitHub，在「设置中心 - 网络代理」填写代理地址，例如 `http://127.0.0.1:7890` 或 `socks5h://127.0.0.1:1080`。
5. 新版本通知默认使用自绘气泡并展示 5 秒，可在「设置中心 - 通知设置」把通知方式切换为系统原生通知；气泡模式下鼠标悬停在通知牌堆上会展开卡片并暂停倒计时，点击卡片上的「查看」会打开主窗口并定位到对应订阅，点击「关闭」只移除该卡片；系统原生通知点击后同样会打开主窗口并定位到对应订阅。「通知规则」中还可设置全屏或指定进程运行时的通知模式。
6. 点击发布行查看完整发版说明并标记已读；已读发布可再次标为未读，发布列表可切换「只看未读」或搜索标题。
7. 可在「设置中心 - 数据备份与迁移」导出或导入配置与状态；导入会替换当前配置与已读记录并自动重启应用。
8. 排查问题时可在「设置中心 - 日志」把等级调为 `debug`，然后查看 `logs/latest.log`（可点击「查看日志」打开实时日志窗口或定位文件）；不需要日志时可关闭开关。

## 开发

```bash
go fix --diff ./...
go vet ./...
go build ./...
go test ./...
```

项目结构：

- `main.go`：应用入口、托盘与窗口组装
- `internal/ui`：原生界面、设置页、订阅页、通知气泡与系统原生通知
- `internal/app`：应用状态、配置操作、通知分发、更新检查与托盘
- `internal/config`：配置模型、默认值与校验
- `internal/storage`：SQLite 持久化（含窗口状态）
- `internal/watcher`：轮询、去重与通知调度
- `internal/source`：GitHub / Atom 数据源
- `internal/filter`：版本提取与稳定版过滤
- `internal/notifier`：通知消息渲染与桌面通道
- `internal/localepack`：外部语言文件扫描、回退与模板复制
- `resources/`：随打包复制到产物的资源（应用图标 `icon.png`）；`resources/locales/` 存放内置语言文件 `zh-Hans.json`（源语言）与 `en.json`（安装器与主程序共用）及 `mygo generate` 生成的访问函数 `catalog_gen.go`（打包时由 mygo 忽略 Go 源文件），打包后的语言文件直接位于产物 `locales/`。修改文案后执行 `mygo generate` 即可，无需维护另一份模板副本。
- `spec/`：功能规格文档

## 许可证

本项目基于 [GNU General Public License v3.0](LICENSE) 授权。
