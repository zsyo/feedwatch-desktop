# GitHub Actions 多平台安装包发布

## 目标

新增 GitHub Actions 工作流：推送 `v*` tag 时在 Windows / macOS / Linux 三个平台自动构建安装包并创建 GitHub Release。

## 方案要点

- 触发条件：`push.tags: ["v*"]`，权限 `contents: write`。
- 构建矩阵按运行环境拆分（合计覆盖 `darwin/universal,windows/amd64,windows/arm64,linux/amd64,linux/arm64`）：
  - macOS：`macos-latest`，`-platform darwin/universal`；
  - Windows：`ubuntu-latest` 安装 NSIS 后交叉构建 `-platform windows/amd64,windows/arm64`；
  - Linux：`ubuntu-latest`，`-platform linux/amd64,linux/arm64`。
- 参考 mygo 官方 GitHub Actions 文档：`actions/checkout@v7`、`actions/setup-go@v7`（`go-version-file: go.mod`）、`actions/upload-artifact@v7`、`actions/download-artifact@v8`；原生 UI 项目无需 Bun，直接用 `go tool mygo build`。
- 每个构建 job 从 tag 提取版本号与预发布标志（版本号含 `-` 即预发布），并向 `mygo build` 传 `-version`，确保安装包版本与 tag 一致；上传 dmg / setup exe / deb / rpm / tar.gz 产物。
- Release job 参考 `G:\code\rust\NetOwl\.github\workflows\release.yml`：
  - 仅 tag 触发；读取 annotated tag message 写入 `release-notes.md`（轻量 tag 不带 message，不误用 commit 说明）；
  - 用 `softprops/action-gh-release@v3` 创建/更新 Release，`files` 上传下载的产物；
  - tag 版本含 `-` 时设置 `prerelease: true`；
  - 正文上半使用 annotated tag message，下方通过 `generate_release_notes: true` 叠加自动生成变更列表与 Full Changelog 链接。

## 完成标准

- 新增 `.github/workflows/release.yml`，语法与矩阵配置完整。
- tag 版本、预发布判定、分离 release notes、三平台产物路径与 mygo 输出约定一致。
- 本地 `go fix --diff ./...` 无输出，`go vet ./...`、`go build ./...`、`go test ./...` 通过。
- 本地提交，不 push。
