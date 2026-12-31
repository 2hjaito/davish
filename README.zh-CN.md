<div align="center">

<img src="assets/social-preview-zh.png" alt="Davish：你的 Linux 服务器桌面" width="100%">

# Davish

**你的 Linux 服务器，就是一个桌面。**<br>
终端、文件、服务、Docker、日志、cron、nginx、端口、浏览器、磁盘、登录安全、SSH 密钥、软件包和 git，全部走普通 SSH，集中在一个像操作系统一样的界面里。<br>
服务器上什么都不用装。

[![Stars](https://img.shields.io/github/stars/2hjaito/davish?color=f6cf8f)](https://github.com/2hjaito/davish/stargazers)
[![Downloads](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2F2hjaito%2Fdavish%2Fstats%2Fdownloads.json)](https://github.com/2hjaito/davish/releases)
[![Release](https://img.shields.io/github/v/release/2hjaito/davish?color=0a64d8)](https://github.com/2hjaito/davish/releases/latest)
[![CI](https://github.com/2hjaito/davish/actions/workflows/ci.yml/badge.svg)](https://github.com/2hjaito/davish/actions/workflows/ci.yml)
![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux%20%7C%20Android%20%7C%20iOS-6b7180)
![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
![Svelte](https://img.shields.io/badge/Svelte-5-FF3E00?logo=svelte&logoColor=white)
[![Discord](https://profilyze.vercel.app/api/badge/social?platform=discord&value=Join+The+Code+Well&theme=outline)](https://discord.com/invite/eG5txdWaqr)

[English](README.md) · [Tiếng Việt](README.vi.md) · **简体中文** · **[davish.app](https://davish.app/zh/)**

<p align="center">
  <img src="assets/demo.webp" alt="Davish 演示：在服务器之间切换、Files 中的操作环、在查看器中打开图片和视频、显示 git 分支的终端提示符、Git 历史、把数据库表导出到服务器并在编辑器中打开、在浏览器中打开服务器上的网站、Docker 和桌面小组件，全部走 SSH" width="800">
</p>

<p align="center">
  <img src="assets/mobile.jpg" alt="手机应用：服务器主屏幕（小组件与 Dock）、在 tmux 中运行且带附加键的终端、带日志的失败服务，以及文件" width="800">
  <br><sub>Davish 手机版（Android 与 iOS）：[安装](#安装)。</sub>
</p>

</div>

## 为什么选择 Davish

- **打开就能用。** 没有登录页，也没有 Web 面板：Davish 用你的 SSH 密钥连上你上次使用的服务器，直接进入它的桌面。服务器上不会多出任何监听服务，所以不需要额外开放或保护新的端口。
- **无 Agent。** Davish 只需要 `sshd` 和 SFTP。所有操作都从你的电脑通过 SSH 完成，不会往服务器上复制、安装或留下任何东西。
- **每条命令都看得见。** 任何有破坏性的操作（停止服务、删除文件、重启容器、替换 crontab）在执行前都会显示完整的命令。命令日志记录了 Davish 代你执行过的所有操作，并能把更改导出为可阅读、可重放的 shell 脚本。
- **密码只存在钥匙串里。** 密码和私钥口令只保存在系统钥匙串中。`sudo` 密码从不保存：需要 root 时，Davish 每个会话只询问一次，只保存在内存中，闲置 15 分钟后自动忘记，并通过 stdin 交给 sudo；你也可以自己在终端中运行命令。
- **离开时自动锁定。** 独立的锁屏密码，macOS 上支持 Touch ID；电脑唤醒、空闲一段时间或按 `⌘L` 时锁定。锁定期间会话照常运行，但解锁前不会向服务器发送任何操作。
- **多台服务器，一个桌面。** 每台服务器是一个工作区（`⌘1`…`⌘9`），各自记住自己的窗口。拖动文件即可在服务器之间复制。为服务器加上标签（`prod`、`staging`…）和分组，红色的 `prod` 始终显示在屏幕上，服务器按文件夹排列。
- **自动更新。** 有新版本时会显示更新内容，可选择更新、稍后或跳过此版本；Davish 自动下载、校验签名并重启到新版本，无需重新安装。
- **简体中文、英文、越南文、西班牙文、德文、韩文、法文或俄文界面。** 在设置中选择语言；首次启动时跟随系统语言。中文翻译刚刚加入，欢迎在 [Issues](https://github.com/2hjaito/davish/issues) 中指出不通顺的地方。
- **直接使用你的 `~/.ssh/config` 和 Ansible inventory。** 一次导入其中的主机，包括密钥、`ProxyJump` 和 `ProxyCommand`，也可以一次导入整个 Ansible 分组；Davish 只读取这些文件。堡垒机后面的服务器会经由堡垒机连接，每一跳都单独校验主机密钥，整条链路断开后会自动重连。
- **带着你的配置走。** 把服务器、分组和标签导出到一个用口令加密的文件，再导入另一台电脑，无需账号，也无需中间服务器。导入会先精确列出将添加、更新或删除的内容，确认后才会改动；密码和私钥绝不会写入文件。

## 功能

**服务器上**

- [终端](FEATURES.md#terminal)：多标签（可拖动排序）、可打开本机的各个 shell、GPU 渲染、配色方案、可选的 powerline 提示符
- [常用命令](FEATURES.md#saved-commands)：保存常用命令，一键输入到终端，或在提示符输入 `;` 直接挑选
- [命令日志](FEATURES.md#command-log)：Davish 运行过的每条命令，可导出为通过 ssh 重放这些更改的脚本
- [文件](FEATURES.md#files)：Finder 风格的 SFTP，拖放上传下载，跨服务器复制，在服务器上按文件名和内容搜索，按住文件拖动即弹出环形操作菜单，带预览的详细信息面板、文件夹大小、在终端中运行脚本
- [仅 SFTP](FEATURES.md#sftp-only)：只允许 SFTP 的主机账户同样连接，打开文件，不打开 shell
- [编辑器](FEATURES.md#editor)：基于 CodeMirror，原子保存、自动备份，可自定义
- [日志](FEATURES.md#logs)：journal、日志文件和容器日志，实时查看，并可在服务器上搜索全部历史
- [监控](FEATURES.md#monitor)：CPU、内存、磁盘、网络、GPU（NVIDIA、AMD、Intel）、进程，支持 Linux、Windows 和 FreeBSD 服务器；连接服务器之前显示本机的数据
- [所有服务器](FEATURES.md#all-servers)：在一个窗口里查看所有服务器的状态和告警（按分组文件夹排列，可按状态、分组或标签筛选）、每台服务器对外提供什么的地图，以及在多台服务器上运行同一条命令（每台一个终端标签页）

**服务与应用**

- [服务](FEATURES.md#services)：systemd 单元、状态、journal
- [Docker](FEATURES.md#docker)：每个 compose 项目一张卡片（也可切换为表格）、镜像与镜像层、数据卷
- [Cron](FEATURES.md#cron)：用自然语言描述的定时任务，任务失败时发消息提醒
- [通知](FEATURES.md#notify)：从 cron 任务、部署和你自己的脚本向 Telegram、Zalo Bot、Discord、企业微信、ntfy 或 webhook 发送消息；一个小小的 sh 脚本，不在后台运行
- [Web 服务器](FEATURES.md#nginx)：nginx 站点管理，重载前先执行 `nginx -t`，TLS 证书到期提醒；Apache 和 Caddy 可测试与重载，Apache 站点可启用/停用；OpenLiteSpeed 只读
- [软件包](FEATURES.md#packages)：优先显示安全更新，运行时管理；缺少 Docker、nginx、git 或数据库时一键给出安装命令
- [数据库](FEATURES.md#database)：MariaDB/MySQL、PostgreSQL、MongoDB 和 SQLite；查找、创建、导出与恢复、在标签页中打开数据表，MongoDB 登录信息保存在钥匙串
- [Ollama](FEATURES.md#ollama)：在容器和服务器上查找 Ollama，查看、拉取、更新和删除模型，并可在试用中与模型对话
- [Git](FEATURES.md#git)：状态、差异、提交图、fetch 和 pull
- [桌面快捷方式](FEATURES.md#desktop-shortcuts)：把 `deploy.sh` 拖到桌面，双击运行，可随时停止

**网络与安全**

- [端口与隧道](FEATURES.md#ports--tunnels)：监听中的端口，隧道到 `127.0.0.1`
- [浏览器](FEATURES.md#browser)：在 Davish 里直接打开服务器上的 `localhost:3000`
- [磁盘](FEATURES.md#disk)：用目录树查看空间去向，说明哪些没能统计及原因，可删除和清理
- [安全](FEATURES.md#security)：按小时和按 IP 统计的失败登录、被尝试的用户、当前会话、fail2ban，以及 ufw：添加和删除规则、开启或关闭
- [SSH 密钥](FEATURES.md#ssh-keys)：authorized_keys、部署密钥、本机密钥
- [Users](FEATURES.md#users)：带自己密钥的真实账户，逐项开启权限（文件夹、服务、nginx、cron、Docker、sudo），用链接或二维码邀请他人；对方的密钥从不离开其设备
- [Davish Access](FEATURES.md#davish-access)：用你的设备签发的 SSH 证书，让别人只读访问几个小时，无需交出任何密码或密钥
- [~/.ssh/config、Ansible 与 ProxyJump](FEATURES.md#sshconfig-ansible-and-proxyjump)：从 ssh config、INI inventory、PuTTY、Tabby、Voltius 或 FinalShell 导入主机，经由堡垒机连接
- [导出与导入配置](FEATURES.md#export-and-import-your-setup)：把服务器、分组和标签放进一个加密的 `.davish` 文件，改动前先预览
- [AI 助手 (MCP)](FEATURES.md#ai-agents-mcp)：让 Claude Code、Codex 或 Cursor 以只读方式查看你允许的服务器，每条命令都记录在命令日志中
- [AI 助手对话](FEATURES.md#assistant)：在 Davish 内用聊天询问服务器；你自己的 Claude Code 用同样的只读工具读取，无需 API 密钥

**桌面**

- [Spotlight 与 Launchpad](FEATURES.md#spotlight--launchpad)：按 `⌘K` 打开任何东西，所有应用按分组排列
- [菜单栏与帮助](FEATURES.md#menu-bar-and-help)：所有命令和快捷键，每个应用都有 `?` 帮助，以及可选择启动时打开什么
- [应用锁](FEATURES.md#app-lock)：Touch ID 或密码，唤醒时锁定
- [更新](FEATURES.md#updates)：一键更新到新版本，校验签名
- [浅色与深色](FEATURES.md#light-and-dark)：跟随系统，或手动选择
- [语言](FEATURES.md#language)：简体中文、英文、越南文、西班牙文、德文、韩文、法文或俄文

<table>
  <tr>
    <td><img src="assets/screenshots/en/git.jpg" alt="Git 提交图"></td>
    <td><img src="assets/screenshots/en/docker-images.jpg" alt="Docker 镜像"></td>
  </tr>
  <tr>
    <td><img src="assets/screenshots/en/browser.jpg" alt="在 Davish 里打开服务器上的 Web 应用"></td>
    <td><img src="assets/screenshots/en/security.jpg" alt="按 IP 统计的失败登录"></td>
  </tr>
</table>

**[每个应用的详细说明和截图（英文）→](FEATURES.md)**

> 截图使用的是浏览器预览中的演示数据。

## 安装

每个 [Release](https://github.com/2hjaito/davish/releases) 都附带 macOS（通用版）、Windows 和 Linux 的安装包。也可以用包管理器安装：

```sh
brew install --cask daeviz/davish/davish      # macOS（Homebrew 7：若先执行 `brew tap`，还需 `brew trust daeviz/davish`）
scoop bucket add davish https://github.com/daeviz/scoop-davish && scoop install davish   # Windows
sudo apt install ./Davish-…-linux-amd64.deb   # Debian、Ubuntu（先下载 .deb）
```

- **macOS 12 或更高版本。** 打开 `Davish-…-macos-universal.pkg` 安装到"应用程序"。应用暂未签名，首次打开会被 macOS 拦截：点击 **完成**，然后打开 **系统设置 → 隐私与安全性**，在关于 Davish 的那一行点击 **仍要打开**（如果 `Davish.app` 也被拦截，再操作一次）。也可以对文件执行 `xattr -dr com.apple.quarantine`。
- **Windows 10 或更高版本。** 运行 `Davish-…-windows-amd64-setup.exe`，ARM 电脑（骁龙）请运行 `Davish-…-windows-arm64-setup.exe`；安装程序只为当前用户把 Davish 安装到 `%LOCALAPPDATA%\Programs\Davish`，无需管理员权限，因此可以自动更新；如果缺少 WebView2 运行时会自动安装。Windows SmartScreen 可能提示未知发布者：选择 **更多信息** → **仍要运行**。
- **Linux**，需要 GTK 3 和 WebKitGTK 4.1。窗口使用 GPU 绘制，这是 WebKitGTK 自己的默认设置；但在 NVIDIA 专有驱动上，经过测试之前 GPU 仍保持关闭。想试的话，用 `DAVISH_WEBVIEW_GPU=always` 启动 Davish（Davish 会设置 `WEBKIT_DISABLE_DMABUF_RENDERER=1`，这是解决该驱动下窗口空白的常用办法，除非你自己已设置），并在 [#185](https://github.com/2hjaito/davish/issues/185) 告诉我们结果。在没有 GPU 驱动的机器上（虚拟机、容器），Davish 会设置 `WEBKIT_DISABLE_DMABUF_RENDERER=1`（除非你自己已设置）：那里 WebKitGTK 用 CPU 绘制，这样滚动和拖动窗口会流畅得多。任何机器上如果窗口空白或闪烁，请用 `DAVISH_WEBVIEW_GPU=never` 启动；应用日志（`~/.cache/davish/logs`）中的 `linux webview gpu` 一行会说明所选模式及原因。
- **免安装。** `.zip`（macOS、Windows）和 `.tar.gz`（Linux）解压到任意位置（包括 U 盘）即可运行。服务器列表和设置仍保存在用户目录中（`~/.config/davish`、`~/Library/Application Support/davish` 或 `%AppData%\davish`），不在应用旁边。
- **Android 8 或更高版本（预览版）。** 在手机上打开 `Davish-…-android.apk`；Android 会询问一次是否允许从浏览器或文件管理器安装。应用不在 Google Play 上。同样的服务器、终端、Services、Docker、日志和小组件，按手机重新排布；已保存的密码存放在 Android Keystore 中，可用指纹解锁。要确认 APK 来自本项目，`apksigner verify --print-certs` 显示的证书 SHA-256 应与发布说明中的一致。新的 APK 只有签名相同才能覆盖安装旧版本。
- **iPhone，iOS 16 或更高版本（预览版，需自行构建）。** 暂未上架 App Store。可以用 Sideloadly、AltStore 等侧载工具以你自己的 Apple ID 为 `Davish-…-ios-unsigned.ipa` 签名并安装，或用 Xcode 构建：见 [mobile/README.md](mobile/README.md#ios-build-it-yourself)。已保存的密码存放在 iOS 钥匙串中，可用面容 ID 或触控 ID 解锁；由于 iOS 不允许应用安装其他应用，检查更新时会打开发布页面。

### 服务器需要什么

| 功能 | 要求 |
|---|---|
| 全部功能 | 带 SFTP 子系统的 OpenSSH 服务器 |
| 仅 SFTP | SFTP 子系统即可，不需要 shell（`ForceCommand internal-sftp` 就够了） |
| 服务、日志（journal） | systemd；读取系统日志需要用户在 `adm` 或 `systemd-journal` 组中 |
| Docker | `docker` 命令行；用户在 `docker` 组中（缺少时 Davish 会给出安装命令） |
| Ollama | SSH 允许端口转发（`AllowTcpForwarding`，默认开启） |
| Cron | `crontab` |
| Web 服务器 | 使用 `sites-available` / `sites-enabled` 或 `conf.d` 的 nginx；Apache 和 Caddy（测试、重载，Debian/Ubuntu 上的 Apache 站点）；OpenLiteSpeed 只读 |

需要 root 的操作（停止系统服务、编辑属于 root 的文件）会先显示确切的命令，然后通过 `sudo` 运行（每个会话只询问一次密码），或交给一个已输入 `sudo` 命令的终端。没有任何操作会悄悄以 root 运行，可能把你锁在服务器外的操作仍只在终端中进行。

## 键盘快捷键

| 快捷键 | 操作 |
|---|---|
| `⌘K` | Spotlight |
| `⌘1` … `⌘9` | 切换服务器工作区 |
| `⌘W` · `⌘M` | 关闭 · 最小化窗口 |
| `⌘,` | 设置 |
| `⌘S` | 在编辑器中保存 |
| `⌘F` · `⌘[` · `⌘]` · `⌘↑` | 文件：搜索、后退、前进、上一级 |
| `⌘U` · `⌘D` | 文件：上传、下载 |
| `⌘⌥S` | 文件：把选中的内容复制到另一台服务器 |
| `⌘⌥L` | 传输窗口 |

在 Windows 和 Linux 上用 `Ctrl` 代替 `⌘`。在终端里，`Ctrl` 快捷键会交给 shell。

## 从源码构建

需要：Go 1.27+、Node.js LTS、[Wails](https://wails.io) v2.17（`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2`，然后运行 `wails doctor`）、golangci-lint v2，集成测试还需要 Docker。Linux 上另需 `libgtk-3-dev` 和 `libwebkit2gtk-4.1-dev`（构建时加 `-tags webkit2_41`）。

```bash
make frontend-install   # 仅首次
wails dev               # 热重载运行
wails build             # 打包到 build/bin/
```

### 测试

```bash
make check              # go vet、golangci-lint、go test、svelte-check、eslint、prettier、vitest

make sshd-up            # 在 Docker 中启动两台临时 SSH 服务器（127.0.0.1:2222 和 :2223）
make test-integration   # 对它们运行真实的 SSH、SFTP、systemd、Docker、cron 和 nginx 测试
make sshd-down
```

集成测试只会连接 `test/sshd/` 中的容器，绝不会连接真实服务器。

## 技术栈

| 层 | 技术 |
|---|---|
| 后端 | Go · Wails v2 · `golang.org/x/crypto/ssh` · `pkg/sftp` · `go-keyring` |
| 前端 | Svelte 5（runes）· TypeScript strict · Vite |
| 组件 | xterm.js · CodeMirror 6 · 图标来自 [davi-icons](https://github.com/2hjaito/davi-icons) |

## 更新日志

见 [CHANGELOG.md](CHANGELOG.md)。

## 支持 Davish

Davish 免费且开源。如果它对你有帮助，可以通过 [GitHub Sponsors](https://github.com/sponsors/2hjaito) 支持它的开发，或者给仓库点个 Star、推荐给朋友。

## 许可证

Davish 是基于 [GNU 通用公共许可证 v3.0](LICENSE) 的自由软件。贡献代码需要签署[贡献者许可协议](CLA.md)，详见 [CONTRIBUTING.md](CONTRIBUTING.md)。Davish 的名称和标志不在许可证范围内：见 [TRADEMARKS.md](TRADEMARKS.md)。

## 代码签名与隐私

Windows 和 macOS 版本目前尚未进行代码签名，因此首次打开时系统会发出警告（见上文安装部分）。发布文件只由本仓库的 GitHub Actions 构建，应用内更新会在安装前校验带签名的校验和列表。Davish 不发送任何遥测数据：见 [CODE_SIGNING.md](CODE_SIGNING.md)。

如果 davish 帮你节省了时间，在 GitHub 上点个 ⭐ 会很有帮助！

## Star 历史

<a href="https://www.star-history.com/?repos=2hjaito%2Fdavish&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=2hjaito/davish&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=2hjaito/davish&type=date&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=2hjaito/davish&type=date&legend=top-left" />
 </picture>
</a>

## 贡献者

感谢每一位提交 pull request 的人。想加入？请先阅读 [CONTRIBUTING.md](CONTRIBUTING.md)。

<a href="https://github.com/2hjaito/davish/graphs/contributors">
  <img alt="贡献者" src="https://contrib.rocks/image?repo=2hjaito/davish" />
</a>
