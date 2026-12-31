<div align="center">

<img src="assets/social-preview.png" alt="Davish: a desktop for your Linux servers" width="100%">

# Davish

**A desktop for your Linux servers.**<br>
Terminal, files, services, Docker, logs, cron, nginx, ports, a browser, disk, login security, SSH keys, packages and git over plain SSH, in one place that feels like an operating system.<br>
Nothing to install on the server.

[![Stars](https://img.shields.io/github/stars/2hjaito/davish?color=f6cf8f)](https://github.com/2hjaito/davish/stargazers)
[![Downloads](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2F2hjaito%2Fdavish%2Fstats%2Fdownloads.json)](https://github.com/2hjaito/davish/releases)
[![Release](https://img.shields.io/github/v/release/2hjaito/davish?color=0a64d8)](https://github.com/2hjaito/davish/releases/latest)
[![CI](https://github.com/2hjaito/davish/actions/workflows/ci.yml/badge.svg)](https://github.com/2hjaito/davish/actions/workflows/ci.yml)
![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux%20%7C%20Android%20%7C%20iOS-6b7180)
![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
![Svelte](https://img.shields.io/badge/Svelte-5-FF3E00?logo=svelte&logoColor=white)
[![Discord](https://profilyze.vercel.app/api/badge/social?platform=discord&value=Join+The+Code+Well&theme=outline)](https://discord.com/invite/eG5txdWaqr)

**English** · [العربية](README.Ar-SA.md) · [Tiếng Việt](README.vi.md) · [简体中文](README.zh-CN.md) · **[davish.app](https://davish.app)**

<p align="center">
  <img src="assets/demo.webp" alt="Davish demo: switching between servers, the action ring in Files, a picture and a video in the Viewer, the Terminal prompt with its git branch, the Git history, a database table exported to the server and opened in Editor, a site on the server in Browser, Docker, and desktop widgets, all over SSH" width="800">
</p>

<p align="center">
  <img src="assets/mobile.jpg" alt="The phone app: a server's home screen with widgets and a Dock, the Terminal in tmux with a row of extra keys, a failed service with its log, and Files" width="800">
  <br><sub>Davish on Android and iOS: [install](#install).</sub>
</p>

</div>

## Why Davish

- **Open it and you're in.** No login screen, no web panel: Davish connects to the server you used last with your SSH key and puts you on its desktop. Nothing extra listens on the server, so there is no new port to open or protect.
- **Agentless.** Davish only needs `sshd` and SFTP. Everything runs from your machine over SSH; nothing is copied to, installed on or left behind on the server.
- **You see every command.** Anything destructive (stop a service, remove a file, restart a container, replace a crontab) shows the exact command before it runs. The command log records everything Davish ran on your behalf, and exports the changes as a shell script you can read and run again.
- **Secrets stay in your keychain.** Passwords and passphrases live only in the OS keychain. A `sudo` password is never saved: when root is needed, Davish asks for it once per session, keeps it in memory only, forgets it after 15 minutes unused and hands it to sudo on stdin, or you run the command in a terminal yourself.
- **Locks when you step away.** A lock password of its own, Touch ID on macOS; it locks when the machine wakes, after idle time or with `⌘L`. Sessions keep running behind the lock, but nothing reaches a server until you unlock.
- **Many servers, one desktop.** Each server is a workspace (`⌘1`…`⌘9`) that remembers its own windows. Copy files between servers by dragging them. Give a server a tag (`prod`, `staging`…) and a group, so a red `prod` stays on screen and servers sit in folders.
- **Updates itself.** A new version shows its changes with Update, Later and Skip this version; Davish downloads it, checks its signature and restarts into it. No reinstalling.
- **English, Vietnamese, Simplified Chinese, Spanish, German, Korean, French or Russian.** Pick the language in Settings; the first time, Davish follows your system's. Arabic is also available as a preview, with a right-to-left layout and English fallback for untranslated text. Brazilian Portuguese is a preview too: it was translated by an AI and has not been reviewed by a professional translator. Spanish corrections are welcome in [#124](https://github.com/2hjaito/davish/issues/124).
- **Your `~/.ssh/config` works, and so does your Ansible inventory.** Import their hosts in one go, keys, `ProxyJump` and `ProxyCommand` included, a whole Ansible group at a time; Davish only reads the files. Servers behind a bastion connect through it, each hop with its own host key check, and the whole chain reconnects on its own.
- **Take your setup with you.** Export your servers, groups and tags to one file sealed with a passphrase and import it on another computer, no account and no server in between. Import shows exactly what it will add, update or remove before it changes anything; passwords and private keys never go in the file.

## Features

**On the server**

- [Terminal](FEATURES.md#terminal): tabs you drag to reorder, the shells of this computer too, GPU rendering, color schemes, an optional powerline prompt
- [Saved commands](FEATURES.md#saved-commands): your frequent commands, typed into Terminal in one click, or type `;` at the prompt to pick one
- [Command log](FEATURES.md#command-log): every command Davish ran, exported as a script that runs the changes again over ssh
- [Files](FEATURES.md#files): Finder-style SFTP, drag and drop, copy between servers, search names and contents on the server, hold a file for a ring of actions, a details pane with a preview, folder sizes, run a script in Terminal
- [SFTP-only servers](FEATURES.md#sftp-only): a hosting account that allows only SFTP connects the same way, and opens Files with no shell
- [Remote Desktop](FEATURES.md#remote-desktop): an RDP server opens the computer's own client, with the password kept in the keychain
- [Editor](FEATURES.md#editor): CodeMirror with atomic saves, backups and options
- [Logs](FEATURES.md#logs): journal, files and containers, live, and search their whole history on the server
- [Monitor](FEATURES.md#monitor): CPU, memory, disks, network, GPUs (NVIDIA, AMD, Intel), processes, on Linux, Windows and FreeBSD servers, and this computer's own until a server is connected
- [All servers](FEATURES.md#all-servers): every server's health and alerts in one window, in folders by group and filtered by state, group or tag, a map of what each one serves, and one command run on several servers, a terminal tab each

**Services and apps**

- [Services](FEATURES.md#services): systemd units, status, journal
- [Docker](FEATURES.md#docker): one card per compose project (or a table), images and layers, volumes
- [Cron](FEATURES.md#cron): schedules in plain words, a message when a job fails
- [Notify](FEATURES.md#notify): messages to Telegram, Zalo Bot, Discord, WeCom, ntfy or a webhook from cron jobs, deploys and your own scripts; a small sh script, nothing running in the background
- [Web server](FEATURES.md#nginx): nginx sites, `nginx -t` before reload, TLS expiry; Apache and Caddy tested and reloaded, Apache sites on and off; OpenLiteSpeed read only
- [Packages](FEATURES.md#packages): updates with security fixes first, runtimes; one-click install command when Docker, nginx, git or a database is missing
- [Database](FEATURES.md#database): MariaDB/MySQL, PostgreSQL, MongoDB and SQLite; find, create, dump and restore, tables open in tabs, MongoDB login kept in the keychain
- [Ollama](FEATURES.md#ollama): find Ollama in containers and on the server, list, pull, update and delete models, and a playground to chat with one
- [Git](FEATURES.md#git): status, diffs, commit graph, fetch and pull
- [Shortcuts](FEATURES.md#desktop-shortcuts): drag `deploy.sh` onto the desktop, double-click to run, with a stop button

**Network and security**

- [Ports & tunnels](FEATURES.md#ports--tunnels): listening ports, tunnels to `127.0.0.1`
- [Browser](FEATURES.md#browser): open the server's `localhost:3000` inside Davish
- [Disk](FEATURES.md#disk): where the space goes as a tree, what could not be measured and why, delete and clean up
- [Security](FEATURES.md#security): failed logins per hour and by address, users targeted, open sessions, fail2ban, and ufw: add and delete rules, turn it on or off
- [SSH keys](FEATURES.md#ssh-keys): authorized_keys, deploy keys, your own keys
- [Users](FEATURES.md#users): real accounts with their own key, rights you switch on one by one (folders, services, nginx, cron, Docker, sudo), invite someone by link or QR code; their key never leaves their device
- [Davish Access](FEATURES.md#davish-access): let someone in for a few hours, view only, with an SSH certificate your device signs; no password or key shared
- [~/.ssh/config, Ansible and ProxyJump](FEATURES.md#sshconfig-ansible-and-proxyjump): import hosts from ssh config, an INI inventory, PuTTY, Tabby, Voltius or FinalShell, connect through a bastion
- [Export and import your setup](FEATURES.md#export-and-import-your-setup): servers, groups and tags in one encrypted `.davish` file, with a preview before anything changes
- [AI agents (MCP)](FEATURES.md#ai-agents-mcp): let Claude Code, Codex or Cursor read the servers you allow, read-only, with every command in the command log
- [Assistant](FEATURES.md#assistant): ask about a server in a chat inside Davish; your own Claude Code reads it with the same read-only tools, no API key

**The desktop**

- [Spotlight & Launchpad](FEATURES.md#spotlight--launchpad): open anything with `⌘K`, every app by group
- [Menu bar and help](FEATURES.md#menu-bar-and-help): every command and shortcut, a `?` on each app, and your choice of what opens at start
- [App lock](FEATURES.md#app-lock): Touch ID or a password, locks on wake
- [Updates](FEATURES.md#updates): one click to a new version, signature checked
- [Light and dark](FEATURES.md#light-and-dark): follows your system, or pick one
- [Language](FEATURES.md#language): English, Vietnamese, Simplified Chinese, Spanish, German, Korean, French, Russian, Brazilian Portuguese (preview) or Arabic (preview)

<table>
  <tr>
    <td><img src="assets/screenshots/en/git.jpg" alt="Git commit graph"></td>
    <td><img src="assets/screenshots/en/docker-images.jpg" alt="Docker image layers"></td>
  </tr>
  <tr>
    <td><img src="assets/screenshots/en/browser.jpg" alt="A web app on the server, inside Davish"></td>
    <td><img src="assets/screenshots/en/security.jpg" alt="Failed logins by address"></td>
  </tr>
</table>

**[Every app in detail, with screenshots →](FEATURES.md)**

> Screenshots show demo data from the browser preview.

## Install

Prebuilt apps for macOS (universal), Windows and Linux are attached to each [release](https://github.com/2hjaito/davish/releases). Or from a package manager:

```sh
brew install --cask daeviz/davish/davish      # macOS (Homebrew 7 asks you to trust a third-party tap when you tap it first: `brew trust daeviz/davish`)
scoop bucket add davish https://github.com/daeviz/scoop-davish && scoop install davish   # Windows
sudo apt install ./Davish-…-linux-amd64.deb   # Debian, Ubuntu (download the .deb first)
```

- **macOS 12 or later.** Open `Davish-…-macos-universal.pkg` to install into Applications. The app is not signed yet, so macOS blocks it the first time: click **Done**, open **System Settings → Privacy & Security** and click **Open Anyway** next to the line about Davish (again for `Davish.app` if it is blocked). Or run `xattr -dr com.apple.quarantine` on the file.
- **Windows 10 or later.** Run `Davish-…-windows-amd64-setup.exe`, or `Davish-…-windows-arm64-setup.exe` on an ARM PC (Snapdragon); it installs Davish for you only, in `%LOCALAPPDATA%\Programs\Davish`, with no admin rights, so it can update itself, and installs the WebView2 runtime if it is missing. Windows SmartScreen may warn about an unknown publisher: choose **More info** → **Run anyway**.
- **Debian, Ubuntu and relatives (amd64).** `sudo apt install ./Davish-…-linux-amd64.deb` installs Davish and the GTK 3 and WebKitGTK 4.1 it needs, and adds it to the application menu. A `.deb` is owned by apt, so Davish cannot replace itself there: install the next one the same way.
- **Any other Linux** with GTK 3 and WebKitGTK 4.1 (the `.tar.gz`). The window is drawn on the GPU, WebKitGTK's own default, except on the proprietary NVIDIA driver, where it stays off until it has been tested: start Davish with `DAVISH_WEBVIEW_GPU=always` to try it (Davish then sets `WEBKIT_DISABLE_DMABUF_RENDERER=1`, the usual fix for a blank window there, unless you set it yourself) and tell us how it went in [#185](https://github.com/2hjaito/davish/issues/185). On a machine with no GPU driver (a virtual machine, a container), Davish sets `WEBKIT_DISABLE_DMABUF_RENDERER=1` unless you set it yourself: WebKitGTK paints on the CPU there, and that way it scrolls and drags much more smoothly. If the window stays blank or flickers on any machine, start it with `DAVISH_WEBVIEW_GPU=never`; the app log (`~/.cache/davish/logs`) has a `linux webview gpu` line saying what was chosen and why.
- **Without installing.** The `.zip` (macOS, Windows) and `.tar.gz` (Linux) run from wherever you unpack them, a USB stick included. Your servers and settings are still kept in your user folder (`~/.config/davish`, `~/Library/Application Support/davish` or `%AppData%\davish`), not next to the app.
- **Android 8 or later (preview).** Open `Davish-…-android.apk` on the phone; Android asks once to allow installing from your browser or file manager. It is not on Google Play. The same servers, Terminal, Services, Docker, Logs and widgets, laid out for a phone, with saved passwords in the Android Keystore and a fingerprint to unlock. To check the APK is ours, `apksigner verify --print-certs` shows the certificate SHA-256 printed in the release notes. Each new APK installs over the last one only because it carries the same signature.
- **iPhone, iOS 16 or later (preview, build it yourself).** Not on the App Store yet. Sign `Davish-…-ios-unsigned.ipa` with your own Apple ID in a sideloading tool such as Sideloadly or AltStore, or build it in Xcode: [mobile/README.md](mobile/README.md#ios-build-it-yourself). Saved passwords go to the iOS Keychain, Face ID or Touch ID unlocks it, and the update check opens the release page, since iOS lets no app install another.

### What the server needs

| Feature | Requirement |
|---|---|
| Everything | OpenSSH server with the SFTP subsystem |
| SFTP only | the SFTP subsystem, and no shell (`ForceCommand internal-sftp` is enough) |
| Remote Desktop | a Windows host with Remote Desktop turned on; Davish opens `mstsc` or FreeRDP on this computer |
| Services, Logs (journal) | systemd; to read system logs, a user in the `adm` or `systemd-journal` group |
| Docker | the `docker` CLI; a user in the `docker` group (Davish offers the install command when it is missing) |
| Ollama | SSH port forwarding allowed (`AllowTcpForwarding`, the default) |
| Cron | `crontab` |
| Web server | nginx with `sites-available` / `sites-enabled` or `conf.d`; Apache and Caddy (test, reload, Apache sites on Debian/Ubuntu); OpenLiteSpeed read only |

Actions that need root (stopping a system service, editing a root-owned file) show the exact command first, then run through `sudo` with the password asked once per session, or go to a terminal with `sudo` typed in. Nothing runs as root silently, and what could lock you out of the server stays in the terminal.

## Keyboard shortcuts

| Shortcut | Action |
|---|---|
| `⌘K` | Spotlight |
| `⌘1` … `⌘9` | Switch server workspace |
| `⌘W` · `⌘M` | Close · minimize window |
| `⌘,` | Settings |
| `⌘S` | Save in the Editor |
| `⌘F` · `⌘[` · `⌘]` · `⌘↑` | Files: search, back, forward, up |
| `⌘U` · `⌘D` | Files: upload, download |
| `⌘⌥S` | Files: copy the selection to another server |
| `⌘⌥L` | Transfers window |

On Windows and Linux, use `Ctrl` instead of `⌘`. Inside a terminal, `Ctrl` shortcuts go to the shell.

## Build from source

Requirements: Go 1.27+, Node.js LTS, [Wails](https://wails.io) v2.17 (`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2`, then `wails doctor`), golangci-lint v2, and Docker for the integration tests. On Linux also `libgtk-3-dev` and `libwebkit2gtk-4.1-dev` (build with `-tags webkit2_41`).

```bash
make frontend-install   # first time only
wails dev               # run with hot reload
wails build             # package into build/bin/
```

### Tests

```bash
make check              # go vet, golangci-lint, go test, svelte-check, eslint, prettier, vitest

make sshd-up            # two throwaway SSH servers in Docker (127.0.0.1:2222 and :2223)
make test-integration   # real SSH, SFTP, systemd, Docker, cron and nginx against them
make sshd-down
```

The integration tests only ever talk to the containers in `test/sshd/`, never to a real server.

## Stack

| Layer | Technology |
|---|---|
| Backend | Go · Wails v2 · `golang.org/x/crypto/ssh` · `pkg/sftp` · `go-keyring` |
| Frontend | Svelte 5 (runes) · TypeScript strict · Vite |
| Components | xterm.js · CodeMirror 6 · icons from [davi-icons](https://github.com/2hjaito/davi-icons) |

## Changelog

See [CHANGELOG.md](CHANGELOG.md).

## Support Davish

Davish is free and open source. If it helps you, you can support its work on [GitHub Sponsors](https://github.com/sponsors/2hjaito), or star the repo and tell a friend.

## License

Davish is free software under the [GNU General Public License v3.0](LICENSE). Contributions need the [Contributor License Agreement](CLA.md); see [CONTRIBUTING.md](CONTRIBUTING.md). The Davish name and logo are not covered by the license: see [TRADEMARKS.md](TRADEMARKS.md).

## Code signing and privacy

The Windows and macOS builds are not code-signed yet, so the system warns the first time you open them (see [Install](#install)). Releases are built only by GitHub Actions from this repository, and the in-app updater checks a signed checksum list before installing. Davish sends no telemetry: [CODE_SIGNING.md](CODE_SIGNING.md).

Without an account, Davish talks only to your servers and to GitHub to check for updates. The optional davish.app account and sync (beta) encrypt everything on your computer before it leaves, so the server cannot read it: what leaves your computer in each case, and what the server can and cannot do, is in [docs/account-and-sync.md](docs/account-and-sync.md).

If davish saves you time, a ⭐ on GitHub helps a lot!

## Star History

<a href="https://www.star-history.com/?repos=2hjaito%2Fdavish&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=2hjaito/davish&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=2hjaito/davish&type=date&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=2hjaito/davish&type=date&legend=top-left" />
 </picture>
</a>

## Contributors

Thanks to everyone who has sent a pull request. Want to join them? Start with [CONTRIBUTING.md](CONTRIBUTING.md).

<a href="https://github.com/2hjaito/davish/graphs/contributors">
  <img alt="Contributors" src="https://contrib.rocks/image?repo=2hjaito/davish" />
</a>
