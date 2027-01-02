# 内置订阅源增加 Gitee/GitCode/CNB 示例

## 目标

在订阅中心内置目录中增加 Gitee、GitCode、CNB 三个平台的示例预设，展示 `sources` 中三种类型的写法，同时验证单订阅方式的内置源在现有界面与订阅逻辑下可正常工作。

## 方案要点

- `internal/catalog/presets/editors.json`：新增 `editor-notepad`（Notepad--），`sources` 为 `{"type": "gitee", "url": "cxasm/notepad--"}`，`homepage` 为 `https://gitee.com/cxasm/notepad--`。
- `internal/catalog/presets/devops.json`：
  - 新增 `devops-dbx`（DBX），`sources` 为 `{"type": "cnb.cool", "url": "dbxio.com/dbx"}`，`homepage` 为 `https://cnb.cool/dbxio.com/dbx`。
  - 新增 `devops-tubatool`（图吧工具箱），`sources` 为 `{"type": "gitcode", "url": "luolangaga/tubatool"}`，`homepage` 为 `https://gitcode.com/luolangaga/tubatool`。
- 沿用现有目录加载与 UI：无需改动 Go 代码，类型 `gitee`、`gitcode`、`cnb.cool` 已由 `config.IsReleasesSource` 与源工厂支持；单来源预设显示一个对应类型的订阅按钮。

## 完成标准

- 订阅中心「编辑器」分类出现 Notepad--，「开发与运维」分类出现 DBX 与图吧工具箱，分别提供 `订阅 Gitee`、`订阅 CNB`、`订阅 GitCode` 按钮，订阅后以对应类型与 `owner/repo` 保存并能抓取发布。
- 已有预设与数据校验测试保持通过。
- `go test -count=1 ./internal/catalog/ ./internal/ui/` 与相关构建检查通过。
