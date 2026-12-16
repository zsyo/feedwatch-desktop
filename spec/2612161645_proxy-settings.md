# 设置中增加代理配置

## 目标

在设置中心增加代理配置，支持 `http://` 与 `socks5h://` 代理（兼容 `https://`、`socks5://`），用于所有 GitHub / Atom 网络请求；留空表示不使用代理。

## 方案要点

- `config.HTTPConfig` 增加 `Proxy string`（JSON `proxy,omitempty`）；新增 `config.ParseProxy(raw)` 统一解析与校验代理地址：允许 http/https/socks5/socks5h，要求存在主机，返回规范化 `*url.URL`，空字符串返回 `nil`；`Config.Validate` 调用该函数校验。
- `ui.Controller` 增加 `SetProxy(string) error`；`app.App` 实现：解析校验后规范化保存到 SQLite，更新内存配置并重启 watcher 使新代理用于下一轮请求。
- `app.App` 构造源时，如果配置了代理，创建共享的 `http.Client`（克隆 `http.DefaultTransport` 并设置 `Transport.Proxy = http.ProxyURL(u)`，超时使用 `HTTPConfig.Timeout`），通过 `source.SourceSpec.Client` 注入 GitHub / Atom 源；未配置代理时保持原行为（各源自行创建默认客户端，继续遵循系统/环境默认设置）。
- 设置中心新增「网络代理」卡片：密码不适用，普通文本框 + 保存按钮，支持 Enter 保存；占位提示示例 `http://127.0.0.1:7890` / `socks5h://127.0.0.1:1080`；下方说明支持的协议以及留空直连；显示当前是否已配置及已保存的代理地址；保存成功后 toast 提示并更新状态，校验失败 toast 报错并保留输入。

## 完成标准

- 设置页可保存/清除 http 与 socks5h 代理，保存后持久化到 SQLite 并立即用于后续订阅检查。
- 非法协议或缺少主机的代理地址被拒绝并提示错误。
- 未配置代理时行为与之前一致。
- `go fix --diff ./...` 无输出，`go vet ./...`、`go build ./...`、`go test ./...` 通过；运行无崩溃。
- 本地提交，不 push。
