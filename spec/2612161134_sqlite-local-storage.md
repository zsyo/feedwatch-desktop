# 配置与状态改用 SQLite 本地存储

## 目标

用户不希望应用向 `%APPDATA%` 写入数据（卸载时不易清理）。把配置与 seen 状态的持久化从 JSON 文件改为单个 SQLite 数据库，路径固定在**应用可执行文件所在目录下的 `data/feedwatch.db`**，随应用目录整体删除即可清理干净。

## 方案要点

- 新增 `internal/storage`（依赖 `modernc.org/sqlite`，纯 Go 无 cgo）：
  - `Open()` 用 `os.Executable()` 定位 exe 目录，创建 `data/`，打开 `data/feedwatch.db`，执行建表迁移。提供可注入路径的 `OpenAt(path)` 便于测试。
  - 配置：单个 `config` 表（`key` 主键，`value` 文本），整个 `config.Config` 以 JSON 存入一行；未找到时返回 `config.Default()`。
  - 状态：实现 `store.StateStore` 接口（`Load`/`Save` `domain.SeenState`），表 `feed_state`（etag/last_modified/last_checked/last_version）与 `seen_ids`（feed、id、seen_at），保留 `store.ErrNotFound` 首轮语义与原子写入（事务）。
  - 单连接或 WAL 以避免并发写锁；保存用事务替换 seen 数据。
- `internal/config` 退化为纯数据/默认值/校验/JSON 编解码（无文件 I/O）；移除 `DataDir`/`ConfigPath`/`StatePath`/`Load`/`Save`。
- `internal/app`：持有 `*storage.Store`，所有配置修改经其持久化；`buildTasks` 用 storage 作为状态仓库，不再调用 `config.StatePath` + `jsonfile.New`。
- `main.go`：启动时 `storage.Open()`，用 store 读取配置；退出时 `Close()`。
- 不再使用 `%APPDATA%`；旧的 `%APPDATA%/feedwatch-desktop` 目录不再读写（不做自动迁移，初版无历史数据）。
- 保留 `internal/store/jsonfile`（测试仍在用），仅主程序不再使用。

## 完成标准

- `go fix --diff ./...`、`go vet ./...`、`go build ./...`、`go test ./...` 全通过。
- 启动后数据文件出现在 exe 所在目录的 `data/feedwatch.db`，不再写入 `%APPDATA%`。
- 配置改动与 seen 状态在重启后保留；首轮静默建基线、条件请求不重复通知等行为不变。
- 按功能点 git commit。
