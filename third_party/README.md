# 本地依赖副本（patched dependencies）

这里保存了 `go.mod` 中 `replace` 指向的两个依赖副本，用于长期保留本项目对依赖的改动，避免修改 Go 模块缓存（`go clean -modcache` 或升级依赖后会丢失）。

| 目录 | 原依赖 | 改动 |
| --- | --- | --- |
| `mygo/` | `github.com/egoist/mygo v1.0.0-beta.14` | `ui/netimage/netimage.go`：图片下载并发 `workers` 由 `6` 改为 `30` |
| `mygo-player/` | `github.com/arixbit/mygo-player v0.9.4` | `network_range.go`：网络加速的分块并发读取 `rangeWorkers` 由 `6` 改为 `20` |

两个副本只做了改动本身，移除了测试二进制、文档、示例、基准与测试文件，其余源码与上游版本一致。

## 升级依赖时

1. 用新版本的模块内容替换对应目录（保留 `go.mod` / `go.sum` 以及本说明）。
2. 重新应用上表中的两处改动：
   - `mygo/ui/netimage/netimage.go` 中的 `workers`
   - `mygo-player/network_range.go` 中的 `rangeWorkers`（`https_bridge.go` 里的 `MaxConnsPerHost` 会自动跟随）
3. 把 `go.mod` 中 `replace` 的版本号更新为新版本，并执行 `go mod tidy`、`go build ./internal/...` 与 `go test ./internal/...`。
