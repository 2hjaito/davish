# Changelog

Notable changes to Davish, in English. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow [SemVer](https://semver.org/). Versions before 1.7.0 are only in the Vietnamese [CHANGELOG.md](CHANGELOG.md).

## [Unreleased]

### Added
- **Send your servers to the phone with a QR code**: All servers → **Send to phone** shows a code with the servers listed and the jump servers they need; the phone app scans it (from All servers, or its first screen) and adds them. No password, passphrase or key is in it, nor the key file's path, ProxyCommand or notes: on the phone you log in with a key made or imported there, or with the password. The dialog says what the code does reveal: names, addresses and users.
- **Wake-on-LAN**: All servers offers **Wake** on a server that is not connected. Davish learns the server's MAC address when it connects (read only, from the card its default route uses) and broadcasts the magic packet from this computer or phone; it reaches the server only on the same network. Not on iPhone, where Apple allows broadcasts only with a special entitlement.
- **Davish on Android and iPhone (preview)** (#591–#605): an APK in each release, signed with the project's key, for Android 8 or later. The same Go code and apps as the desktop, laid out for a phone: a frosted home screen per server with live widgets, a Dock of four apps, servers in a drawer from the edge, one app at a time over the whole screen with Android's Back, a row of extra keys (Esc, Tab, Ctrl, arrows, `|`, `~`) above the Terminal, and Settings as a list of panes. Saved passwords are encrypted under a key in the Android Keystore, the app lock opens with a fingerprint and locks after time in the background, and a private key can be imported from a file on the phone. It reconnects when it comes back from the background, checks for updates like the desktop and installs a new APK through Android's installer, follows the theme in the status bar, changes server with a sideways swipe, takes text shared from another app into the Terminal's prompt (typed, not run), keeps Terminal tabs in tmux so a dropped connection finds the work still running, has Alt and double-tap-locked Ctrl/Alt in a row of keys you arrange, opens saved commands from that row, offers a Terminal shortcut on its icon, pulls lists down to refresh, buzzes when a destructive action is confirmed, browses Files and edits small files with a Save button, saves downloads through the share sheet, shows alerts as the phone's own notifications while it is in the background (on Android it keeps watching with a visible notification, which Settings → Alerts can turn off; no server is named while the app lock is on), can ask for the fingerprint or Face ID before a destructive action, lays lists out side by side on a tablet or a phone on its side, has a Terminal quick action and lock screen widgets on iPhone, shares a server's status as a picture (no host or address in it), syncs with the davish.app account like the desktop, and has a home-screen widget with the servers' last state, the list or one server per widget (hidden while the app lock is on). Not on Google Play. **On iPhone** (iOS 16 or later) the same app is built from source: each release has an unsigned IPA to sign with your own Apple ID in a sideloading tool, or build it in Xcode; passwords go to the Keychain, Face ID unlocks it, and it has the same home-screen widget.
- **Web server tests and reloads Apache and Caddy** (#278): buttons test the config (`apache2ctl -t`, `apachectl -t`, `caddy validate`) and reload after a passing test, each command shown in a confirmation first; a failure points at the file and line and nothing reloads. On Debian and Ubuntu, Apache sites turn on and off with their link in `sites-enabled`; turning one off removes only that link.
- **An Assistant inside Davish**: a new app in Launchpad to ask about the server on screen in your own words ("why is it slow?", "what fills the disk?"). Davish runs the Claude Code installed and signed in on your computer, with no API key; the agent reads only this server, through Davish's read-only tools, with no shell, no file reads or writes, none of your settings and no session saved. Each step and what it read shows in the answer, and the commands are in the Command log; a one-line command in an answer has Run in Terminal (typed, you press Enter). What the tools read goes to Claude Code's AI provider and counts against your plan; Davish sends nothing itself.
- **Servers widget**: a new widget lists every server in the menu's order, each as a monogram on its own color with its connection dot, the one in use ringed. Click one to switch to it; the rest open in the server switcher. Small is one row of monograms, medium adds names. It reads nothing from the servers.

### Changed
- **The server column is a drawer at the screen's edge**: in place of a column of dots always on screen, a small handle (with an orange dot for an unread warning); a click slides the list of servers out with it, and another click, a click elsewhere or Esc puts it away. Drag the handle up or down, or to the right edge, and it stays there; with the Dock on the left it starts on the right. The list is as tall as its servers, the server in front is clearly marked, and no tooltip covers the names. It loads only when turned on.
- **Opening one more Terminal tab when the server is at its session limit**: a server allows a fixed number of sessions per connection (sshd's `MaxSessions`, 10 by default). A new tab used to say it could not open a session, as if the connection had dropped; Davish now says why and lists the Terminal tabs open on that server, in every window, to close one, and the new tab opens once there is room. Logs and the other apps name this error too.
- **The server tile in the Dock** now shows the monogram of the server in use on its own color, instead of the same icon as the All servers app. Right-click it and choose **Remove from Dock**, or turn it off in Settings → Dock; the server menu and its shortcut still switch servers.

### Fixed
- **No `sudo` typed when you log in as root** (#596): the buttons in Packages, those that install a missing tool (Docker, nginx, certbot…) and the package update on several servers use the command without `sudo` for a root login, so it works on a server that has no `sudo`. Thanks @veneamin-hermes.
- **Installing with Homebrew no longer warns that `postflight` is deprecated** (#583): the cask uses Homebrew's newer `postflight_steps` to clear the unsigned app's quarantine flag.
- **All servers keeps the order you arranged** (#582): a third sort, **As arranged**, now the default beside Alerts first and By name, so a server no longer jumps to the top when it connects with an alert; the order matches the menu, the server column and ⌘1…⌘9. The choice is remembered. Thanks @veneamin-hermes.
- **The Disk widget no longer cuts its last mount, and comes tall** (#581): medium shows four mounts, the new **Tall** size (same width, one row more) shows six, and the rest are counted in "+n more". Add it with **Add tall** in the Widgets app, or change the size while editing widgets. Thanks @veneamin-hermes.

## [1.18.0] - 2026-12-24

### Added
- **Details pane in Files**: the **i** button in the toolbar (`⌘I`, `Ctrl+I` on Windows and Linux) shows a pane beside the list, as in Finder and Explorer. For the selected item it gives its kind, size (a folder's when Show folder sizes is on), date modified, permissions as `rwxr-xr-x` and in octal, owner and group by name, where a link points and its full path, with buttons to open it, copy the path or open its menu. At the top, filling the pane's height, it previews a picture or the first 400 lines of a text file up to 256 KB; Markdown (`.md`) is shown formatted, with **Source** for the text as written, and the text can be selected. Scroll the pane to reach the details. A file named like one that holds secrets (`.env`, `*.pem`, `*.key`, `id_rsa`, `*credentials*` and a few more) is not read until you press **Show**, so picking it while sharing your screen shows nothing. Drag its edge to resize it. Several selected show their count and total; nothing selected describes the folder on screen. It hides when the window is too narrow, and it only uses what the list already knows, plus the user and group names read from `/etc/passwd` and `/etc/group` over SFTP and, for the preview, the selected file itself.
- **Run in Terminal from Files**: right-click a file that can be executed, or a `.sh` file, and choose **Run in Terminal**. A terminal tab opens in its folder with `./name` typed (`sh ./name` without the execute bit); nothing runs until you press Enter.
- **Folder sizes in Files**: turn on **Show folder sizes** in Settings → Files and folders get a size in the Size column, like files; sorting by size and the total of a selection count them too. `≥` means some of the folder could not be read or is on another disk; `--` means its size is unknown, and hovering says why. Each folder you open is measured with `du` for at most 30 seconds, and leaving it stops the measurement. Off by default, because measuring reads everything in the folder. Not on SFTP-only servers or Alpine.
- **Web server reads Apache and Caddy** (#278): the Nginx app is now called Web server. On a server with Apache (`/etc/apache2` or `/etc/httpd`) or Caddy (`/etc/caddy/Caddyfile` and the files it imports), pick it at the top of the sidebar to see its sites: domains, listen addresses, document root, proxies, TLS certificates and their expiry, with each file opening in the Editor at the right line. Read only, over SFTP, with no command run; enabling, testing and reloading stay nginx only.
- **Web server reads OpenLiteSpeed** (#278): on a server with `/usr/local/lsws/conf/httpd_config.conf`, OpenLiteSpeed joins Apache and Caddy in the sidebar's picker. Each virtual host shows its domains and listen addresses (from the listeners' `map` lines), document root, proxy apps and TLS certificate, and opens its own config file in the Editor. A virtual host no listener maps shows as off. Read only, over SFTP, with no command run.
- **AI agents read your servers through Davish (MCP)**: Settings → AI agents (MCP) lets Claude Code, Codex, Cursor or any MCP agent read the servers you tick, through the Davish already open: overview, processes, disks, containers and their logs, services and their journal, nginx sites, ports, cron. Read-only, off by default, only ticked servers that are connected while Davish is unlocked; no tool runs arbitrary commands, writes, reads files or uses sudo; every command is in the command log. Davish talks to no AI provider and opens no network port.
- **Filtering MySQL/MariaDB and PostgreSQL tables by a column**: in Database, SQLite's filter now works on MySQL/MariaDB and PostgreSQL tables too: pick a column, type some text, and only the rows whose column contains it stay (ignoring case; `%` and `_` are plain characters). Exporting the table (CSV, JSON, XML, SQL) follows the filter in use.
- In Settings → Menu bar, you can now choose Gecko, TL Dragon, Fox or Sdog (Dog) as load mascots.
- **A portable Davish keeps its data next to it** (#562): on Windows and Linux, create a `davish-data` folder beside the program and open Davish again, and servers and settings are saved there instead of `%AppData%` or `~/.config`, so a Davish in a shared folder shows the same servers on every computer. Passwords stay in each computer's password store, the davish.app account is off when portable, and the folder should not be open on two computers at once. Settings → About shows where the data is.
- **A server column on the left** (#563): turn it on in Settings → Dock (off by default). Folded, each server is a dot (grey not connected, green connected, red failed, amber connecting) with its ⌘1…⌘9 number, a ring around the server on screen and a halo when a server has an unread warning. Hovering or tabbing into it widens it over the desktop to show names and `user@host`, and no window moves. Click to switch; right-click to Edit, Duplicate, Connect or Disconnect; drag to reorder the servers.
- **Several Terminal, Files and Logs windows on one server** (#557): **New Window** (⌘N, Ctrl+N on Windows and Linux, in the File menu or the app's right-click menu in the Dock) opens another window of the app in use, beside the first, so the two can be tiled to the halves of the screen. A new Files window opens on the folder on screen, handy for dragging between two folders. From the second window on, the title has a number (Files 2) to tell them apart in the Window menu and Ctrl+Tab. A server's layout keeps and reopens all of them. Clicking the app in the Dock still brings its front window forward. In a terminal on Windows and Linux, Ctrl+N still goes to the shell; use the File menu.
- **Switching servers from the keyboard, and a Servers tile in the Dock** (#521): ⌘⇧O (Ctrl+Shift+O on Windows and Linux, or View → Switch server…) opens a box that searches names, hosts and tags; arrows select, Enter switches, and that server's last app comes forward. It is not limited to nine servers like ⌘1…⌘9. The Servers tile at the end of the Dock opens the same box.
- **Turning ufw on and off in Security** (#325): the ufw tile in Security → Firewall has **Turn on…** or **Turn off…**. Before turning on, Davish checks that a rule surely lets the SSH port it uses in; if none does, it refuses and offers to add one for that port. Turning on goes through Terminal (`sudo ufw enable`), where ufw asks for itself. Turning off shows the command and its effect (every port the server listens on can be reached; the rules are kept).
- **Adding ufw rules in Security** (#325): **Add rule…** in Security → Firewall opens a form: the action (Allow, Deny, Reject, Limit), a port, range or list of ports, the protocol and a source address. Davish builds the `ufw` command from the checked fields and shows it, with its effect, before it runs (a new rule goes after the existing ones, and the first rule that matches decides). A deny or reject that may refuse the SSH login Davish uses is refused.
- **Deleting ufw rules in Security** (#325): Security → Firewall lists ufw's rules as the commands that added them (`ufw show added`), each with **Delete…**. The confirmation says what the rule does and so what deleting it changes, and shows the exact command. A rule is named by its text, never by its number, which can change between the list and the delete; the command checks the rule is listed before and gone after. Davish refuses a rule that may be what lets SSH in when no other rule surely does. `route` rules cannot be deleted from here yet.

### Fixed
- **Terminal on macOS types the characters that need Option** (#570): on a French, German, Spanish or other layout, `|`, `~`, `{`, `[` and `\` reached the shell as an Escape sequence, so nothing showed; they are now typed as in any other app. Option is therefore no longer the Meta key by default: if you use ⌥B, ⌥F or ⌥. in the shell, turn on Settings → Terminal → **Use Option as Meta key**. ⌥← ⌥→ and ⌥⌫ work as before.
- **A GPU whose counters cannot be read says unknown, not -1**: on a server with an Intel integrated GPU, the GPU popup in the menu bar showed `-1 %`, `-1 B / -1 B` and `-1 °C`, and its chart dipped below zero. The load now reads unknown, the line below shows only the card's name, and the chart stays at zero. An idle card still shows 0 %.
- **Smoother scrolling and dragging on Linux without a GPU**: on a machine with no GPU driver (a virtual machine, a container), Davish sets `WEBKIT_DISABLE_DMABUF_RENDERER=1` unless you set it yourself. WebKitGTK paints on the CPU there, and its DMA-BUF path made scrolling a list and dragging a window 2 to 3 times slower when measured. The `linux webview gpu` log line says why.

## [1.17.2] - 2026-12-21

### Added
- **FreeBSD servers in Monitor** (#514): Monitor and its processes list now read a FreeBSD server (CPU, memory, swap, disk, network, uptime, the Info page), from 9.x to 14.x, where it used to wait for the first readings forever. Terminal, Files, Cron, Keys, Git, Database and Logs open on FreeBSD too; apps built on systemd, apt, Docker or GNU tools (Services, Packages, Docker, Ports, Disk, Security, Nginx, Ollama) stay greyed out there for now.

### Fixed
- **The Dock is even on both sides, as on macOS**: the running dot now sits in the padding on the screen-edge side, so the Dock is no longer thicker there; on all four edges.
- **Monitor → Processes and Ollama table headers stay clear of the rows**: scrolling showed the rows faintly through the header row (and in a gap above it in Ollama), as was fixed for Docker in 1.17.0.
- **Security update alerts clear after the updates are applied** (#546): after Packages refreshes and finds fewer security fixes, or none, the notification in the menu bar and the badge on All Servers update or go away. They used to stay until dismissed by hand or Davish was restarted.
- **Old servers whose sshd advertises AES-GCM connect again**: OpenSSH 6.2 built against an OpenSSL older than 1.0 (as on FreeBSD 9.2) lists `aes*-gcm@openssh.com` but cannot use it, and drops the connection when a client picks it. When a server hangs up during the key exchange, Davish now tries once more with the ciphers in OpenSSH's own order (chacha20-poly1305 and AES-CTR before AES-GCM). Servers that connect today keep Go's order.

## [1.17.1] - 2026-12-19

### Added
- **Right click in the terminal copies or pastes** (Windows): a selection is copied and cleared, and with nothing selected the clipboard is pasted, as in mintty and PuTTY; the menu is on Ctrl or Alt, and still opens by itself where the program in the tab reads the mouse (tmux, vim, mc). On by default on Windows, off on Linux where the menu is the habit; Settings → Terminal switches it either way.
- **A separator in the Dock** (#525): as on macOS, a thin line sets the apps kept in the Dock apart from the open ones that are not, so it is easy to see which icons go away when their windows close. It shows only while such an app is open, and follows the Dock to any edge.
- **Dock pins per server**: keep an app in the Dock on all servers or only on the server that is open, from the Dock's right-click menu or Launchpad's +; removing asks the same way. The icons keep one order on every server, and a pin of one server keeps its place on the others without showing. Launchpad marks pins of this server alone, and **Restore the default Dock** works on all servers or only on this one. The pins you had become pins on all servers, so your Dock stays as it was.
- **Remote Desktop** (#478): a server can be saved as **RDP** next to SSH and SFTP only. Its card opens the computer's own client (Remote Desktop Connection on Windows, FreeRDP on Linux) instead of the Davish desktop, and Davish does not speak RDP itself. Host, port (3389 when left empty), user, an optional domain and an optional password. The password is stored in the system keychain, the same place SSH passwords go. On Windows it is also written into Credential Manager for that server (`TERMSRV/…`) through the Credential Manager API, and only when that entry was written by Davish (its comment says Davish) or did not exist yet. A password already saved in Remote Desktop is left alone. The dialog says this copy stays outside Davish's lock. It is never put on a command line, in an `.rdp` file, in a temporary file, or in Davish's config. On Windows, leave the password empty and Remote Desktop Connection asks. On Linux a saved password is required, because FreeRDP would wait on a prompt nobody can answer; the first certificate is remembered and a changed one is refused. macOS is not supported yet. A server saved before this choice stays a full SSH login.
- **Select several files in Files** (#529): Shift+Click selects a range, Ctrl+Click (Cmd on macOS) adds or removes one, Ctrl+A selects every row shown, and Shift+↑/↓ extends from the keyboard; the path bar shows how many are selected and what the files weigh. **Download**, **Delete**, **Compress** (into one `Archive.zip`, `.tar.gz` or `.tar` next to them, holding only the items selected) and **Copy to another server** (from the menu, or by dragging the selection onto another server's folder in the sidebar) act on the whole selection. The delete dialog lists every item, marks folders that still hold something, shows the exact commands, which run one at a time and stop at the first that fails, and asks you to type the count when a folder is not empty. A row the filter hides leaves the selection.
- **Switch windows from the keyboard** (#530): hold Ctrl and press Tab to see the windows of the server on screen (app icon and title), the most recently used first; Tab again moves on, Shift+Tab back, and letting go of Ctrl switches to the one chosen (a minimized window comes back), Esc to cancel. A quick press goes back to the window used last. It works inside the Terminal too, and on macOS it is Ctrl as well, since ⌘Tab is the system's. It is in the Window menu (Next window, Previous window), and the keys can be changed in Settings → Keyboard shortcuts.
- **File permissions in Files** (#529): **Permissions…** in the right-click menu (one item or a whole selection) changes the mode with a Read/Write/Run grid for owner, group and others, or typed as 644, and the owner and group from the server's users and groups. Only the items selected change, never what is inside a folder; the exact `chmod`/`chown` command shows before it runs. Links are left out, and a folder others can rename things in is refused, since a name there could be swapped for a link. Items in a `.ssh` folder get a warning, as a wrong mode there can lock you out.
- **Move files to another folder in Files** (#529): **Move to…** in the right-click menu (one item or a selection), or dragging a selection onto a folder in the list, opens a dialog that lists every item and the folder. Nothing is ever replaced: if a name is already in the folder, the dialog says so and nothing moves. A folder others can rename things in is refused, and a folder cannot go into itself. Works on SFTP-only servers too.
- **HTTPS auto-renewal in the Nginx app**: a card in the sidebar says whether Let’s Encrypt certificates renew on their own (certbot’s timer with its next run, or a cron file), read without root. When off, **Turn on auto-renewal** enables the timer certbot installed, or writes `/etc/cron.d/davish-certbot-renew` (never over an existing file); the command shows in full and runs in Terminal with sudo. **Test renewal** runs `certbot renew --dry-run`. The notice for a Let’s Encrypt certificate near expiry now says automatic renewal may not be working.
- **Put a running service on a domain with HTTPS**: the Ports app (a listening port) and Docker (a port a container publishes on the server) have **Put on a domain with HTTPS…**, which opens Nginx’s New site dialog with a reverse proxy to that port filled in; only the domain is left to type. The New site dialog also has **Turn on HTTPS once the site is up**: once created, the HTTPS dialog opens, checks DNS and types the certbot command into Terminal as before.
- **A README for each server**: Monitor → Overview → System card → **README…** writes a Markdown file about the server from what Davish reads at that moment, read-only, no AI involved: the system, Nginx websites (domains, what they serve, HTTPS and until when), running services, containers, listening ports and cron jobs (the program only, never its arguments, which may hold a password). A part that could not be read says so. **Copy** it or **Save…** it on this computer. It ends with your **Notes**: a new field in the server’s settings, kept on this computer, in sync and in `.davish` files, not meant for passwords.
- **Recent folders in Files**: the sidebar has a **Recent** group with up to 15 folders opened lately on that server, newest first, one click to go back; **Clear** forgets them. Kept on this computer, per server.
- **Tabs in Files**: several folders in one Files window, each tab with its own folder and Back/Forward. **Ctrl/Cmd+Shift+T** opens a tab, **Ctrl/Cmd+Shift+W** closes it, **Ctrl+PageDown/PageUp** (macOS: **Cmd+Option+→/←**) moves between them; all can be changed in Settings → Keyboard shortcuts. Ctrl/Cmd+click on a sidebar folder, or **Open in New Tab** in a folder’s right-click menu, opens it in a new tab. The tab bar shows from the second tab on, as in Finder, and the tabs come back next time.

### Fixed
- **The Editor’s line numbers stay readable**: scrolling a long line sideways showed its text through the line-number gutter. The gutter now has its own background and covers it.
- **Deleting the open server no longer starts Remote Desktop**: when the server you were in is removed, the next one opens. If that next one is RDP, or every one left is RDP, the client is not started. Starting Davish on an RDP server does not start it either. Connect all skips RDP servers.
- **Sync can be turned on in Settings**: 1.17.0 shipped sync with a davish.app account, but only an environment variable could turn it on. Settings → Account now has a **davish.app account (Beta)** section with a **Sync between computers** switch, off by default; turned on, Create account and Sign in appear right below it. The old switch in Security moved here.
- **Link this computer works again**: **Link this computer…** in Settings → Account did nothing when a group of the preview was empty (almost every time). Restoring a backup had the same problem.
- **Windows keep their size after a restart** (#522): a window left tall came back shorter each time Davish started, and stayed that way until it was resized. It now gets its saved size back once the desktop knows how big it is.
- **Container CPU and memory in Docker stay current** (#531): the two columns were read once and then stood still until Refresh. They are now read again every 5 seconds while the Docker window is on screen, and the container list (state, health) every 30 seconds; a minimized or hidden window, or one on another server, reads nothing.
- **Every Secret Key can be typed without its DK1 prefix**: about one key in 32,768 was refused as mistyped when entered that way; with the prefix it always worked.

## [1.17.0] - 2026-12-16

### Added
- **SFTP-only servers** (#478): when adding or editing a server, choose **SSH** (everything, as before) or **SFTP only**. An SFTP-only server still connects over SSH, with the same host key check and login, and then opens only the SFTP subsystem: Files, including upload, download, rename and delete of a file or an empty folder (over SFTP, not `rm`; a folder that still has something in it is left alone), and the Editor and Viewer. Search across folders, compress and sudo need a shell, so they stay unavailable, with a note saying why. Davish never starts a shell and never runs a command on it, so it works for a hosting account limited to `ForceCommand internal-sftp`. Terminal and the other apps are not offered. Opening the server lands in Files, and its card says SFTP. A server saved before this choice, and one imported from another app, stays a full SSH login.
- **Security: every fail2ban jail** (#325): besides `sshd`, the fail2ban tile lists each jail (nginx, recidive…) with the addresses it bans, and any of them can be unbanned. As before, the exact `fail2ban-client set <jail> unbanip <address>` command is shown before it runs.
- **Deploy on push from GitHub Actions** (ADR 0012): **On push…** in the Deploy dialog adds a key limited with `restrict` to the deploy user's `authorized_keys` (the command is shown first), gives the five secrets to paste into the repository once, and writes `.github/workflows/deploy.yml`, which reaches the server with `ssh` only and checks the host key Davish pinned. The private key is never written to disk. Removing lists the exact lines Davish added and removes only those.
- **Support Davish** in Settings → About Davish: a button that opens GitHub Sponsors in your browser, and a line about it in the README.
- **Export a table** as CSV, JSON, XML or SQL INSERT statements: Database → a table → Export… writes the whole table, in the order shown (and with the filter, for SQLite), to a file on this computer. Every value comes through in full, binary data in base64 where only text fits; the export can be stopped, and stops on its own at 1,000,000 rows or 500 MB. Pick **Save to: This computer** or **The server**: on the server the new file is readable by your SSH user only and never replaces one already there. When it is done, the dialog says where the file is, with View file and Show in Finder (on this computer) or Open in Editor and Show in Files (on the server).
- **Import the hosts ssh has connected to** (#283): the `~/.ssh/config` tab of the import dialog also lists the hosts in `~/.ssh/known_hosts` that the config does not name, marked known_hosts, with your user, port 22 or the one the line names, and no other settings. Hashed entries (HashKnownHosts) cannot be read and are left out, as are @cert-authority, @revoked and patterns. Davish only reads the file.
- **Saved logins** (#279, ADR 0045): tick **Keep this login for other servers** in the server form and its user, login method, key path and password or passphrase are kept; the next time, pick it under **Saved login** and they are filled in, the password or passphrase copied to that server when you save. Secrets stay in the system keychain, sealed by the app lock like the servers' passwords. A server keeps its own copy, so changing or removing a saved login (Settings → Security → Saved logins) changes no server.

### Changed
- **Database looks like Files and Monitor**: a sidebar lists each engine's databases and, under the one you pick, its tables (with a filter), so a table opens in one click with no Back. Dump, Restore and the rest sit in the toolbar and its ⋯ menu; rows show in a striped table with a row number, the column types in the header, NULL set apart, and paging at the bottom.
- **No server tag in window title bars**: the tag of the open server (PROD…) showed in every window's title bar as well as in the menu bar, beside the server's name and as the colored line under it. It now shows in the menu bar only.

### Fixed
- **Tailscale SSH in check mode connects** (#432): when the server asks you to finish signing in at a link before it lets you in, Davish now shows that link with a button to open it and waits up to 5 minutes, instead of dropping the link and giving up after a few seconds with "ssh handshake failed". If the sign-in does not finish in time, the error says so.
- **The Viewer opens in the browser preview**: in the "Try it" demo, opening a picture or a video from Files broke the window.
- **Windows can reach under the Dock**: a window could not be moved or stretched past the top of the Dock, as if the area under it were off limits. As on macOS, the Dock now only floats above windows; snapping, maximizing and new windows still keep clear of it.
- **The Dock sits by the screen edge and keeps the hover**: it is 4px from the edge instead of 14px, as on macOS, and the gap between the Dock and the edge counts as the Dock, so a pointer that overshoots the icons toward the edge no longer turns off magnification or hides the Dock.
- **Docker's table headers stay clear of the rows**: scrolling Containers, Images or Volumes showed the rows faintly through the header row, and in a gap above it.
- **The hidden Dock shows and hides when it should**: with the Dock at the top, a quick move to the edge sometimes did not bring it back, and once shown it could stay stuck if the pointer left without entering it; hiding was a jump, not a slide. Reaching the edge, even in passing, now shows it, and moving away slides it out.
- **The tables of a MySQL or PostgreSQL database scroll**: a database with more tables than the window could show had its last ones cut off, with no way to reach them.
- **No orange band across the menu bar**: the right side of the menu bar (readings, notifications, clock) showed as a rounded orange band, from a CSS mistake in the sync dot.
- **Resizing a window no longer selects text**: a fast drag of a window's edge could highlight the text of the app under the pointer, such as a table in Database, until the next click.
- **The Docker widget stays inside its card**: the row of container dots in the small widget could run past its right edge; it now shrinks to fit.
- **Files no longer removes SSH login files as root**: the tip said system folders and the files needed to log in are never deleted as root, but the `.ssh` folders of root and of each user (with `authorized_keys`) could be. Removing them through sudo is now refused, like `/etc/ssh` and `/etc/passwd`; you can still remove your own as yourself, and edit `authorized_keys` as root in Editor.

## [1.16.2] - 2026-12-12

### Security
- **Built with Go 1.27.5**, which fixes excessive CPU use in Go's HTTP/2 code when a peer sends many trailers ([GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052)); Davish's Browser proxy and port tunnels serve HTTP on this computer.

### Added
- **Import passwords from a Voltius export** (#459): the Voltius tab of the import dialog has an **Import passwords too** box, off by default. Ticked, the servers that log in with a password bring their password from the export (the connection's own, or its identity's), and each one goes straight into that server's entry in the system keychain, never into a file or a log. The list marks which servers get one. Only servers the import adds get a password; servers you already have are left as they are. Changing the box reads the file again, so an encrypted export asks for its passphrase again.

### Fixed
- **Deleting a server on Linux without a keyring said it failed**: on a desktop with no Secret Service (i3, sway, a headless box), the server was deleted but Davish reported that it could not clean the keychain, and deleting again said the server was not found. Nothing can have been saved in a keychain that is not there, so this is no longer an error; a keychain that is there and cannot remove a password still says so.
- **Linux: a clear message instead of "panic: failed to init GTK"** (#471): started with no graphical session (over SSH, from a text console, through `sudo`), Davish now says it needs one and how to pass the display through, and the app log records which session it found.
- **Tailscale SSH and other servers that need no key** (#432): with Automatic login and no key in the SSH agent or `~/.ssh`, Davish gave up before connecting. It now connects and lets the server decide, as `ssh` does, so a Tailscale SSH host (which lets you in on who you are on your tailnet) works. A server that wants a key still gets the same "no SSH agent keys" message.
- **The drag menu in Files hid the ZIP choice**: the box with the file name and the hint sat over the outer ring, so of Compress's ZIP, GZ and TAR the one straight below the menu could not be seen, and the hint ran past both edges of its box. The box now moves below the ring while the ring is open (#464), and the hint wraps inside it.

## [1.16.1] - 2026-12-10

### Security
- **Security fixes: please update** (thanks @cytostatic, who found the issues and wrote most of the fixes): this release fixes eight security issues, one of them critical on Linux. The details will be published as GitHub security advisories once most people have updated.

### Added
- **Custom system monospace font** (#445): after choosing System font in Settings → Appearance, you can enter the name of an installed font for Terminal, Editor and Logs. The choice and font name are saved; the separate custom font in Settings → Terminal still overrides the global choice there only.
- **Comments on davish.app**: every blog post, changelog release and docs page now has comments, with a Davish account. Anyone can read them; to write one, sign in, confirm your e-mail address and choose a username on your account page. A comment shows your username, name and picture, never your e-mail address. Reply one level deep, edit and delete your own, report someone else's (three reports from different accounts hide it). The account server now also keeps each comment's text, page and times; deleting the account deletes the text of your comments, and the data export on the account page lists them ([Privacy](https://davish.app/privacy/)).
- **Clear all notifications** (#440, thanks @tian2992): the notifications menu in the menu bar has **Clear all** when it holds two or more, which empties the list and the banners in the corner. It only clears Davish's notifications; nothing changes on a server.

### Changed
- **On Linux, the Browser opens server pages in your default browser**, through the same proxy on this computer, each page at an address of its own (`s….localhost`); Davish's window no longer shows them. macOS and Windows are unchanged.
- **The app lock now protects saved passwords**: with the lock on, saved server passwords are encrypted with a key that only the lock password opens. Touch ID unlocks once the lock password has been typed after Davish started. If the lock's keychain item is deleted, type the saved passwords again.
- **Host keys from OpenSSH**: Davish also trusts the host keys in `~/.ssh/known_hosts` (and `/etc/ssh/ssh_known_hosts` on macOS and Linux), read only, and refuses a key OpenSSH marks `@revoked`. A key that differs from OpenSSH's entry is refused, and the log names the line to remove with `ssh-keygen -R`.
- **Folder uploads and copies** into a folder other users can rename things in are refused; upload the files one by one, or into a folder only you can change.
- **Downloads on macOS** carry the quarantine mark, as a browser's downloads do.
- **A proxy command is always confirmed** before it first runs, however the server was saved.
- **Drag the sidebar's edge in Git, Services, Docker and the apps with the same layout**: drag the line between the sidebar and the list to make the sidebar as wide as 420px or as narrow as 150px (← → when the line has focus); each app keeps its own width, and a double click puts it back. The search sits in the middle of the toolbar and is wider, and the blue line shown on hover is lighter.
- **Compact buttons in the Git app**: the detail panel and the toolbar use thin outlined, shorter buttons; Fetch and Pull share one group and Pull shows how many commits the branch is behind its remote; Install dependencies moves into the ⋯ menu beside Deploy; the toolbar has Add folder | Clone | ⋯ with text instead of icons alone.

### Fixed
- **`.davish` files carried no appearance settings**: since 1.16.0, **Export setup to an encrypted file…** looked for the theme, Dock size, Terminal font and the rest in the wrong place in `settings.json`, so a file held only the servers, and importing a file with settings wrote them where the app never reads. A file now carries the appearance settings it promised, and an import applies them at once, with no restart. *Replace* writes every setting the file holds; *Merge* only fills in settings this computer has never saved, so on a computer whose settings you changed, choose Replace to take them. The app lock, the sudo prompt, automatic updates and GPU options still never travel in a file. Files exported by 1.16.0 have no settings; export again after updating to bring them along.
- **Desktop icon names were hard to read on a dark picture**: the menu bar already switched to light text over a dark wallpaper picture, but the names under desktop icons kept the theme's color, so they stayed dark on dark. They now follow the brightness of the whole picture: light text with a soft shadow on a dark picture, dark text with a light halo on a bright one.
- **Terminal printed `__davish_mark: command not found` after every command**: after Deploy in the Git app or a script shortcut, every command typed next in that tab printed this line. The Terminal prompt and Deploy's progress marks used the same function name, and Deploy removed it when done. Tabs opened after the update are fine; in a tab that shows it, open a new tab or type `trap - DEBUG`.
- **Replace a changed host key from the app** (#447, thanks @tian2992): when a server's host key changes, Davish still refuses to connect, but the error now has **View the new key…**, which shows the fingerprints of the old keys it would remove from Davish's own known_hosts, the new key the server presented, the command to compare it on the server, and replaces only after you type the host name. Before, you had to edit `~/.config/davish/known_hosts` by hand; removing the key from `~/.ssh/known_hosts` did nothing for Davish. `@revoked` lines and other hosts' keys are never touched.

## [1.16.0] - 2026-12-08

### Added
- **Import servers from FinalShell**: the import dialog gets a FinalShell tab that finds its data folder in the usual place (`~/Library/FinalShell` on macOS, `~/.finalshell` on Linux, `%LOCALAPPDATA%\finalshell` on Windows) or lets you choose it. FinalShell's folders become groups in All servers. Davish only reads: it never reads a password or key FinalShell keeps, encrypted or not, and a server that logs in with a password asks for it when it connects. Remote desktop connections are skipped with the reason.
- **Brazilian Portuguese interface, as a preview**: Settings → General → Language has Português (Brasil), and a Portuguese system (pt-BR, pt-PT…) picks it on first launch. Every string was translated by an AI (Claude) from the English text and has not been reviewed by a professional translator, so some wording may be awkward; corrections from Portuguese speakers are welcome.
- **Export and import your setup as an encrypted `.davish` file** (ADR 0041): **File → Export setup to an encrypted file…** saves your servers (name, address, user, group, tag, jump host, proxy command) and a few appearance settings into one file sealed with a passphrase (Argon2id and XChaCha20-Poly1305), to open on another computer with no server and no account. Passwords, key passphrases and private keys are never in the file. **Import setup from an encrypted file…** asks for the file and its passphrase, then lists exactly what it would add, update, remove, keep or skip, and changes nothing until you confirm. *Merge* adds what is missing and updates a server only when the file's copy is provably newer, removing nothing; *Replace* makes the list match the file, removing the servers the file does not list together with their saved passwords (a red button, with each server named in the list). A proxy command that comes in a file is never trusted: Davish asks you to confirm it the first time you connect. A file from a newer Davish, a wrong passphrase or an altered file is refused. A server that uses a key needs the key at the same path on the new computer; one that uses a password asks for it again.
- **Mascots in the menu bar**: the CPU, RAM, disk, network, load, disk I/O, GPU and swap rings can each be a small character (cat, chick, frog, Dracula, owl or penguin) whose face follows the reading's average over the last 5 seconds: idle under 30%, normal to 60%, high to 85%, overloaded above. A face only calms down once the load is 5 points under where it rose, so it does not flicker at a threshold. Changing the face fades, a new character wobbles in, and now and then it blinks once (a single timer, nothing runs between blinks; off with Reduce motion or when the performance preset turns animation off). Network and disk I/O have no percentage, so they use a log scale of speed (network: under 10 KB/s idle, full at 100 MB/s; disk: under 1 MB/s idle, full at 200 MB/s), and load is the load per core. Uptime keeps its text. **Settings → Menu bar** is one list: drag a row by its handle (or use the arrow keys on it) to change the order in the bar, pick a mascot on the row (the ring is the first choice) and switch the reading on or off. Hovering a reading still shows its value and 15-minute chart.
- **Terminal: ⌘T opens a tab, ⌘⇧W closes it**: ⌘T opens a new tab on the window's server and ⌘⇧W closes the active one (on the last tab, the window). Both are in the Terminal menu, and the tooltips of the "+" and × buttons show them. On Windows and Linux, Ctrl+T and Ctrl+Shift+W still go to the shell while typing in the terminal.
- **Nginx app: manage the nginx of a Docker or Podman container** (#370, #358): on a server without `/etc/nginx` whose nginx runs in a container, the Nginx app now lists that nginx's sites, server blocks and certificates, and tests and reloads it in the container (`docker exec <container> nginx -t`, then `nginx -s reload` once the test passes, after you confirm the exact command). The config is read with `docker cp`, so the image needs no shell. A file that a bind mount or a volume puts on the server opens in the Editor there; a file that lives only in the container is shown read-only, since a change to it would be lost when the container is recreated. A file mounted on its own carries a note that the container sees a save only after a restart. nginx-proxy-manager's hosts (`/data/nginx`) are listed read-only, as it rewrites them from its own settings. With several nginx containers, the sidebar lists them to pick one. New site, Quick change, Turn on HTTPS, enabling, disabling and deleting a site stay with an nginx installed on the server.
- **Changeable keyboard shortcuts** (#421): **Settings → Keyboard** lists every shortcut, grouped Global and per app. Search by name or command id, or press the keys you are looking for; click a row's keys and press the new ones: Enter or clicking elsewhere keeps them, Esc cancels. Clashes are shown at once ("Also used by …"); hovering a row shows ↺ to reset it and a trash button to unbind it, and there is Reset all. Only your changes are saved, in `keybindings.json` beside `settings.json`, in VS Code's shape (`[{ "key", "command" }]`, `"key": ""` unbinds); the file button beside the search reveals it, the file is re-read when the window regains focus, and a broken file is never overwritten unless you choose Reset all: the pane shows its line and column instead. Menus, tooltips, the ⌘/ list and each app's help follow the bindings, including Terminal's ⌘T and ⌘⇧W. Default changes: Terminal → New tab is Ctrl+Shift+T on Windows and Linux (⌘T on macOS); in the Editor, CodeMirror's own keys (⌘/ comment, ⌘⇧L…) win over global shortcuts with the same keys.
- **Connect all in All servers** (#282): one button connects every server shown that is down (by the current filter), four at a time, with a Stop and progress. Nothing connects on its own at launch. A server with a new host key, a proxy command to confirm or a password that is not saved does not open dialog after dialog; it is listed when the run ends, each with its button.
- **Podman in the Docker app** (#289): a server with Podman now works in the Docker app, with a Docker | Podman switch when it has both: containers, logs and details, start, stop, restart and delete, images, volumes, disk use, new containers and networks, copy as `podman run`, and compose stacks. Confirmations show the exact `podman …` line. A server with `podman-docker` (where `docker` is Podman), which showed no containers before, is read right too.
- **ProxyCommand from `Match host` blocks** (#373): importing from `~/.ssh/config` now also takes `ProxyCommand` from a `Match host` block, as Coder, Devpod and Devsy write it, matched against the host's `HostName` as ssh does. Only the `host` criterion is checked: `exec` and the other criteria never run, and the block's other settings are ignored.
- **Import servers from PuTTY** (#271): when this computer has PuTTY sessions (the registry on Windows, `~/.putty/sessions` on Linux and macOS), the import dialog gets a PuTTY tab: host, user, port and the key file (`.ppk` included). Davish only reads them: it never changes PuTTY's settings, copies a key or reads a proxy password. Sessions that are not SSH are skipped with the reason; a proxy, port forwardings and a missing key file are noted under the server.
- **Import servers from Tabby and Voltius** (#355): the import dialog gets a Tabby tab, which reads Tabby's config.yaml (found on its own, or chosen for a portable Tabby), and a Voltius tab, which reads a file exported from Voltius, plain or encrypted (Davish asks for its passphrase). Folders become groups and jump hosts come along. Davish only reads: it never changes either app's settings, copies a key or keeps a password. A host that logs in with a password is asked for it when it connects; one whose key stays inside the app tries your SSH agent and ~/.ssh keys. Entries Davish cannot use are listed with the reason before anything is saved.
- **View pictures from Files** (#356): double-clicking a PNG, JPEG, GIF, WebP, AVIF, BMP, ICO or SVG file now opens it in a Viewer window instead of the Editor's "binary file" message, and ← → go through the other pictures in the same folder. The app's own asset server reads the picture over SFTP at a link that names that one file; the link stops working when Davish locks, the server disconnects or the picture is closed, and nothing is written to disk.
- **Play MP4 videos from Files** (#356): double-clicking an MP4 video plays it in the Viewer, and ← → go through pictures and videos alike; Space plays and pauses. Davish reads the file over SFTP as it plays, at most 8 MB at a time, so seeking in a large video does not read what lies before it, and the link still reaches that one file only. Playback pauses the moment Davish locks and comes back paused at the same second after unlocking or reconnecting. A video the system cannot decode says so. Not on Linux yet: WebKitGTK cannot stream video from the app. Other video formats and audio will follow once tested on every system.
- **Windows ARM64 build** (#294, #274): every release now has an installer and a zip that run natively on Windows on ARM (Snapdragon), without emulation. The ARM64 build updates itself to ARM64, the x64 build stays on x64, and Scoop picks the right one.
- **Never type a sudo password in Davish** (#284): **Settings → Security → Type sudo passwords in Davish**, on by default as before. Off, Davish never asks for a sudo password: it only uses root or sudo without one, and an action that needs one shows its command with Run in Terminal and no password field. Turning it off also forgets every sudo password Davish holds.
- **Server dialog: any color, and you can see which one is chosen** (#393): the chosen color has a check mark and a ring in its own color, "No color" is struck through, and the hex code of the color shows at the end of the row. A color wheel after the swatches opens the system color picker, for a color other than the six, as Settings → Appearance → Wallpaper color already did.
- **This computer's numbers before a server is connected** (#287): while no server is connected, the menu bar shows the CPU, RAM, disk and network of the computer running Davish, marked **This computer**; before your first server, the desktop shows a Monitor widget of it beside the welcome card. Davish only reads the counters the system already keeps (`/proc` on Linux, Mach and sysctl on macOS, the Windows API on Windows): no command runs and the numbers go nowhere. Disk read and write speed is not there yet on macOS.
- **Ollama app** (#387): find Ollama in containers (by the port they publish, such as `11435→11434`) and on the server, or add one by its port; list its models with their size, parameters, quantization and what is in memory; pull a model with a progress bar that keeps going when the window closes; update or delete a model after seeing the exact request; and chat with a model in a playground. Davish reaches Ollama's API through the SSH connection, so nothing is installed on the server and nothing listens on this computer; the server's SSH must allow port forwarding.
- **Files: one sudo confirmation covers a folder and what is inside it** (#434): after **Open with sudo… → List as root** on a folder, the folders inside it that you cannot read open as root without asking again, until the Files window closes; Back, Forward and the path bar too. Folders you can read still open as you. When the sudo password is no longer kept, only the password prompt shows, and a reload you did not ask for (the server reconnecting, an upload finishing) shows the banner instead of the prompt. A link to a folder, in a folder listed as root, opens where it points, and asks again when that is outside the confirmed folder.

### Fixed
- Errors of `nginx -t` run as root (`nginx: [emerg] …`) only showed in its output, without the link that opens the file at the line; they are listed now, once each when nginx also writes them to its log on stderr.
- **Self-update on Windows for copies installed with `setup.exe`** (#409): the old installer put Davish in `Program Files`, where it cannot write, so Update always failed. The installer now installs for the current user in `%LOCALAPPDATA%\Programs\Davish`, with no admin rights. A copy still in `Program Files` downloads the new installer when you click Update (checked against the signed checksum list), and the dialog says where Davish moves and which copy is removed; the installer moves it and uninstalls the old copy, with one Windows permission prompt. Servers, keys and settings are kept. On a PC with several Windows accounts, the other accounts need to install it again.
- Logins with `+` and `\` (the SSH proxies of privileged-access managers, as in `DOMAIN\user+account+target`) and logins up to 128 characters are accepted now, by hand and from `~/.ssh/config` (#401). A ProxyCommand's `%r` still refuses these characters.
- Fields with suggestions did not always list them when clicked, mostly showing one entry or none: the log source in Logs, the group in the server dialog, the upstream in Nginx → New site and Edit site, and the command in All servers → Run a command…. The list was the browser's own suggestion list, which offers only what matches the text already in the field, and these fields mostly hold text already (the last log source followed, the server's group, the current upstream). Clicking such a field now lists every suggestion, with what it is beside it (the container or program behind an upstream, the name of a saved command); typing filters by both, ↑↓ and Enter pick one, and Escape closes the list before it closes the dialog.
- **Terminal tabs show the folder they are in**: a tab takes its path from the folder the shell reports, instead of staying at `~`. Each tab shows as many of the last folders as fit in its share of the bar (`/prod/server/api/app`, then `…/api/app`, at least `app`); closing tabs or widening the window brings the longer path back, and more tabs than fit scroll sideways. Hovering a tab still shows it all.
- The menu bar no longer shows a steady "0 B/s" disk speed on a server where no disk is counted (no `/sys/block`); that reading is left out instead.
- **Selecting text in Terminal while a program uses the mouse** (#414): with tmux or screen set to use the mouse, vim, htop or mc on the server, a drag goes to that program. Shift-drag still selected text on Windows and Linux, but on macOS nothing could, so nothing could be copied. Option-drag now selects text there, while Option-drag in a plain shell still makes a block selection. Terminal's help and its page in the docs name both.
- **Terminal without GPU acceleration**: the prompt's arrows and round caps now fill the row like the coloured blocks beside them, instead of stopping short so the blocks stuck out above and below each one.
- **Terminal without GPU acceleration: icons stay in their column** (#412): an icon from the bundled Symbols Nerd Font (the prompt's folder icon, its round caps) pushed the rest of its line to the right on the first terminal after launch, so the prompt's end arrow sat off its column. After turning GPU acceleration on and off, the line was back in place but the icon was cut off where the next cell has a colour of its own. Icons now keep the line on the grid and are drawn whole over the next cell, as with GPU acceleration.
- **Files: Open with sudo… on an empty folder or on a link to a folder** did nothing after the confirmation; the banner stayed (#434). An empty folder now shows as empty, and a link opens the folder it points to.

## [1.15.4] - 2026-12-02

### Added
- **Arabic interface, as a preview** (#345, thanks @uddx7): Settings → General → Language has العربية, and an Arabic system picks it on first launch. The shell, onboarding, connection dialogs and parts of Settings and the apps are translated; the rest is still English. The layout runs right to left, while terminal and editor content, charts and numbers stay left to right. The README has an Arabic version.
- **Files: right-click a folder in the sidebar or the path bar** to open it, open a terminal there, pin it to the desktop or copy its path. A folder of another server in the sidebar gets the same menu, without pinning, and its terminal opens on that server.
- **Terminal on this computer** (#365): the **+** button in Terminal now also opens a tab with your own shell on the computer running Davish (your login shell on macOS and Linux, PowerShell or cmd on Windows), beside the server's tabs. It works with the server disconnected, keeps the color scheme and font, and typing `;` lists saved commands for every server. With Davish prompt on in Settings → Terminal, zsh and bash (4 and later) there get the same prompt as on servers, after your own startup files. Nothing in it is sent to a server or recorded in the command log.
- **Saved commands in Terminal** (#361): type `;` at the prompt and your saved commands show up next to the cursor; keep typing to filter, pick with ↑↓, and Tab or Enter types the command at the prompt without running it. A saved command can have a short name (`;dv-log` then Tab), tags to group and filter by, and `{{placeholders}}` that are asked for before the command is typed. ⌘⇧P / `Ctrl+Shift+P` searches the saved commands from Terminal and ⌘⇧K / `Ctrl+Shift+K` saves the selected text as one; both are in the Terminal menu too. The `;` list can be turned off in Settings → Terminal.
- **zypper in Packages** (#324): on openSUSE and SLES, Packages now lists what `rpm` installed and what `zypper list-updates` can upgrade, and types `sudo zypper install`, `remove`, `update` and `refresh` into a terminal; All servers → Update packages runs `sudo -n zypper refresh && sudo -n zypper update` there. Reading uses zypper's cache only (`--no-refresh`), so a check never downloads metadata as your user. Updates are not marked as security fixes yet: zypper lists those as patches, not packages.
- **A RAM widget** (#286): how much memory is used, with a ring (small), or used, cache and free on one bar with swap under it (medium). It turns amber at the memory alert threshold in Settings → Alerts and red from 95%, as Monitor and the menu bar do by default. It reads the same collector as Monitor: no command of its own.

### Fixed
- **Linux without a keyring: the server list no longer fails** (no issue yet, found while measuring performance): on a desktop with no Secret Service, such as i3 or sway without gnome-keyring or KWallet, reading whether a server has a saved password failed, and that failed the whole list, so no server showed and none connected, not even with a key. Davish now shows the servers with no saved password or passphrase and logs once why. Key and agent logins connect; only a login that needs a saved password or passphrase says the keychain cannot be read.
- **Packages and All servers → Update packages use `zypper dist-upgrade` on openSUSE Tumbleweed and Slowroll** (#324): a rolling openSUSE is upgraded with `dup`, and `zypper update` there skips the renames, splits and vendor changes a snapshot brings, which can leave the system half upgraded. Davish now reads the system's ID from `/etc/os-release` and types `sudo zypper refresh && sudo zypper dist-upgrade` there; zypper lists what it will install, upgrade and remove and asks before it goes ahead. Leap and SLES keep `zypper update`.
- **Nginx no longer says to install nginx when it runs in Docker** (#370, #358): on a server without `/etc/nginx` whose nginx runs in a container, the Nginx app showed the install command, and following it started a second nginx competing with the container for ports 80 and 443. It now says which running container serves nginx (images `nginx`, `nginx-proxy-manager`, `nginx-unprivileged`) and opens it in Docker; Install nginx on the server anyway still shows the command, for a container that leaves those ports free. Managing that nginx from the Nginx app is still to come.
- Security → Firewall showed an error instead of opening when ufw was missing, needed root or had no rules: the server sent the ufw rules as `null` instead of an empty list, and the tab read their length. The list is now always there, so the tab opens and shows "Not installed" or "Needs root" as it should. The Accepted tab could fail the same way on a server with an empty login history, and is fixed too.
- **Terminal dropped the whole connection now and then while typing**: two keys sent at the same moment (fast typing, a paste right after a key) could reach the SSH library together, and its channel builds every packet in one shared buffer, so the server got a broken packet and closed the connection, taking every tab and Monitor with it. Writes to a terminal now go one at a time and in order.
- Settings → Terminal → Color scheme now says when the Davish scheme is drawn on a solid background because GPU acceleration or Solid background is on, and how to get the glass look back. Before, choosing Davish again after another scheme looked wrong when GPU acceleration was on.
- All servers → Run a command… showed no output (#352): each server's tab ended with its exit code, but the area under the command stayed empty. Since All servers moved onto the Docker layout, the run sat in a page that does not stretch what it holds, so its terminal was 0 pixels tall. The terminal fills the window again.
- Pasting into the Terminal on Linux did nothing (#346): **Paste** in the right-click menu and `Ctrl+Shift+V` failed with `NotAllowedError`, because WebKitGTK does not let the page read the clipboard. The Terminal now reads and writes the clipboard through the app, as the other apps already did. Not tried yet on Linux itself.
- **The sudo password is asked again**: whenever sudo needed a password, Davish showed "Something went wrong." instead of asking for it, in Open with sudo, deleting, saving as root, Docker, nginx, cron, Database and Security. The Wails runtime turned every error into "[object Object]" and dropped its code, so no error reached the interface with its own message either; errors now carry their code again.
- **Open with sudo opens the file ready to edit**: a file opened with sudo that your SSH user cannot write now saves as root straight away (each save still shows its command first), instead of opening read-only with Edit with sudo… to press again. Open with sudo on a file already open in a tab now switches that tab too, or reads it through sudo if its plain read failed.
- Files on a server without SFTP (#344, QNAP QTS ships it turned off) said "The server is not connected" while the server was connected. It now says SFTP is off and where to turn it on (on a QNAP: Control Panel → Network & File Services → Telnet / SSH → Enable SFTP). Each failed attempt also left an SSH session open, and sshd allows 10 per connection, so retrying could end up blocking every app on that server; the session is now closed.
- Docker and other programs showed as not installed when they live outside the PATH sshd gives a command, which is often only `/usr/bin:/bin` (#344, #263). Commands and log streams now also look in `/usr/local/bin` (Docker on Synology), `/usr/local/sbin`, `/usr/sbin`, `/sbin`, `/opt/bin`, `/opt/sbin` (Entware) and Container Station's folder on a QNAP volume, after the server's own folders. Not yet tried on a real QNAP; Services and Logs there still need systemd, which QTS does not have.
- Packages → Programs showed an error and no programs on a server without apt, dnf, yum or apk, such as a NAS (#344). Programs now lists what it finds, and Updates and Installed say there is no package manager Davish knows.
- Logs: a stream that ended with an error, such as `journalctl` missing on QNAP (#344), said "Something went wrong" instead of the reason.
- The support log (`davish.log`) now records when SFTP fails to open, and which log stream ended and why; a report like #344 showed neither.
- **Auto now offers Light when Linux paints the window on the CPU** (#360): on the proprietary NVIDIA driver (or with `DAVISH_WEBVIEW_GPU=never`) WebKitGTK draws without the GPU, but the Auto check timed frames while nothing moved, and those come at the refresh rate on any CPU. So it never offered Light, and the full look stayed on, laggy even on a fast machine. Auto now offers Light whenever the GPU is off, and Check again recommends it.

## [1.15.3] - 2026-11-29

### Added
- **Install with Homebrew and Scoop**: `brew install --cask daeviz/davish/davish` on macOS; `scoop bucket add davish https://github.com/daeviz/scoop-davish`, then `scoop install davish` on Windows. The release workflow updates both repositories after each release (it needs the `TAP_TOKEN` secret).
- **Linux `.deb` package** (Debian, Ubuntu and relatives, amd64): `sudo apt install ./Davish-…-linux-amd64.deb` pulls in GTK and WebKitGTK and adds Davish to the application menu. Built by the release workflow beside the `.tar.gz`; CI builds one on every run.
- **PuTTY `.ppk` keys**: choose a `.ppk` file (from puttygen, format versions 2 and 3; RSA, ECDSA and Ed25519, with or without a passphrase) as a server's key directly, with no export to OpenSSH first. Davish reads it itself and checks the file's MAC, which tells a wrong passphrase from a damaged file, and writes nothing to disk. Version 1 files and Argon2d still say how to convert them in PuTTYgen. Approach learned from [motty](https://github.com/t8y2/motty) (Apache-2.0); the code is our own.
- **GPU processes, like nvtop**: Monitor → GPU now lists the processes on each NVIDIA GPU below the cards: PID, user, GPU, type, utilization, GPU memory and its share of the card, CPU, host memory and the command, sorted by any column. It runs `nvidia-smi` and reads `/proc` for those processes every 3 seconds, only while the GPU tab is open. Where the driver has no `pmon` only compute processes show, without utilization; Windows in WDDM mode shows no GPU memory per process.
- German interface: pick Deutsch in Settings → General → Language; the first time, Davish follows a system set to German.
- **Korean interface** (#327, from @wbg1991): pick 한국어 in Settings → General → Language; the first time, Davish follows a system set to Korean. The cron description now also reads right in languages that put the time after its word.
- **French interface**: pick Français in Settings → General → Language; the first time, Davish follows a system set to French (France, Canada, Belgium, Switzerland). The first draft was made with AI, so wrong or clumsy words are welcome in [Discussion #323](https://github.com/2hjaito/davish/discussions/323).
- **Reorder the Dock**: drag a pinned icon along the Dock to move it, as on macOS. The other icons step aside to show where it lands, and the new order is kept when you let go. It stays between Launchpad and the open apps that are not kept in the Dock, Escape while dragging puts it back, and a click still opens the app. Pins for apps another server's system has keep their places.
- **Hold a widget to edit the widgets**: hold a desktop widget still for half a second and widget editing turns on, as on a phone's home screen, without going through View → Edit widgets. Letting go then opens nothing, and moving without letting go drags the widget as before. A short click still opens the widget's app.
- **Servers reached through a ProxyCommand** (#320, from @nullmax): a server behind a WebSocket relay, Cloudflare Access, AWS SSM or a bastion that only `ProxyCommand` reaches can now be added, or imported from `~/.ssh/config` with its command. Davish runs the command on this computer through your shell, as ssh does, with `%h`, `%n`, `%p`, `%r` and `%%` expanded. A command you type in the server dialog runs at once; one that came from an import is shown first, with the exact line it will run, and Davish asks once and again if the command changes. A host or login with a character the shell would read is refused before it reaches the command. Not for use with a jump server or a control socket.
- **Open with sudo** (#177): a folder or file your SSH user cannot read can now be opened. Right-click it in Files and choose Open with sudo…, or press the same button next to the permission error, in Files for a folder and in Editor for a file. Davish shows the exact read-only command first (`find` to list, `stat` and `head` to read) and runs it through sudo, asking for the sudo password once per session if needed. A file opened this way is read-only; Edit with sudo… saves it as root as before, and deleting still asks first.

### Fixed
- Monitor → GPU now reads AMD and Intel GPUs, not only NVIDIA (#313): a server with a Radeon or an Intel iGPU used to show "No NVIDIA GPU found". On Linux the cards come from the kernel (`/sys/class/drm`: utilization, GPU memory, temperature and power for AMD; the name for Intel, whose driver reports no load there), and the process table from the DRM descriptors each process holds open (`/proc/PID/fdinfo`, the source nvtop uses): GPU time since the last reading and GPU memory. Without root only your own processes are visible. On Windows servers every vendor is read from Windows' own GPU counters (engine load, memory per card and per process); no temperature or power there. Nothing is installed on the server. Not yet tried on a real AMD or Intel GPU; thanks to @tian2992 for the NVIDIA test and the Intel screenshots.
- SSH agent that does not sign (#332, 1Password on Windows): when the agent refuses the login or closes the connection while waiting for you to confirm the key, Davish said "ssh handshake failed" (unreachable), which sends you looking at the network. It now says the agent did not sign, and points at the agent's confirmation prompt and its own log.
- 1Password on Windows showed no prompt for Davish, so every login through its SSH agent waited a minute and failed (#332). 1Password names the app that asks for a key after the parent of the process holding its pipe, and Davish opened from the Start menu or Explorer has only Explorer above it ("process tree is empty" in 1Password's log). Davish now opens the agent's pipe through a copy of itself that runs without a window, and 1Password asks "Allow Davish". Tried on Windows 10 with 1Password from the Microsoft Store. Found on the way: an agent that lists no keys is asked once more a second later (1Password lists none the first time while it is locked), and the "no key found" error now says to unlock 1Password or Bitwarden before pointing at Windows' own agent; Disconnect while the agent waits for you ends that login, where it used to stay waiting behind the next one; trusting a new server's host key no longer shows "Something went wrong" when the connection after it fails, which has its own error dialog.
- Dates followed one fixed order whatever the language (#326, from @wbg1991): the Git app always wrote commit dates in the Vietnamese format, and the menu bar clock, file dates and cron run times always wrote day before month. Each language now writes its own.
- SSH agent that asks you first (Bitwarden): Davish closed the connection after 10 seconds, under a "Confirm SSH key usage" prompt that nobody had answered yet, and logged nothing (#168). While the agent is signing the login, Davish now waits for you, up to a minute (or `DAVISH_AGENT_WAIT` if that is longer), and gives the server a fresh moment to answer once it has signed. The log says when the agent starts signing, how long it took and how it ended, and a handshake that fails for another reason is logged too. If the minute passes, the error now says the agent did not sign in time and to look for its confirmation window.
- Linux: the archive now holds the icon and `install-desktop.sh`, which adds Davish to the application menu. On Wayland (KDE, GNOME) a window's icon comes from a desktop entry, so before this the window showed no icon (#305). Not tried on a Wayland desktop yet.
- Control socket: a server reached through an OpenSSH control socket no longer shows "Connection lost" about 15 seconds after it connects (#301). Davish's keepalive request is not forwarded by OpenSSH's mux proxy, which dropped the connection that sent it. Davish now sends no keepalives over a control socket: the master looks after the server (`ServerAliveInterval`), and a master that exits closes the socket, which Davish still notices. Found by @PlayerFann14.
- Settings: a setting with a long explanation and a row of buttons beside it squeezed the text into a narrow column (the "Dragging windows" row ran to 13 lines in Vietnamese). Dragging windows, When Davish opens, Scrollback, Alert hold and Sudo forget now put the buttons under the text, like the Performance level above (#304).
- Docker: **‹ Containers** on a container's page goes back to the table again; the click did nothing (#310). The app menu read the page's container after going back had dropped it, and the error stopped the page from closing. Items an app adds to the menu bar now also leave it when their part of the window closes; before, they stayed behind.
- All servers → Map: the map had no margin, so its cards touched the edge of the sidebar and the window. It now has the same margin as the list of servers. The title was shown twice and there were two refresh buttons; the title is now "name map" in the window's top bar, and that bar's refresh button reads the map again (before, it only reloaded the list of servers).
- Deleting a server now names the other servers that go through it as a jump host and will connect directly afterwards, so that is seen before you confirm. The rest of the audit after #296 found nothing else to change in the script shortcuts, the updater (signed checksums, no downgrades) or the app lock reset.

## [1.15.2] - 2026-11-26

### Added
- **A picture as the desktop wallpaper** (M53): Settings → Appearance has **Picture** under the wallpaper color: choose a PNG, JPEG or WebP (under 50 MB) from your computer. It is scaled down to 2560 px and kept on this computer, never uploaded, and **Dim picture** darkens it (up to 70%) so icons and text stay readable. **Settings → Performance → Wallpaper picture** switches it off on its own: Beautiful and Balanced show it, Light does not, and without a picture nothing changes or costs anything. On the development Mac a picture added about 30 MB of memory and no measurable CPU or dropped frames (render bench, 3 runs: `scripts/bench.sh --wallpaper`, which anyone can run on their own machine).
- **Dragging windows** (#262): Settings → Performance has a new setting for how a window follows the pointer while you drag it. **Live** is what it was. **Simple** moves the window too, but turns the glass off until you let go. **Outline** moves only an outline and puts the window there when you let go, for computers that paint the window on the CPU, where dragging a big translucent window is slow. Outline has a light tint inside, which **Fill the outline** turns off for the lightest drag. It is Live unless you change it, and the performance levels are unchanged.
- **System logo beside a server's name**: the cards and the list in All servers and the server menu show the logo of the system each server runs (Ubuntu, Debian, Fedora, Arch, Windows, macOS and more). Davish reads it from `/etc/os-release` when the server connects and remembers it; a server whose system is not known yet, or has no logo of its own, shows a plain server glyph
- **Choose what opens when Davish starts** (#273, #281): Settings → General has **When Davish opens**: **All servers** shows the list of servers, **Last server** opens and connects to the one you used last (what Davish always did), and **Nothing** opens the last server's workspace without connecting, for servers behind a VPN or in production. A new install opens on All servers; if you already have servers, you keep Last server.
- **Turn off password login from Security**: Password login in Security is now a switch instead of a command to type in a terminal. Turning it off checks that your key logs in over a new connection, backs up the sshd settings, adds a drop-in file, checks it with `sshd -t` and `sshd -T`, reloads sshd and checks the key again, and undoes the change if the key no longer logs in. It is not offered when a `Match` block or `AuthenticationMethods` would make it lock people out or not apply, or when Davish logs in with a password. The dialog shows the whole script first, and the same switch turns password login back on
- **Duplicate a server** (#257): the copy icon on a card or a row in All servers opens the add dialog filled in from that server, with the name as `name (copy)`, so only what differs is typed. Nothing is created until you save. Passwords, key passphrases and the control socket are not copied.
- **Connect through an OpenSSH control socket** (#240): for logins that only work through OpenSSH, such as an agent that issues certificates on demand (authentik), the server dialog has an **Advanced: use an ssh control socket** field. Start a master yourself (`ssh -M -S <path> -fN user@host`) and give Davish its path: it attaches to that connection, so OpenSSH does the login and Davish never sees your credentials. It replaces the authentication of that server, and works on Linux and macOS only. Tried against authentik by @PlayerFann14.

### Changed
- Disk → Clean up: before a cleanup runs, the confirmation lists the files it would remove (the largest 200, with sizes) for old logs, container logs, core dumps, temporary files and `~/.cache`. The list comes from the same selection as the delete command, read-only. When it is read without root, it says so. The old text claiming that logs being written are not touched was wrong and is gone (#296).
- With a picture as the wallpaper, the menu bar now follows the picture's brightness instead of the theme: light text on smoky glass over a dark picture, dark text on light glass over a bright one, so its labels, icons and clock stay readable (as on macOS). It is worked out once, when the picture is chosen, from the strip at the top and the dim level, and only while the glass is see-through.
- The readings in the menu bar (CPU, RAM, Disk, network) are bigger: the ring, its number and its name grow by about a tenth, so they are easier to read (#288).
- The log now says when the SSH agent could not be reached, and why (for example a Windows pipe that is busy or not there), so a support log can tell "no agent" from "an agent that would not open", and how long the agent took to answer. An agent that waits for you to unlock or confirm, such as Bitwarden's, may need more than the 5 seconds Davish waits: start Davish with `DAVISH_AGENT_WAIT=60` (seconds, 1 to 300) to wait longer (#168).

### Fixed
- Security: Block and Ban refuse an address that would cut you off: `0.0.0.0/0` and other very wide ranges, loopback, and the address Davish connects from (the server tells it through `SSH_CLIENT`). Run in several servers: the typed confirmation now also covers `apt remove/purge`, `find -delete`, `xargs`, `mv`, `cp`, `sed -i`, `tee`, `docker compose down`, `git reset --hard`, `ufw disable` and similar. Database: dropping a system database (`mysql`, `postgres`, `admin`…) is refused, and restoring a MongoDB archive says it replaces each collection of the same name.
- Disk: cleanups were rechecked after #296. Temporary files now need to be neither read nor changed for 7 days and skip a service's private `/tmp`. The Docker stopped-container and unused-volume cleanups list what they would remove. Texts that promised too much now say what is lost: images you built yourself cannot be pulled again, container logs lose their history, `~/.cache` can hold large downloads. Nginx: deleting a site's Let's Encrypt certificate now says Davish cannot see a mail server or other program that may use it.
- All servers: the list scrolls again when its servers are taller than the window, in both the cards and the table. In 1.15.1 it was cut off at the window's edge and the servers below could not be reached (#256).
- A PuTTY `.ppk` key used as a server's private key now gets a clear message with how to convert it (PuTTYgen → Conversions → Export OpenSSH key), instead of a generic "cannot read the private key" (#264). Davish still cannot read `.ppk` itself.
- Disk: the "Old rotated logs" cleanup no longer deletes files like PCP's live archive volumes (`20261125.00.10.0`). It matched any name ending in `.0`-`.9`; now the number must follow a letter, as in `syslog.1` or `auth.log.2` (#296).

## [1.15.1] - 2026-11-24

### Added
- **Server tags** (#243): give a server a short tag such as `local`, `staging`, `prod` or your own (up to 24 characters) in the add/edit server dialog; the tag takes the server's existing color. It shows next to the server name in the menu bar, the server menu, All servers and each window's title bar, with a thin colored line under the menu bar, so you can tell which environment you are in. The server menu and All servers can filter by tag once there are two or more. Servers without a tag look the same as before.
- **Server groups** (#243): the add/edit server dialog has a **Group** field (one level, up to 40 characters, suggesting the groups already in use). **All servers** now uses the same layout as Docker: a sidebar filters by connection state (All, Connected, Failed, Not connected), by group and by tag, each with a count. Servers of one group sit under a folder heading that folds (it remembers how you left it, and shows how many are up and how many alerts), in both the cards and the table. The search matches groups too. With no group on any server, the list looks as before. The server menu in the menu bar is grouped and folds too, and `⌘1…⌘9` number the servers in the order shown (group A is 1, 2, 3, group B is 4, 5, 6); without groups nothing changes.

### Changed
- In All servers, the tag filter moves from a row of buttons to the sidebar, Add, Import and Run a command become icons in the toolbar, and Cards/Table are two icons like in Docker.
- The status dot in the server menu is one color now, the connection state, with the word under each name gone (hover the dot for it). A server's own color, which a tag chip carries, shows as a thin line at the row's edge when it has no tag. The `⌘1…⌘9` hints line up in one column, and a folder's count sits next to its name.

### Fixed
- A server whose login contains `@` can now be saved and imported from `~/.ssh/config`: a Mac joined to a corporate directory (where `whoami` prints `jane.doe@example.com`), SSSD or FreeIPA `user@realm` logins. The name may be up to 64 characters (#249, thanks @andre0xFF).

## [1.15.0] - 2026-11-23

### Added
- The **Widgets** app (Launchpad, Spotlight, Dock if you pin it): a gallery of the widgets with a live preview, how many of each are on the desktop of the server in use, and buttons to add one small or medium. Its icon is three white cards on green.
- A **Docker** widget: how many containers run, and which ones fail their healthcheck or keep restarting (small, or medium with their names). It reads `docker ps` once a minute while Davish is in front and again when you come back to it, for each server that has one, and never asks for a sudo password; a server that has no Docker or wants sudo is left alone until you come back. It is the only widget that runs a command. Not offered on a Windows server.
- A **Services** widget: how many services run as a coloured bar, and which ones failed or keep restarting, small or medium. It reads `systemctl list-units` once a minute while Davish is in front and again when you come back, with the same care as the Docker widget (never a sudo password, a server without systemd is left alone). Docker and Services share one reading code.
- A **Disk** widget: how full the fullest disk is, with a ring (small), or every disk with a bar and its size (medium). It turns amber and red as the disk alert threshold in Settings → Alerts is near and passed, so it is red when the alert would be. It reads the same collector as Monitor: no command of its own.
- Widgets on the desktop: **View → Add widget: Monitor** puts CPU, or CPU, RAM and network with a 15 minute chart, on the desktop of the server in use; Drag one to move it, as you drag an icon; **View → Edit widgets** also makes them small or medium and removes them. Each kind has its own color and icon, so they can be told apart. Each server has its own. Off in the Light performance preset, or on its own in Settings → Performance → Advanced.
- Settings per app. Terminal: color schemes (Davish, Phosphor, Solarized, Dracula), a font of its own, cursor shape and blinking, a solid background and the length of the scrollback (1,000, 5,000 or 20,000 lines). Editor: font size, wrapping, line numbers, marks for spaces and tabs, and what the Tab key inserts. Files: show or hide names that start with a dot.

### Changed
- Monitor stops asking the server for the process list while its window is not on screen (minimized, on another server, or Davish hidden).

### Fixed
- Widgets start right under the menu bar and sit the same distance from the right edge and from the bar, whatever the window width. Before, a row was kept empty at the top and the gap on the right changed with the window.
- Terminal: the grey of stack traces, timestamps and hints (ANSI bright black) is readable on the dark glass; the Davish color scheme sets every ANSI color now.
- Terminal: the progress of a deploy or a script now sits in the title bar, beside the tabs, instead of floating over the output, where it hid the right end of the first lines.
- Shortcut labels read `Ctrl+Shift+U` and `Ctrl+Alt+L` outside the Mac, Touch ID is only mentioned on macOS, the ⋮ buttons in the Git and Docker toolbars match the buttons beside them, and a few layout slips (the Map button in All servers, Disk's legend) are gone.
- Browser: a page that redirects with a relative path (such as `/` to `/ui/`, or adding a trailing `/`) no longer ends on "this address only opens inside Davish" (403).

## [1.14.11] - 2026-11-21

### Added
- Appearance: 8 wallpaper colors (adds pink, yellow, sky and gray) and a color wheel first that opens the system color picker for any color. A new color glides in over half a second.
- Performance: **Check again** times frames with Beautiful on and says which preset suits this machine (Beautiful, Balanced or Light), with the frame rate and a button to use it.

### Changed
- Account: the name sits under the picture and a click edits it in place. Hovering the picture shows a camera; a click chooses a new one or removes it.
- The account picture is kept at 256 px, so it is sharp on Retina screens (pick it again once for the sharp copy).

### Fixed
- Icons and text in windows no longer look soft after a minimize and restore, or when a window sits on a fractional pixel.
- The menu bar, Dock and desktop icons follow a new wallpaper color right away, without waiting or switching windows.
- A long name no longer spills out of the Settings sidebar, the lock screen or the sleep screen.

## [1.14.10] - 2026-11-21

### Fixed
- Lists without a detail pane take the whole width of the window: Security shows all five cards on one row, and the Docker table no longer cuts off its Actions column.

## [1.14.9] - 2026-11-20

### Added
- Git: an account at the top of the sidebar, with a search over the repositories. Its page shows the SSH user, git's name and email, whether HTTPS tokens are stored, the keys in `~/.ssh` and the GitHub/GitLab account the server's keys sign in to (read only; each host is asked on its own, and one the server never reaches is left out).
- Git: repositories are grouped by the user or org of their remote, the account the server signs in as first and those without a remote last.
- Settings: an **Account** pane at the top of the sidebar with your name, picture and the app lock password (moved from Security). The name and picture stay on this computer and show on the lock and sleep screens.

### Changed
- Git: Clone runs with one button when the server has an accepted key or the repository is public, then opens the new repository. Only one that needs a token is typed into a terminal, as before.
- Settings: the Davish card used to open General, so the two were the same; it is now **About Davish** at the bottom of the sidebar, with the version, license and updates.
- The sleep screen shows your picture and name, as on macOS; with the app lock on, waking from it asks for the password.

## [1.14.8] - 2026-11-19

### Changed
- Settings is rebuilt in the style of macOS System Settings: a sidebar with a search field and a colored icon for each pane (General, Appearance, Performance, Menu bar, Dock, Terminal, Editor, Alerts, Security), the chosen pane's grouped cards on the right, and back and forward between the panes you visited. The theme is picked from previews, and menu bar readings each get their own switch. Language and Updates move to General, App lock and sudo to Security. Davish remembers the last pane open.

### Fixed
- All servers now opens with `⌘O` (Ctrl+O). On Windows the webview keeps Ctrl+0 for its zoom and never passes it on, so the `⌘0` from 1.14.7 did nothing there. Thanks @HungNth (#209).
- Docker: the containers table now shows each compose project's icon like the cards do, including projects that run locally built images (they used to get a plain letter).

## [1.14.7] - 2026-11-18

### Fixed
- All servers now opens with `⌘0` (Ctrl+0), next to `⌘1`…`⌘9` for one server each. 1.14.3 had given it `⌘⇧S`, which Services already had, so only one of them ran; `⌘⇧S` is back to Services. Thanks @HungNth (#202).
- Editor: the search and replace fields, buttons and options use the interface's text size instead of about 9px, readable without zooming in. Thanks @HungNth (#202).

## [1.14.6] - 2026-11-18

### Added
- Database: the SQLite row grid sorts (click a column header: ascending, descending, off) and filters by the text a column contains. Davish builds the SQL from the table's real column names; there is still no SQL box, and it still reads 100 rows at a time.

### Fixed
- Run on several servers: pressing Stop right as a command started could miss it and hold the run until the command finished on its own. Davish now sends the stop signal to the command on the server, and a server that still keeps the session going no longer holds the job past 5 seconds.

### Changed
- Linux: the window is now drawn on the GPU (WebKitGTK's own default), so scrolling, moving windows and frosted glass are smooth instead of painted by the CPU. Davish used to keep Wails' workaround that turned GPU compositing off for everyone. Tested on Intel and AMD graphics; on the proprietary NVIDIA driver, where the workaround came from, the GPU stays off by default, and `DAVISH_WEBVIEW_GPU=always` turns it on (with `WEBKIT_DISABLE_DMABUF_RENDERER=1`, unless you set it yourself). `DAVISH_WEBVIEW_GPU=never` turns it off on any machine, and the app log says which policy was used and why. Thanks to @tian2992 for spotting it and testing on Intel, AMD and NVIDIA (#181, #159, #185).

## [1.14.5] - 2026-11-18

### Added
- Docker: a cleaner container table. Each row has the tech logo, the name over its image, a colored state dot, ports as `8080→80` that open on click, a Created column, and restart, stop/start, delete and more buttons always in view. A compose project's containers hang off it with a tree line. The ID moved to the detail page.

### Fixed
- Windows: the close, minimize and maximize buttons are redrawn like macOS's (a darker ring, solid glyphs that stay crisp at 12px, their own colors when pressed and when the window is in the background). Only fills change, so hover and press are lighter than before, with no `filter`.

## [1.14.4] - 2026-11-18

### Added
- Database: click a SQLite table to read its rows in a grid, read-only, 100 to a page. Long text is cut at 200 characters and blobs show only their size, and nothing runs until you click, so the app stays light.

## [1.14.3] - 2026-11-17

### Added
- All servers: a compact **List** view next to the cards (remembered), add, import, edit and **disconnect** servers right from the window, and **⌘⇧S** (Ctrl+Shift+S) to open it. The server menu also has a disconnect button next to each connected server. Suggested by @HungNth and @tian2992 (#178).
- Database: when the server has no `sqlite3`, the SQLite section shows the install command like MariaDB and Postgres do, instead of pointing to Packages. Each engine and the SQLite section sit in their own card.

### Fixed
- Monitor: the line and fill of the metric charts (Memory, CPU, GPU, Network, Disk and the Overview sparklines) no longer spill past the left edge of the card. Thanks @thanhtrung5763 (#186).
- macOS and Linux: the commands shown in confirm dialogs, inspectors and error dialogs can be selected and copied.


## [1.14.2] - 2026-11-17

### Fixed
- Linux: the Davish window shows the app icon in the taskbar and Alt+Tab instead of the default X11 one (#181).

## [1.14.1] - 2026-11-17

### Added
- Settings → Performance: four presets, **Auto**, **Beautiful**, **Balanced** and **Light**, replace the Reduce glass and Reduce motion switches. Each one sets the frosted blur, the window shadow, solid fills, the wallpaper blobs and motion; **Advanced** sets each on its own, and on Linux adds two WebKitGTK workarounds that apply after a restart. **Auto** keeps the full look, times a second and a half of frames at launch without blocking anything, and offers Light (Use Light / Later) when the machine renders in software or drops frames; **Check again** measures once more. Thanks to @tian2992 (#176).

### Fixed
- Terminal: with GPU acceleration on, the last key typed or the screen a program leaves on exit (such as `btop`) no longer waits for the next key or click to appear (#175).
- Reduced glass paints opaque fills and a short shadow, so it is really cheaper to draw: a 96% fill was still blended over the wallpaper on every frame, and the deep shadow was redrawn while scrolling. Thanks to @tian2992 (#174).

## [1.14.0] - 2026-11-17

### Added
- All servers: **Run a command…** runs one command on several servers, each in its own terminal tab, at most four at a time. A tab that asks something (a sudo password, `[Y/n]`) comes forward and you answer there; Davish never types a sudo password for a run. The confirm dialog lists every server and the exact command, and asks you to type the number of servers from three servers or for a command that looks destructive. Exit code per server, Stop all, Run again on the failed ones, and **Update packages** with each server's package manager and `sudo -n`. One line per server in the Command log.
- Command log: **Changes only** (on by default) hides reads and polling, and **Export script…** turns the ticked commands into a bash script that runs them again, each over its own `ssh -t` so sudo can ask. One block per server, Davish's sudo written as a plain `sudo`, content sent on stdin left as a comment (it is never recorded), failed commands only if you include them. Copy it or save it as an executable file.
- Files: the search box has three scopes. **This folder** filters as before; **Subfolders** finds names in every subfolder with `find`; **Contents** finds the lines that contain the text with `grep` (binary files, `.git` and `node_modules` are skipped). Press Enter to search the server: up to 500 results within 30 seconds, with the exact command that ran, a Stop button and a count of the places that could not be read. A content result opens in the Editor at its line; the folder button shows the file in its folder. Read only, never retried through sudo.
- Logs: **Search all** (or Enter in the filter) searches the whole history of a file, the journal or a container on the server, not just the 200 lines on screen, and returns the latest 500 matching lines. For a file, click a result to read the lines around it and page earlier or later without downloading the file (a log of several GB stays quick).
- Import servers from an Ansible inventory (INI): a new tab in the import dialog next to `~/.ssh/config`. It reads `ansible_host`, `ansible_user`, `ansible_port`, the key file and a `ProxyJump` in `ansible_ssh_common_args`, with group variables, child groups and ranges such as `web[01:03]`, and lets you pick a whole group at a time. The file is only read; passwords in it are never read, and hosts with templates, Vault values or a non-SSH connection are listed as skipped with the reason. A YAML inventory says it is not supported yet.

### Fixed
- Database: when the server has no sqlite3, the Find dialog offers the sqlite3 install command for the server's package manager with a Run in Terminal button (the dialog closes so Terminal is not hidden behind it), instead of only pointing to Packages. Each section of the Database app is now a card.
- macOS and Linux: text that should be selectable can be selected and copied again (file paths in the Find dialog, commands in confirm dialogs, Git diffs…). WebKit only reads `-webkit-user-select`, so these places could not be selected.
- Server menu: with many servers the list scrolls, so All servers, Add a server and Import stay within reach (#178).

## [1.13.10] - 2026-11-16

### Fixed
- Installing Docker from Setup also installs the compose plugin (a missing compose package does not stop the install). Nginx's HTTPS dialog checks for certbot first and offers its install command instead of a certbot line that would only fail. Setup says whether the tool is installed already, and no longer fails exactly when the tool is missing. Docker older than 23 reports "Docker is too old" for volumes instead of an unclear error.
- Windows: **Automatic** login now reads the default key files in `~\.ssh` (`id_ed25519`, `id_ecdsa`, `id_rsa`). The path, written with `\`, was never expanded to the home folder, so these files were never tried (#168).
- An SSH agent that does not answer (a pipe nobody serves, an agent waiting for its vault to unlock) no longer leaves the connection stuck on "Connecting…": after 5 seconds Davish moves on to the key files and writes why in the log (#168).
- A key path that points at a folder (such as `~/.ssh`) now says to choose the private key file in it, instead of "Incorrect function" on Windows (#168).

## [1.13.9] - 2026-11-14

### Fixed
- Windows: **Automatic** login uses the keys in the SSH agent of Windows (the “OpenSSH Authentication Agent” service, and the 1Password and Bitwarden agents that listen on the same pipe). Davish only looked for an agent through `SSH_AUTH_SOCK`, which Windows does not set, so only the key files in `~/.ssh` were tried (#164). When no key is found, the message says how to start the service.

## [1.13.8] - 2026-11-14

### Fixed
- Private keys encrypted with aes256-gcm, aes128-gcm, chacha20-poly1305, aes128/192-ctr or aes128/192-cbc (what `ssh-keygen -Z`, Termix and some other tools write) can be used: Davish only read aes256-ctr and aes256-cbc keys and failed with "unknown cipher" (#162). A saved passphrase that does not open the key now says so instead of "Could not read the private key file".

## [1.13.7] - 2026-11-14

### Added
- Git: each commit in the history shows the author's picture, the GitHub avatar of a noreply address or else the Gravatar of the email, over initials colored from the name (the initials stay when no picture loads or the machine is offline). To find a picture, the author's email (or its SHA-256 hash for Gravatar) is sent to GitHub's or Gravatar's image server. Scrolling near the end loads the next commits on its own, up to 1000; Load more only shows past that.
- Apps with a list and a detail (Git, Services, Docker…): drag the line between them to make the list wider or narrower, kept per app; a double click puts it back, arrow keys move it too.

### Changed
- Scroll bars are a thin faint pill, clearer while the pointer is over the area and clearest on the bar itself.

### Fixed
- Connecting: when a server cannot connect, a dialog now says why, with a report (Davish version, OS, auth method, error code, the technical cause, the connection's log lines) you can select or copy into a bug report. It never holds a password, key, host or user name, and your home folder shows as `~`. Clicking the red failure line on a server card opens it again. Before, some failures only said "Something went wrong" and lost their cause, even in the log (#162).
- A private key file saved by Notepad with a byte order mark could not be read; it can now.

## [1.13.6] - 2026-11-13

### Added
- Docker: containers as cards, one per compose project (or lone container), with a technology logo when Davish knows the image (n8n, WordPress, Postgres…), how many of its containers run, its image, published ports that open in the Browser, CPU and RAM; a red edge when one keeps restarting, and a click shows and controls its containers. A compose project's card takes the project's own favicon, or the framework named in `package.json`, `requirements.txt`, `composer.json`, `Gemfile`, `go.mod`… (Next, Nest, Express, Django, FastAPI, Laravel…), read from the project folder over SFTP; nothing runs on the server. A Cards/Table switch in the toolbar; the table by default, and Davish remembers your choice.
- All servers: **Map** on a connected server's card shows where requests go: each nginx site as a chain `domain → nginx :443 → :3000 → container (stack)`, static sites with their folder, and ports open to the outside without a proxy. Alerts come first: a database port open to the Internet, an upstream nobody listens on, a certificate expiring within 14 days, each with a button to the app that fixes it. Below, what runs and the disks. Read only. With four servers or more, a name filter and servers with alerts first.
- Monitor → Overview: the machine's details at the bottom of the page (the separate Info section and the Load · Uptime · Swap · GPU strip are gone: load sits under the CPU figure, swap in use and GPUs join the Hardware card, GPUs only when there are some), four cards, System (boot time, time zone, systemd, who is logged in), Hardware (cores, threads, sockets), Disks (NVMe/SSD/HDD/virtual drives with model, size, partitions and mounts; which mount holds Docker's data and whose volumes and bind mounts, through `docker info` and `docker inspect`, logged in the command log) and Network (LAN, VPN and Docker interfaces with addresses, gateway, DNS). Read only, through `lsblk`, `ip` and `/proc`.
- Launchpad: a **Recent** row at the top of All, with the five apps opened last (from the Dock, Spotlight or Launchpad), remembered across restarts.
- Settings → Dock: put the Dock on the bottom, left, right or top edge (windows and notifications keep clear; autohide comes back from that edge), and a transparent Dock with only the icons.

### Fixed
- Logs: text can be selected and copied. On macOS and Linux WebKit only reads `-webkit-user-select`, so every log line was locked. While a selection is in the view the log holds still (no scrolling, no new lines) so the selection does not slide, and goes on once it is cleared; `⌘C` copies the lines with their breaks. A new button copies the lines shown (after the filter).

## [1.13.5] - 2026-11-12

### Changed
- The sudo password is now forgotten after 15 minutes unused, per server, as sudo itself does; Davish used to keep it until you disconnected or locked the app. Pick 5 minutes, an hour or the whole session in Settings → App lock → Forget the sudo password. Checking sudo's state does not count as a use.

## [1.13.4] - 2026-11-11

### Fixed
- Docker: logged in as a user outside the `docker` group, the container, image and volume lists and start, stop, restart, remove and new network/volume no longer stop at "needs root": Davish runs the same command again through `sudo`. With no password needed it just runs; otherwise the app offers "View with sudo…" and asks once per session, as Services and Nginx do (#117). Lines typed into Terminal (run, pull, exec, compose) are unchanged.
- Cron: logged in as a user who may use sudo, Cron also shows root's crontab, and adds, edits, removes, enables and disables its jobs through `sudo crontab -u root -`. The old crontab is backed up in `/root` first, and the confirmation shows the exact command and warns that the job runs as root. Unreadable files in `/etc/crontab` and `/etc/cron.d`, and a job's recent runs, are read through sudo too. When a password is needed, "View with sudo…" asks once per session (#117). A user without sudo does not see root's crontab. Files in `/etc/cron.d` are still edited in Editor.
- Logs: a log you may not read (the system journal outside the `adm`/`systemd-journal` groups, root's files, docker outside the `docker` group) is followed again through `sudo`: right away when no password is needed, else "View with sudo…" asks once per session (#117). The password only goes on the stream's stdin, never on a command line or in the audit log; when sudo turns it down it is forgotten and asked again.
- Files and Editor: logged in as a user who is not root, deleting root's files and editing read-only files no longer only fall back to Terminal (#117). Delete: when the server refuses, Davish runs the confirmed `rm` again through `sudo`. It never deletes as root `/`, the system folders (`/usr`, `/boot`, `/proc`…), home folders, or the files needed to log in (`/etc/passwd`, `/etc/shadow`, `/etc/sudoers`, `/etc/ssh`…). Editor: "Edit with sudo…"; saving shows the exact command, then writes through `sudo` (a temporary file `mktemp` creates, owner and permissions kept, a backup), and refuses if the file changed since it was opened. The sudo password is asked once per session; the prompt's Terminal button types `sudoedit`. Deleting in Disk also goes through `sudo`, within Disk's own refusals.
- Disk: logged in as a user who is not root, the cleanups that need root (the journal, old logs in `/var/log`, apt, dnf, crash dumps, `/tmp`, snap, container logs) run through `sudo` once confirmed instead of only being typed into Terminal (#117); the Terminal button stays. With the session's sudo password, Davish measures the disk and what can be cleaned as root; without it, "Measure with sudo…" shows the exact command first. Emptying a root's file runs again through `sudo` too, within Disk's refusals. The user's own caches (`~/.cache`, npm) always run as the user.
- Security: blocking and unblocking with ufw, and banning and unbanning with fail2ban, no longer need passwordless sudo: Davish runs them through `sudo`, asking for the sudo password once per session as the other apps do (#117). What needs root to read (`lastb`, the ufw and fail2ban status, logins in the journal) is read as root when it can be; when a password is needed, "View with sudo…" shows the exact command. Turning ufw on and password logins off, which could lock you out, stay in Terminal only. Users who may not use sudo are not offered the prompt.
- Database: when only root may connect to MariaDB or PostgreSQL, Davish no longer needs passwordless sudo: listing, creating, dropping, dumps and restores run through `sudo`, asking for the sudo password once per session (#117), with "View with sudo…". The password is never on a command line: SQL follows it on stdin, dumps are still written by the user into `~/db-backups`, and a restore hands sudo the password line before the dump. Users who may not use sudo are not offered the prompt.

## [1.13.3] - 2026-11-11

### Added
- Monitor on Windows servers: CPU per core, memory and swap, drives, network, disk throughput, GPUs, processes, system info and service/container alerts, read through Windows PowerShell 5.1 and CIM over SSH. Nothing is installed on the server. Load average, I/O wait and steal time do not exist on Windows and are hidden. Works whether the server's SSH shell is cmd.exe or PowerShell.

### Fixed
- Monitor on a Windows or macOS server no longer waits for the first reading for ever. Davish now detects the server's operating system right after it connects, in the background, so connecting is never held up by it; Monitor says it does not support that system yet (or that the server returned no readings) instead of retrying in silence. Linux servers are unchanged.
- Terminal on a Windows server opens the plain login shell instead of sending it a Linux-only start line.

### Changed
- Apps that need a POSIX shell (Services, Docker, Git, Logs, Cron, Nginx and the rest) are hidden from the Dock, Spotlight and the Go menu on a Windows server, and shown greyed out in Launchpad with the reason. Nothing changes for macOS servers except Monitor, which now says it does not support them yet instead of waiting.

## [1.13.2] - 2026-11-11

### Added
- Spanish (Spain) interface: pick Español in Settings → Appearance → Language; the first time, Davish follows a system set to Spanish. The translation is a first draft, to be reviewed by a native speaker (#124).

### Security
- Built with Go 1.27.4, which fixes an HTTP/1 server crash in net/http (GO-2026-6859).

## [1.13.1] - 2026-11-11

### Fixed
- Command confirmation: the Run in Terminal button sits in the bottom row with a label instead of a small icon beside the command; long commands wrap at spaces, so an IP address or a path is not cut in two.
- Settings: the language is picked from a list instead of a row of buttons, so more languages fit.

## [1.13.0] - 2026-11-10

### Added
- Database: MongoDB (installed on the server). Lists databases with their collections and size, creates a database with a user and a random password, deletes, dumps and restores (`mongodump`/`mongorestore`), and opens a tunnel for Compass. With authentication on, log in once with fields or a connection string; Davish tries it first and only then keeps it in this computer's keychain (like the SSH password), with "Forget login". The connection string only travels on stdin, never on a command line or in the command log.
- Database: SQLite. Add a file by path, with Find, or by right-clicking a `.db`/`.sqlite`/`.sqlite3` file in Files → "Open in Database". Shows tables and rows (opened read-only), backs up safely while an app writes, and restores with a line typed into Terminal.
- Database: Find (read-only) looks for the database servers running and the SQLite files on the server.
- Database: "How does Davish connect?" explains where commands run and how passwords are kept.

### Fixed
- Nginx: logged in as a user who is not root, enabling, disabling, removing, creating and editing a site, testing and reloading no longer only fall back to Terminal: Davish runs the confirmed command again through `sudo`, asking for the sudo password once per session as Services does (#117). `certbot` stays in Terminal, since it may ask questions.

## [1.12.3] - 2026-11-10

### Fixed
- Sudo: "a password is required" is recognized on servers not set to English (sudo runs with `LC_ALL=C`); two actions needing the password at once now share one prompt instead of the first one vanishing; servers with `requiretty` (older CentOS/RHEL) fall back to Terminal instead of failing; a user in none of the sudo, wheel or admin groups is warned before typing the password, with Terminal offered first.

## [1.12.2] - 2026-11-10

### Fixed
- Services: logged in as a user who is not root, start, stop, restart, removing a service and its journal are no longer refused (#76, #113). Davish runs them again through `sudo`: right away when sudo needs no password, else after asking for the sudo password once per session. The password is kept in memory only, never on disk, in the keychain or in a log, reaches sudo on stdin, and is wiped when you disconnect, lock the app or choose File → Forget sudo password. The prompt shows the exact `sudo …` command and can run it in Terminal instead.

## [1.12.1] - 2026-11-10

### Added
- Security: tick several addresses to block (or unblock) them at once. One dialog lists the exact command for each; they run in turn, and any that fail or need a sudo password are typed into Terminal.

### Changed
- Security: Failed logins and Blocked are full-width tables (IP, tries, users tried, last try, status, Block/Unblock on the row) with selectable text. Clicking a row opens its detail below instead of in a pane on the right.

## [1.12.0] - 2026-11-10

### Added
- Security: block or unblock an IP with ufw, ban or unban it with fail2ban, right in the app. The dialog shows the exact command and runs it once you confirm (`sudo -n`, when sudo needs no password); a small Terminal button beside the command types it into Terminal instead. When sudo needs a password, Terminal opens as before. A warning when the address has an open login session (it may be you) or ufw is off.
- Security: copy an IP from its detail pane or from the tables; IPs in tables can be selected.

### Changed
- Security: sections on the left, data on the right (Overview, Failed logins, Blocked, Users tried, Successful logins, Open sessions, Firewall, Password login), with a filter by IP or user. Clicking an overview tile opens its section, such as Blocked listing every blocked address and whether ufw or fail2ban blocks it.
- Security: ufw and fail2ban status is read through `sudo -n` when it can be, so blocked addresses show without logging in as root.

### Fixed
- The Database and Deploy windows had no title bar (no close, minimize or maximize buttons, nothing to drag them by) and a see-through background; Database's Dump, Restore and Delete looked like plain browser buttons.

## [1.11.0] - 2026-11-10

### Added
- Security: a 7-day overview at the top of the app: failed logins, unknown users, addresses, banned, successful logins; failed logins per hour (hover or use ←/→ to read each hour); the addresses and user names tried most; open sessions (`who`).
- Saved commands: keep commands with a name for one server or every server, type one into Terminal in a click (it does not run on its own), find them in Spotlight; a warning when a command looks like it holds a password, token or key. Command log: every line can be typed into Terminal again or saved as a command.
- All servers window (server menu → All servers…, Launchpad, Spotlight): a card per server with its connection, CPU, memory, `/` disk, load, uptime, network, alert count and latest alert; connect or switch to a server from its card. Readings are collected only while the window is open.
- Launchpad groups apps (Files & terminal, Monitoring, Web & containers, Security & access, Development, System) with a tab per group; the arrow keys move across groups; pinned apps always show their mark; a "Restore the default Dock" button (click twice).

### Fixed
- Spotlight: a result's name (such as "Help: Services") is no longer cut to a few letters when its description is long.

## [1.10.1] - 2026-11-09

### Changed
- Menu bar: each reading is a gauge open at the bottom, with the number inside and its name below; each one has a fixed width, so a changing value no longer shifts the others. The menu bar is a little taller (34px).

## [1.10.0] - 2026-11-09

### Added
- Menu bar: each reading has a small ring and its name; hover it for the value, details and the last 15 minutes as a chart. Load, Disk I/O and GPU (only when the server has an NVIDIA GPU) are new; Swap and Uptime can be turned on in Settings → Menu bar, which turns each reading on or off.

## [1.9.0] - 2026-11-09

### Added
- Simplified Chinese interface (简体中文): pick it in Settings → Appearance → Language; on a Chinese system Davish picks it the first time. Release notes show in English.

### Changed
- Release notes come in English and Vietnamese; the update dialog shows the ones in your interface language.

## [1.8.2] - 2026-11-09

### Fixed
- Updates: when GitHub fails a download (like the 504 outage on 2026-11-09), Davish tries again and then downloads through the GitHub API instead of giving up.
- A failed update now says so at the top of the dialog, naming the step that failed (checking or downloading), with Try again, Download manually and Details. Details show the error code and the updater's log lines, with Copy for a bug report and a button to open the log folder.

## [1.8.1] - 2026-11-09

### Fixed
- Windows and Linux: the Davish window was always maximized and could not be moved to another monitor or minimized. The menu bar now ends with Minimize, Maximize/Restore and Close; drag the empty part of the menu bar (the stats and clock) to move the window, double-click it to maximize or restore, and drag the window's edges to resize it (#93).

## [1.8.0] - 2026-11-09

### Added
- Settings → Dock: pick the Dock size (Small, Medium, Large) and turn on Automatically hide. The Dock slides below the screen; move the pointer to the bottom edge to bring it back, and maximized or snapped windows use that space.

### Fixed
- Disk: the folder, Large files and Clean up lists did not scroll, so the rows at the bottom were cut off; they scroll now.

## [1.7.0] - 2026-11-08

### Added
- Docker, Nginx, Git and Database: when the server lacks the program, the app says so and shows the install command for the server's Linux (apt, dnf, yum, apk), with enabling the service. "Run in Terminal" types the command for you to read and press Enter. Docker is installed from the distro's packages and adds you to the `docker` group (the app says this group is as good as root, with a button to reconnect). Once installed, coming back to the window opens the app (#79). An SSH user without sudo is told to ask an administrator, with no command.
- Disk: opening a disk scans it once and shows an overview: a bar split into measured folders, deleted files still held open, what could not be measured and free space. What could not be measured comes with the reason: folders the SSH user cannot read (with a `sudo du` command typed into a Terminal) and deleted files a process still holds. When sudo needs no password, Davish measures as root and sees everything.
- Disk: folders as a tree that opens in place, and a Large files tab (from 50 MB). Delete a folder or file, or empty a log file, after seeing the exact command; from 1 GB, or for a folder with contents, type its name. System folders, Docker and database data and home folders cannot be deleted from here.
- Clean up: Docker is split into unused images, stopped containers, build cache, volumes (with a warning that they hold data) and container logs over 10 MB; plus crash dumps, temporary files older than 7 days, old snap revisions, `~/.cache` and the npm cache.

### Changed
- On first start the Dock pins only the everyday apps: Terminal, Files, Monitor, Services, Docker, Logs, Editor, Settings. Other apps open from Launchpad or Spotlight and can be pinned as before. A Dock you already pinned or unpinned stays as it is.

### Fixed
- Git: a server without git used to show "No repository"; it now says git is missing and offers to install it.
- Long commands in the "needs root" box no longer break in the middle of a word.
- Docker clean up used to run `docker system prune -f`, which only removes dangling images, so the disk stayed full while the app reported many GB freed. Each kind now has its own command that matches the size shown.
