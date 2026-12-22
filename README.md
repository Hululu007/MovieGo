# MovieGo

MovieGo 是一个基于 [MyGO](https://github.com/egoist/mygo) 原生 UI 的 TVBox 兼容桌面影视客户端，支持 Windows 与 Linux。

## 功能

- 配置导入：支持远程 URL 与本地文件，兼容明文 JSON、宽松 JSON（注释、单引号、无引号键与裸值）、Base64、`**` 标记 Base64、AES(2423) 加密配置，以及仓库列表（多仓）选择；GitHub / Gitee / GitLab 页面地址会自动转为 raw 下载地址。
- 站点浏览：CMS JSON / XML 接口、`type: 4` HTTP 站源，以及通过内置 Java 桥接运行的 TVBox Spider（`type: 3`、`csp_*` 及 jar 蜘蛛）。
- 搜索、详情、多线路 / 多剧集切换、播放历史、收藏与续播；首页提供「继续观看」，详情页可一键搜索其他站点；详情页提供背景海报与点击海报查看大图。
- 分类筛选：CMS 站源的分类筛选条件会显示为筛选条，按 `f`（type 1）或 `ext`（type 4）下发。
- 搜索结果按标题相关度排序（精确匹配优先，其次为去除年份 / 清晰度标签后的匹配、前缀匹配与包含匹配），并按片名聚合：同一站点的同名重复结果合并为一条，跨站点同片聚合为多片源卡片，点击可弹出片源选择。
- 直播：支持配置中的 `lives` 直播源，也支持在直播页填写自定义 M3U / TXT / JSON 直播源，支持分组、频道搜索与播放；多个直播源并发加载，频道列表分页渲染（每批 120 个，可加载更多）。
- 播放器：使用 [mygo-player](https://github.com/arixbit/mygo-player) 内嵌 libmpv（LGPL-2.1+）播放，支持硬解、自定义请求头（User-Agent / Referer 等）、0.5x–3.0x 倍速、音量、静音、全屏、可开关的自动下一集；缓冲时显示缓冲网速与已缓冲时长，进度条显示缓冲区间。
- 设置弹窗：通用（语言默认中文，可选跟随系统 / English / 中文；外观跟随系统 / 浅色 / 深色）、播放（音量均衡、自动下一集）、缓存（本地缓存上限与清除缓存）、实验性功能（暂留占位）、更新（自动下载并安装、当前版本与检查更新）；配置源管理放在「配置源与桥接」弹窗中（Java 桥接自动运行，不显示状态与重启按钮）。
- 更新：集成 MyGO 内置签名更新服务；打包并配置更新源后可检查、下载与安装更新，未配置更新源的开发构建会提示未启用在线更新功能。

## 目录结构

- `main.go`：应用入口与窗口创建。
- `internal/app/`：界面与交互逻辑（首页、搜索、直播、详情、播放器、历史、收藏、设置）。
- `internal/moviego/`：配置解析、CMS / type 4 请求、Java 桥接、直播清单解析、搜索排序、站点服务。
- `internal/store/`：本地配置、历史、收藏存储。
- `bridge/`：Java 桥接服务源码、依赖与构建脚本（`build.sh` / `build.ps1`）。
- `resources/bridge/`：已构建的桥接运行时（`companion-service.jar` 及依赖）。

## 运行环境

- Go 1.27+（使用 `go tool mygo` 构建）。
- Java 25+：运行时需要可用的 JRE / JDK（用于 Java 桥接）。未内置 JRE 时从系统 `java` 查找。
- 构建时需能访问网络以下载 libmpv 桌面库（由 mygo 根据 mygo-player 的插件清单自动下载并打包；也可通过 `MYGO_NATIVE_MPV=/绝对路径/libmpv.so`（Linux）或 `mpv-2.dll`（Windows）指定本地库）。

## 构建

```bash
# 同时构建 Linux 与 Windows 版本
go tool mygo build -platform linux/amd64,windows/amd64

# 发布构建：从本机环境变量或 ~/.bashrc 读取 TMDB key，混淆后注入二进制
./build-release.sh
# 指定平台：
./build-release.sh windows/amd64
```

产物位于 `build/linux-amd64/` 与 `build/windows-amd64/`（包含可执行文件、资源及对应平台的 libmpv 库）。

TMDB key 不会写入仓库源码：未注入时程序在运行时从进程环境变量或本机持久化配置（`~/.config/environment.d/*.conf`、`~/.bashrc` 等）读取；使用 `./build-release.sh` 发布构建时，key 会经 Base64+反转混淆后编入二进制（避免明文被字符串搜索直接看到；客户端混淆不等同于加密，若需真正保密应使用服务端代理），用户安装后即可直接使用 TMDB 功能。

开发调试：

```bash
go tool mygo dev
```

### 重新构建 Java 桥接

仅在修改 `bridge/` 源码或依赖后需要：

```bash
./bridge/build.sh        # Linux / macOS
# 或 Windows PowerShell: ./bridge/build.ps1
```

产物直接输出到 `resources/bridge/`，随后重新执行 `go tool mygo build` 即可打包。

## 数据目录

- 配置、历史、收藏、设置：`~/.moviego`（可用环境变量 `MOVIEGO_DATA_DIR` 覆盖）。
- 海报与图片本地缓存：系统缓存目录下的 `mygo-netimage`（Linux 通常为 `~/.cache/mygo-netimage`，可用 `MOVIEGO_CACHE_DIR` 覆盖）；超过设置的上限时会自动清理较旧的文件。
- 桥接缓存与日志：`~/.moviego_companion`；桥接日志位于数据目录 `logs/bridge.log`。
- 开发时可用 `MOVIEGO_BRIDGE` 指定桥接目录，默认从资源目录 `bridge/` 或可执行文件同级目录查找。

## 测试

```bash
go test ./...
go test ./internal/app -run TestInteractions -v
```

预览图渲染测试（可选，需要 GTK4 环境）：

```bash
MOVIEGO_PREVIEW=1 go test ./internal/app -run TestPreviewScreens -v
```

在线站点测试（按需开启，会访问公开配置源）：

```bash
LIVE_SOURCES=1 go test ./internal/moviego -run TestLiveSources -v
LIVE_BRIDGE=1 go test ./internal/moviego -run TestLiveBridge -v -timeout 600s
LIVE_PLAY=1 go test ./internal/app -run TestLiveLibmpvPlay -v -timeout 600s
```

## 说明与限制

- 仅使用 mygo-player 的 libmpv 播放器，不包含其他播放引擎。
- 直播仅解析标准 M3U / TXT / JSON 清单与直链，不包含 EPG 节目单、回看与录制；不支持的地址会在直播页给出提示，不影响其他频道。
- 仅提供脚本文件（`.js` / `.py` / `.php`）且无法由桥接加载的蜘蛛站点会提示不支持，不影响其他站点。
- `type: 4` 站源依赖其 HTTP 播放接口（`play` / `flag` / `extend`），需要站源本身可用。
- `parse: 1` 的解析接口支持 JSON 解析与基础网页兜底解析，不包含完整的网页脚本嗅探逻辑。
- 部分蜘蛛站点需要登录或无可用直链，播放会给出对应提示。

## 第三方组件

- 播放器：`github.com/arixbit/mygo-player`（内嵌 libmpv，LGPL-2.1-or-later），其 `THIRD_PARTY_LICENSES.md` 随模块提供；分发二进制时请遵守 libmpv 的 LGPL 动态链接与替换库要求。
- Java 桥接依赖及其许可证清单见 `bridge/THIRD_PARTY_NOTICES.md` 与 `bridge/LICENSE`。
- UI 框架：`github.com/egoist/mygo`。
