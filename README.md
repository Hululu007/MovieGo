# MovieGo - 开源 TVBox 电脑版客户端

MovieGo 是一款**免费开源的 TVBox 桌面客户端（TVBox 电脑版 / TVBox PC 版）**，支持 **Windows 10/11** 与 **Linux**。软件采用原生界面搭配强大的 libmpv 播放器内核，兼容常见的 **TVBox / FongMi（猫影视）接口与多仓配置**，支持 Java、JS、Python 等类型站点，内置**点播、聚合搜索、弹幕、电视直播、豆瓣/TMDB 评分、观看历史、收藏和自动更新**，给你清爽流畅的电脑大屏观影体验。

如果喜欢本项目，麻烦点一个免费的 Star —— 没什么人用的话就不维护了。

[![GitHub Release](https://img.shields.io/github/v/release/Starry123229/MovieGo?label=下载最新版)](https://github.com/Starry123229/MovieGo/releases)
[![License](https://img.shields.io/badge/开源协议-GPL--3.0-blue.svg)](LICENSE)
[![Platform](https://img.shields.io/badge/支持平台-Windows%20%7C%20Linux-lightgrey.svg)](#下载与安装)

- [点击下载最新安装包（GitHub Releases）](https://github.com/Starry123229/MovieGo/releases)
- [提交问题反馈（Issues）](https://github.com/Starry123229/MovieGo/issues)

## 软件截图

| 首页推荐 | 片库分类 |
| :---: | :---: |
| <img src="docs/screenshots/home.png" alt="MovieGo TVBox电脑版 首页海报推荐界面截图" width="620"> | <img src="docs/screenshots/library.png" alt="MovieGo TVBox桌面客户端 片库分类筛选界面截图" width="620"> |

| 影片详情 | 在线播放与弹幕 |
| :---: | :---: |
| <img src="docs/screenshots/detail.png" alt="MovieGo 影片详情页 豆瓣评分演员表与剧集选集" width="620"> | <img src="docs/screenshots/player.png" alt="MovieGo 电脑播放器 libmpv播放与实时弹幕画面" width="620"> |

## 功能亮点

- **接口兼容广**：支持导入 TVBox 远程接口链接或本地配置文件；兼容明文/宽松 JSON、Base64、常见加密配置及图片隐写配置，遇到**多仓接口**会自动提示你选择仓库。
- **蜘蛛类型全**：支持常见 CMS 采集接口，以及 Java 蜘蛛（`csp_`）、JS、Python 脚本源（含 drpy、XPTV 等常见类型），内置 AList、Push 等常见源支持。
- **开箱即用**：安装包已自带 Java（JRE 25）和 Python 运行环境，**电脑不用单独装 Java 或 Python**就能直接用。
- **聚合搜索**：一次输入片名，同时并发搜索多个站点，哪个站点出结果就先显示哪个，还能按站点精确查找。
- **信息更丰富**：自动匹配豆瓣评分、简介、短评、演员表与相关推荐，并结合 TMDB 补全高清背景图和评分，点演员还能看个人资料。
- **播放体验好**：基于 libmpv 内核，支持硬解、倍速、全屏、画面比例切换、音轨字幕切换、自动下一集、**自动记忆片头跳过位置**，播放失败自动换线重试。
- **弹幕互动**：自动匹配电视剧/电影弹幕，支持调节弹幕开关、字号大小和显示区域。
- **看电视直播**：自动读取接口自带的直播频道，支持分组筛选、频道搜索、台标显示和多线路切换（兼容 M3U、TXT、JSON 直播源）。
- **清爽桌面体验**：支持浅色/深色主题、中文/英文界面、最小化到系统托盘；支持 GitHub 官方**签名校验自动更新**，有新版会在顶部提示。

## 下载与安装

请前往 **[Releases 发布页](https://github.com/Starry123229/MovieGo/releases)** 下载（支持 64 位 Windows 与 64 位 Linux）：

| 系统 | 推荐下载的文件 | 安装说明 |
| --- | --- | --- |
| Windows | `moviego-setup-版本号-amd64.exe` | 双击安装即可，桌面会自动生成快捷方式 |
| Windows | `moviego-版本号-windows-amd64.tar.gz` | 免安装版，解压后双击 `MovieGo.exe` 运行 |
| Linux (Ubuntu/Debian 等) | `moviego_版本号_amd64.deb` | 使用软件包安装器或 `apt` 安装 |
| Linux (Fedora/RHEL 等) | `moviego-版本号-1.x86_64.rpm` | 使用 RPM 包管理器安装 |
| Linux (通用) | `moviego-版本号-linux-amd64.tar.gz` | 解压后直接运行 `MovieGo` |

> 如果 Windows 弹出 SmartScreen「Windows 已保护你的电脑」提示，是因为软件未购买商业代码签名证书。请确认安装包是从上方 GitHub 官方 Releases 下载的，然后点击「更多信息」→「仍要运行」即可。

## 快速上手（三步开看）

> 注意：MovieGo 本身**不内置任何影片资源或接口**，第一次打开是空的是正常的，需要导入你自己的接口。

1. **导入接口**：打开软件，点击右上角的 **设置（齿轮图标）** → 左侧 **「配置源与桥接」**，把 TVBox 接口链接粘贴到「配置地址」里，点击 **「导入配置」**（也可以点「本地文件」导入电脑上的配置文件）。如果是多仓地址，在弹出的列表里挑一个仓库导入即可。
2. **开始观影**：回到 **首页** 或 **片库** 挑选影片，也可以在顶部搜索框输入片名搜索。进入影片详情页后，挑一个播放线路和集数就能看。遇到喜欢的影片点「收藏」，以后在「我的」页面就能快速找到。
3. **换接口 / 看直播 / 改设置**：
   - 想换接口：再次进入「设置 → 配置源与桥接」，在「已保存的配置」里点击另一套配置的「启用」即可一键切换。
   - 想看直播：只要你当前导入的接口里带有直播源，点击顶部的 **「直播」** 标签即可观看。
   - 个性化设置：在设置里可以调主题颜色、界面语言、音量均衡、自动下一集、弹幕样式、缓存清理和自动更新。

### 播放器快捷键

| 按键 | 作用 |
| --- | --- |
| 空格键 | 播放 / 暂停 |
| 键盘左右方向键 `←` / `→` | 快退 10 秒 / 快进 10 秒 |
| `F` | 全屏 / 退出全屏 |
| `M` | 静音 / 取消静音 |
| `D` | 开启 / 关闭弹幕 |
| `Esc` | 退出播放器返回详情页 |

## 常见问题

**Q：打开后首页空空如也，什么都没有？**
A：这是正常的，软件不带任何内置片源。请按上面「快速上手」第 1 步，在设置里导入一个有效的 TVBox 接口。

**Q：为什么「直播」页面没有频道？**
A：直播频道来自接口里的直播列表。如果你导入的接口只包含点播、没带直播源，直播页就是空的，换一个有直播源的接口即可。

**Q：点了右上角关闭（X），软件怎么还在后台？**
A：软件默认开启了「关闭按钮最小化到托盘」。鼠标移到电脑右下角托盘区找到 MovieGo 图标，右键选择退出就能彻底关闭。也可以在「设置 → 通用」里关掉这个选项。

**Q：弹幕怎么不出来？**
A：先在播放器弹幕设置里确认弹幕开关已打开。弹幕是从公共弹幕服务匹配来的，服务器繁忙或剧名差异大时可能匹配不到，稍后再试或换集试试。

**Q：我的收藏和观看记录存在哪里？换电脑能带过去吗？**
A：配置、收藏和观看记录只存在你自己电脑上（Windows 在 `%AppData%\MovieGo`，Linux 在 `~/.config/MovieGo`），重装或换电脑复制该目录即可备份恢复。

## 开发者与本地运行

项目使用 Go 语言与 [MyGO](https://github.com/egoist/mygo) 原生 UI 框架开发。想从源码运行或编译的开发者，只需安装 Go（版本见 `go.mod`）并执行：

```bash
# 下载便携 Java / Python 运行环境（Windows 平台示例，Linux 改为 linux/amd64）
bash scripts/prepare-runtimes.sh windows/amd64

# 开发模式运行（支持热重载）
go tool mygo dev

# 编译打包（Windows 示例，加 -skip-installer 可跳过生成安装包）
go tool mygo build -platform windows/amd64
```

如需在自编译版本中启用 TMDB 背景图信息，可设置环境变量 `MOVIEGO_TMDB_API_KEY`（官方安装包已内置）。完整更新记录见 [CHANGELOG.md](CHANGELOG.md)。

<details>
<summary><b>English Introduction (for non-Chinese users / 点击展开)</b></summary>

**MovieGo** is a free and open-source **TVBox desktop client for Windows and Linux**, also known as a TVBox PC client or a PC alternative to FongMi / CatVod. Built with Go, the [MyGo](https://github.com/egoist/mygo) native UI framework and **libmpv**, it plays movies, TV shows and live channels on your computer without Electron or a WebView wrapper.

**Key features:**
- Compatible with TVBox configs (URL or local file, JSON / Base64 / encrypted formats, and multi-warehouse / depot lists).
- Supports CMS endpoints, Java spiders (`csp_`), and JS / Python script sources (drpy, XPTV, etc.). Bundled JRE 25 and Python runtimes mean no extra Java/Python installation is required.
- Aggregated multi-site search, Douban ratings & reviews with TMDB artwork, watch history, favorites, and resume playback.
- Powerful playback with hardware decoding, speed control, aspect ratio, intro-skip memory, auto-next episode, automatic line failover, and danmaku (live comments).
- Live TV support for M3U / TXT / JSON playlists with channel groups, logos and multiple lines.
- Light/dark themes, Chinese & English UI, and signed auto-updates from GitHub Releases.

**How to use:** Download the `.exe` installer or `.tar.gz` (Windows) / `.deb` or `.rpm` (Linux) from the [Releases page](https://github.com/Starry123229/MovieGo/releases). MovieGo does not include any built-in video sources — after opening it, go to *Settings → Config Sources*, paste your own TVBox config URL (or import a local file), and start watching.

</details>

## 免责声明

1. MovieGo 仅是一个开源的本地播放器与接口容器，**不存储、不提供、不分发任何影视资源、下载链接或接口源**。软件内所有可播放内容均来自用户自行添加的第三方配置接口。
2. 影片介绍、海报、评分等信息来自豆瓣、TMDB 等公开网络渠道，相关版权归原权利方所有。请使用者遵守所在地区的法律法规，支持正版。
3. 本项目仅供学习与技术交流使用，请勿用于商业售卖或非法用途。因使用第三方接口产生的任何问题或纠纷，均与本项目作者无关。

## 开源协议与致谢

本项目采用 [GPL-3.0](LICENSE) 开源协议（Java 桥接部分遵循 [`bridge/LICENSE`](bridge/LICENSE)，第三方依赖说明见 [`bridge/THIRD_PARTY_NOTICES.md`](bridge/THIRD_PARTY_NOTICES.md)）。

感谢 [MyGO](https://github.com/egoist/mygo)、[libmpv](https://mpv.io/)、[mygo-player](https://github.com/arixbit/mygo-player)、TVBox / FongMi 生态、drpy 等开源项目，以及豆瓣、TMDB 提供的元数据参考。
