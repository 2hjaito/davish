# Davish features

**English** · [Tiếng Việt](FEATURES.vi.md) · [Back to README](README.md)

Every app in Davish, what it does and what it runs on the server. The interface is in English, Vietnamese, Simplified Chinese, Spanish, German, Korean or French; screenshots show demo data from the browser preview, and some are still of the Vietnamese interface.

## Remote Desktop

A server can be saved as **RDP**. Opening its card starts the computer's own Remote Desktop client: Remote Desktop Connection (`mstsc`) on Windows, FreeRDP (`xfreerdp`) on Linux. Davish does not include an RDP client, and it does not open a shell or any of the SSH apps for that server. macOS is not supported yet.

The optional password is stored in the system keychain, never in Davish's config. Windows receives it through Credential Manager (`TERMSRV/<host>`), not on a command line, and only for an entry Davish itself wrote. A password already saved in Remote Desktop is left alone. That copy stays outside Davish's lock, and the dialog says so. Linux receives it on the client's standard input (`/from-stdin`). Nothing is written to an `.rdp` file or a temporary file. Leave the password empty and the client asks for it.

## SFTP-only

A server can be saved as **SFTP only** instead of a full SSH login. Davish still connects over SSH, checks the host key and signs in the same way, then opens only the SFTP subsystem. It never starts a shell and never runs a command on that server, which is what a hosting account with `ForceCommand internal-sftp` allows.

Opening it lands in Files. Upload, download, rename, delete of a file or an empty folder, and the Editor and Viewer all go through SFTP. A folder that still has something in it is not deleted: that would walk names that could be swapped for links. Terminal, services, Docker and the other apps are not offered (Launchpad shows them greyed out), and so are the Files actions that need a command: search across the tree, compress, and anything with sudo. A server saved before this choice existed, and anything imported from PuTTY, Tabby or `~/.ssh/config`, stays a full SSH login.

## Terminal

xterm.js with tabs, copy/paste, GPU rendering, and an optional powerline prompt injected into bash at login, with nothing written on the server.

**Tab on This Computer**: the **+** button (or the Terminal menu) also opens your own shell on the computer running Davish, beside the server's tabs: your login shell on macOS and Linux, PowerShell or cmd on Windows, starting in your home folder. It works with the server disconnected, uses the same color scheme and font, and typing `;` lists your saved commands for every server. With Davish prompt on, zsh and bash (4 and later) get the same powerline prompt as on servers, after your own startup files. Nothing in it reaches a server or the command log.

**Pick a shell**: the **+** menu lists the shells this computer has, not one guessed: your login shell and the others in `/etc/shells` on macOS and Linux; PowerShell, Windows PowerShell, Command Prompt, Git Bash and each WSL distribution on Windows (WSL is asked only when the menu opens). The last one picked is what **Tab on This Computer** opens next time.

**Drag tabs** left or right to change their order; the others slide over. A deploy's progress bar, with its Stop button, floats at the right so the tabs never jump.

Settings → Terminal changes how it looks and what it keeps: a **color scheme** (Davish, Phosphor for green on black like an old CRT, Solarized or Dracula; any scheme but Davish draws on a solid background), a **font** installed on your computer (left empty, it uses the app's monospace font), the **cursor** (bar, block or underline, blinking or not), a **solid background** in place of the frosted glass (always on with GPU rendering, Performance → Solid fills or a color scheme) and how many lines of **scrollback** each tab keeps (1,000, 5,000 or 20,000). On macOS, Option types the characters of your keyboard layout (`|`, `~`, `{`); **Use Option as Meta key** makes it send shell shortcuts such as ⌥B and ⌥F instead. Every change reaches open tabs at once.

<img src="assets/screenshots/en/desktop.png" alt="Terminal, Git, Monitor and Files" width="100%">

<img src="assets/screenshots/en/settings-terminal.jpg" alt="Settings → Terminal with the Phosphor color scheme" width="100%">

## Saved commands

Keep the commands you type often, each with a name, for one server or every server. One click types a command into the server's Terminal for you to check and press Enter; nothing runs on its own. Spotlight (`⌘K`) finds them by name or command, and every line of the Command log can be typed into Terminal again or saved as a command. They are stored on your computer, in plain text: when a command looks like it holds a password, token or key, Davish warns you before you save it.

<img src="assets/screenshots/en/snippets.jpg" alt="Saved commands" width="100%">

Saved commands also work without leaving Terminal:

- **Type `;` at the prompt** and your saved commands show up next to the cursor. Keep typing to filter by short name or name, pick with ↑↓, then Tab or Enter types the command at the prompt, not run. Give a command a **short name** such as `dv-log` and `;dv-log` then Tab gets you there in one go. Esc closes the list; when it is closed, every key goes to the shell as usual. Turn it off in Settings → Terminal.
- **⌘⇧P** (`Ctrl+Shift+P` on Windows and Linux) opens a search over the server's saved commands; **⌘⇧K** saves the text selected in Terminal as a new command. Both are also in the Terminal menu and, outside macOS, in the right-click menu.
- **Tags** (Docker, Deploy…) group commands and filter the list. **`{{placeholders}}`** such as `docker logs -f {{container}}` are asked for before the command is typed; values are typed as they are, without quotes, and a value whose name looks like a password is never remembered.

<img src="assets/screenshots/en/terminal-snippets.jpg" alt="Typing ; in Terminal lists saved commands next to the cursor" width="100%">

## Command log

Every command Davish ran on a server, with its exit code and how long it took; any line can be typed into Terminal again or saved as a command. **Changes only** (on by default) hides the reads and polling, leaving what an action changed. **Export script…** turns the ticked commands into a bash script that runs them again, each over its own `ssh -t` so sudo and other prompts can ask: one block per server, the time and app above each line, Davish's sudo written as a plain `sudo` (never a password), and content sent on stdin, such as a file written as root, left as a comment because it is not recorded. Failed commands stay out unless you include them. Copy it or save it as an executable file; nothing runs from the dialog. What went through SFTP (saving, renaming, uploading) is not in the log.

<img src="assets/screenshots/en/audit-export.jpg" alt="The Command log exported as a script" width="100%">

## Files

Finder-style browser over SFTP: upload, download, drag and drop from your OS, rename, delete, compress, and copy between servers through your machine. Hold a file and drag a little: a ring of actions opens around the pointer (open in Editor or Terminal, rename, delete, compress, copy the path, add to desktop); drop on a slice to pick it, in the middle or with Esc to cancel. Right-click empty space to create a file or folder in the folder on screen; Davish never overwrites an existing file.

In the sidebar, `/etc`, `/var/log`, `/opt` and `/tmp` have their own icons (settings, logs, packages, temporary), easier to scan as a Mac's sidebar is.

**Drag to another Files window**: drop files on a second Files window, or on a folder in it, to move them there, asked first as a drop on a folder is; a window of another server copies them instead. The target window lights up while you drag.

Right-click a folder in the sidebar or in the path bar to open it, open a terminal there, add it to the desktop or copy its path. A folder of another server in the sidebar gets the same menu, without the desktop, and its terminal opens on that server.

**Run in Terminal** is in the right-click menu of a file that can be executed, or whose name ends in `.sh`: a terminal tab opens in the file's folder with `./name` typed (`sh ./name` when it has no execute bit), and nothing runs until you press Enter, so you can read or change the line first.

**Details pane**: the **i** button in the toolbar (`⌘I`) opens a pane beside the list. For the selected item: kind, size, date modified, permissions (`rwxr-xr-x` and octal), owner and group by name, a link's target and the full path, with buttons to open it, copy the path or show its menu. At the top, as tall as the pane at most and scrolling on its own, it previews a picture or the first 400 lines of a text file, read a moment after you pick it so moving down the list reads nothing; scroll the pane to reach the details. Markdown is drawn formatted (headings, lists, code, quotes, tables), with **Source** to see the text as written: links show where they point but are not opened, images are named but not loaded, and HTML in the file stays text. The preview's text can be selected and copied. A file over 256 KB (a picture over 20 MB) or one that is not text says so instead. A file named like one that holds secrets (`.env`, `*.pem`, `*.key`, `id_rsa`, `*credentials*`, `.pgpass` and a few more) is not read until you press **Show**; it goes by the name only, so a secret in another file still shows. Drag the pane's edge to make it wider. Several selected show their count and total size; with nothing selected the pane describes the folder on screen. It hides itself when the window is too narrow for both.

![The details pane beside the file list, previewing a picture](assets/screenshots/en/files-details.jpg)

Settings → Files can hide names that start with a dot (they show by default); it only tidies the list, the files stay on the server.

Settings → Files → **Show folder sizes** gives folders a size in the Size column, like files; sorting by size and the total of a selection count them too. `≥` means part of the folder could not be read or is on another disk, `--` that its size is unknown; hovering says why. It is off by default, because measuring makes the server read everything in the folder: `du` runs for each folder you open, for at most 30 seconds, and stops when you leave. Not on SFTP-only servers or Alpine.

The search box filters the folder on screen. Pick **Subfolders** or **Contents** and press Enter to search the server instead: `find` by name across the whole tree, or `grep` through the files for a line (binary files, `.git` and `node_modules` are skipped). Up to 500 results arrive in a few seconds with the exact command that ran; a content result opens in the Editor at its line, and the folder button shows it in its folder. Places the account cannot read are counted, not retried as root, and **Stop** ends a long search.

![Searching file contents on the server](assets/screenshots/en/files-search.jpg)

## Desktop shortcuts

Drag a file, folder or script from Files onto the wallpaper, or right-click it and choose "Add to desktop" (`⌘⌥P`). Double-click to open: folders in Files, files in the Editor, scripts in a terminal tab. Each server has its own desktop, so staging's `deploy.sh` never shows on production. Right-click an icon and choose Customize (`F2`) to give it your own name, one of the built-in icons with a color, or a picture from your computer, as an alias would: the file on the server keeps its name, and the run dialog always shows the real one. Davish stores the path and these choices on your computer, never the file's content.

The first time a script runs, Davish shows the server name and the exact command. Choose "Run directly next time" and it runs right away from then on, as long as the script is unchanged; if it was edited, Davish asks again with a warning. While it runs, the terminal shows the elapsed time and a **Stop** button, and the icon shows an X; both send Ctrl-C to that session. A notification reports the end with the exit code, and every run goes in the command log.

![A script running from a desktop shortcut](assets/screenshots/shortcuts.jpg)

## Widgets

Small live views on each server's desktop, behind your windows: **Monitor** (CPU, memory and network), **Disk**, **RAM** (used, cache and free, with swap), **Docker** health, **Services** and **Servers** (every server as a monogram with its connection dot; a click switches to it). Each comes small or medium, and a click opens its app. Add one from the Widgets app or **View → Add widget**; in edit mode, drag one where you want it (it stays on the half row you drop it on, and what is below moves down just enough), change its size or remove it. Monitor, Disk and RAM show what the menu bar already reads, with no command added; Docker and Services run one read-only list a minute while Davish is in front. **Settings → Performance**, or the Light preset, turns them all off.

## Editor

CodeMirror 6 with highlighting for nginx, YAML, JSON, shell, env and config files. Atomic saves that keep mode and owner, backups under `/etc`, and a warning if the file changed on the server. A file you cannot write opens read-only, with **Edit with sudo…**: saving then shows the exact command and writes the file as root, or use `sudoedit` in a terminal.

Settings → Editor sets the font size, wrapping of long lines, line numbers, marks for spaces and tabs (to spot a tab in a YAML file) and what the Tab key inserts (2 spaces, 4 spaces or a tab), next to the backup choice.

## Viewer

Double-click a picture (PNG, JPEG, GIF, WebP, AVIF, BMP, ICO or SVG) or an MP4 video in Files and it opens in the Viewer instead of the Editor; ← and → go through the other pictures and videos in the same folder, and Space plays and pauses. Nothing is downloaded to disk: Davish reads the file over SFTP while it is shown, at most 8 MB at a time, through a link that reaches that one file only and stops working when the app locks, the server disconnects or the file is closed. Playback pauses the moment Davish locks and comes back paused at the same second after unlocking. Whether a video plays depends on the system's decoders, and one the system cannot decode says so instead of a blank window. On Linux video does not play yet: WebKitGTK cannot stream it from the app, so the Viewer says so. Other video formats and audio are not supported yet.

## Logs

Follow a unit's journal, a file or a container. Filter, pause, highlight errors, and click a file path to open it in the Editor at that line. A log you may not read is followed again as root through `sudo`.

The filter only sees the lines on screen. **Search all** (or Enter in the filter) searches the source's whole history on the server and returns the latest 500 matching lines: `grep` for a file, `journalctl -g` for the journal, `docker logs | grep` for a container. For a file, click a result to read the lines around it, then page earlier or later; `sed` reads just that page, so a log of several GB is never downloaded.

![Reading around a match in a log file](assets/screenshots/en/logs-search.jpg)

<img src="assets/screenshots/logs.jpg" alt="Logs with clickable file paths" width="100%">

## Monitor

CPU per core, memory and swap, disks, network per interface, GPUs (NVIDIA, AMD, Intel), processes. RAM and disk alerts you can tune.

Below the charts, **Overview** describes the machine in four cards: the system (OS, kernel, virtualisation, when it booted, time zone, systemd, who is logged in), the hardware (CPU model, cores and threads, memory, swap), the disks (each drive marked NVMe, SSD, HDD or virtual, with its model, size and what is mounted on it; a mount opens Disk; with Docker, the mount holding Docker's data is tagged and each mount lists the compose projects or containers whose volumes and bind mounts live there) and the network (interfaces sorted LAN, VPN such as Tailscale or WireGuard, then Docker bridges, with their addresses, the default gateway and DNS). Read once with `lsblk`, `ip` and `/proc`; servers without them just show less.

Below the GPU cards, a **Processes** table lists the processes on the GPUs, like nvtop: PID, user, GPU, type (compute or graphics), utilization, GPU memory and its share of the card, CPU, host memory and the command line, sorted by any column. On NVIDIA it reads `nvidia-smi` (`--query-compute-apps` and a one-second `pmon` sample) and `/proc` for just those processes, every 3 seconds and only while the GPU tab is open. Where the driver has no `pmon` (MIG mode, some older drivers) only compute processes show, without utilization; Windows in WDDM mode does not report GPU memory per process; a process `nvidia-smi` sees but the login does not (`nvidia-smi` in a container) keeps its name, without user, CPU or host memory. AMD and Intel GPUs have no `nvidia-smi`: on Linux Davish reads the cards from `/sys/class/drm` (AMD: load, GPU memory, temperature, power; Intel: the name only, as its driver gives no load there) and each process's GPU time and memory from the DRM descriptors in `/proc/PID/fdinfo`, the same source nvtop uses, so the utilization column fills in from the second reading and a login that is not root sees only its own processes. On Windows every vendor comes from the GPU performance counters (engine load, memory per card and per process), without temperature or power.

On a Windows server (OpenSSH, Windows PowerShell 5.1, nothing installed) Monitor reads the same figures through PowerShell and CIM: CPU, memory, drives, network, disks and processes. Windows has no load average, I/O wait or steal time, so those are left out. The other apps that need Linux (Services, Docker, Logs, Cron, Nginx…) are not available on Windows servers yet; Launchpad shows them greyed out.

On a FreeBSD server (9.x to 14.x, base tools only, nothing installed) Monitor reads CPU, memory, swap, disk usage, network, uptime and processes through `sysctl`, `swapinfo`, `netstat`, `df` and `ps`. FreeBSD keeps no I/O wait or steal counters, so those stay at zero; disk reads and writes and GPUs are not read, and Overview leaves out the drives and network interfaces. Terminal, Files, Editor, Cron, SSH keys, Git, Database and Logs open there too. The apps built on systemd, apt, Docker or GNU tools (Services, Packages, Docker, Ports, Disk, Security, Nginx, Ollama) are greyed out for now.

## All servers

Every server in one window, from the server menu, Launchpad or Spotlight: connected or not, CPU, memory, the `/` disk, load, uptime and network, with its alerts (a failed service, a restart loop, a full disk…) counted and the latest one shown. Connect a server or switch to it from its card, or **Connect all** the servers shown that are down: four at a time, with a Stop, and nothing on its own at launch. A new host key, a proxy command to confirm or a password that is not saved never pops up one dialog after another; those servers are listed when the run ends, each with its button. Readings are collected only while the window is open, over the same session Monitor uses.

**Saved logins.** In the server form, tick **Keep this login for other servers** and the user, login method, key path and password or passphrase are kept for the next server: pick it under **Saved login** and they are filled in, the secret copied to that server when you save. Secrets stay in the system keychain, sealed by the app lock. A server keeps its own copy: changing or removing a saved login (Settings → Security) changes no server.

**Map** on a connected server's card shows which requests reach which program: each nginx site as a chain `domain → nginx :443 → :3000 → container (stack)`, static sites with their folder, and ports open to the outside that no site proxies to. A database port open to the Internet, an upstream nobody listens on and a certificate expiring within 14 days are flagged at the top, each with a button to the app that fixes it; every link opens its app (Nginx, the Browser, Docker at that container). Below, what runs (compose stacks and listening programs) and the disks. It only reads what Nginx, Ports, Docker and Disk already read. The window filters by name, host, tag or group, and with four servers or more it can put servers with alerts first. **List** shows every server as one compact row (readings, alerts, map, connect or disconnect, edit), and the window adds, imports, edits and disconnects servers itself. `⌘O` (Ctrl+O) opens it from anywhere.

**Groups and filters.** Give a server a **Group** in its dialog (one level, up to 40 characters) and the window lists its servers under folder headings that fold, in the cards and in the table; a folder shows how many of its servers are up and its alerts, and remembers if you folded it. The sidebar filters by connection state (All, Connected, Failed, Not connected), by group and by tag, each with a count, and the search matches names, hosts, tags and groups. With no group on any server the list looks as it always did. The server menu in the menu bar groups its servers the same way, and `⌘1…⌘9` follow the order it shows: group A is 1, 2, 3, group B is 4, 5, 6.

**Tags** tell environments apart. In the add or edit server dialog, pick `local`, `staging` or `prod`, or type your own (up to 24 characters); the tag takes the server's color. It shows next to the server's name in the menu bar, the server menu, this window and every window's title bar, and a thin line in that color runs under the menu bar, so a red `prod` stays visible whichever app is open. With two tags or more, the server menu and this window filter by tag, and the search here matches tags too. Servers without a tag look exactly as before.

**Duplicate** (the copy icon on a card or a row) opens the add dialog filled in from that server: host, port, user, how it logs in, key path, jump server, group, tag and color, with the name as `name (copy)`. Change what differs and save; nothing is created until you do. Passwords and key passphrases are not copied, and neither is an ssh control socket, which belongs to one server. Each server shows the logo of the system it runs (Ubuntu, Debian, Fedora, Arch, Windows, macOS and more) beside its name, in the cards, the list and the server menu. Davish reads it from `/etc/os-release` when the server connects and remembers it, so it is there before the next connection; until then, and for a system without its own logo, the name has a plain server glyph.

**PuTTY keys.** A `.ppk` file works as the key of a server like any OpenSSH key (puttygen format versions 2 and 3; RSA, ECDSA and Ed25519; with or without a passphrase). Version 1 files and Argon2d keys are not read; in PuTTYgen use Conversions → Export OpenSSH key for those.

<img src="assets/screenshots/en/servers.jpg" alt="All servers in folders by group, with tags" width="100%">

<img src="assets/screenshots/en/server-menu.jpg" alt="The server menu, grouped, with tags and the ⌘1…⌘9 numbers" width="100%">

**Run a command…** runs one command on the servers you tick, as `ssh server command` would: each server in its own terminal tab, at most four at a time, the rest waiting their turn. When a server asks something (a sudo password, `[Y/n]`), its tab comes forward and you answer there; Davish never types a sudo password for a run. The confirm dialog shows every server and the exact command; from three servers, or for a command that looks like it removes, stops or overwrites something, you type the number of servers to go ahead. Each tab ends with its exit code; **Run again** retries the ones that failed. **Update packages** prepares each server's own update with `sudo -n`: a server whose sudo wants a password says so, with a button to Terminal. Each server gets one line in the Command log.

<img src="assets/screenshots/en/multi-run.jpg" alt="One command on four servers, one tab waiting for a sudo password" width="100%">

## Services

systemd units by state, their status and journal; start, stop and restart. Remove a unit you no longer use: an admin's unit is deleted, a package's (such as an old `certbot`) is masked with the timer that runs it. Logged in as a user who is not root, Davish runs what systemd refuses through `sudo`: it asks for the sudo password once per session, keeps it in memory only (never on disk, in the keychain or in a log, and gone after 15 minutes unused, when you disconnect or when you lock the app), and hands it to sudo on stdin, never on a command line.

<img src="assets/screenshots/services.jpg" alt="Services" width="100%">

## Not root?

Logged in as a user who may use `sudo`, the apps run what the server refuses as root: Services, Docker (outside the `docker` group), Cron, Logs, Files and Editor, Disk, Nginx, Security and Database. Davish shows the exact command and asks for the sudo password once per server and session: the apps of that server then share it until it goes unused for 15 minutes (as sudo itself does; 5 minutes, an hour or the whole session in **Settings → Security**), you disconnect, the connection drops or you lock the app. Then it is asked again. It is kept in memory only (never on disk, in the keychain or in a log) and hands it to sudo on stdin, never on a command line. **Forget sudo password** in the server menu wipes it. If you would rather never type it in Davish, turn off **Settings → Security → Type sudo passwords in Davish**: Davish then only uses root or sudo without a password, and an action that needs one offers to run its command in Terminal instead. When sudo needs no password nothing is asked. A user who may not use sudo is not asked at all. What could lock you out of the server (turning ufw on) and paths other users could swap stay in the terminal.

## Docker

Laid out like Docker Desktop. Containers as cards or in a table, switched from the toolbar. The table is the default. Cards give each compose project, or lone container, one card: the project's own favicon, else the framework its code uses (Next, Nest, Express, Django, Laravel…, read from `package.json` and the like in the project folder over SFTP), else the logo of an image Davish knows (n8n, WordPress, Postgres…); nothing when none is found, how many of its containers run, its image, the ports it publishes (click one to open it in Davish's browser), CPU and memory, and a red edge when one keeps restarting; click the card for its containers. The table shows each container's logo, its name over its image, its state, ports as `8080→80`, CPU, memory and age, grouped by compose project with a tree line and the CPU and memory they use together on the project's row; restart, start or stop, delete and a ⋮ menu (logs, a shell in the container, details) sit right on the row, every destructive one showing its exact command first. A published port opens in Davish's own browser. Images with how much space the used ones take, their layers and config; run one in a terminal or remove the unused. Volumes with their size and whether a container still uses them. Restart-loop alerts stay. A container that runs but fails its health check gets an amber dot instead of a green one. In a container's details, its mounted folders and the compose project folder are links that open in Files, next to **Open compose file**.

**Pull an image…** and **Run a new container…**: a form for name, image, ports, environment (typed or a `.env` file), volumes, restart policy and network builds the full `docker run` line. Ports bind `127.0.0.1` unless you say otherwise, with a warning for `0.0.0.0`. The command is typed into a terminal so you press Enter and watch the progress.

**Compose**: each project's ⋮ menu has up, pull, restart and down, plus its compose file in the Editor; **New compose stack…** writes a `compose.yaml` from a template (one container, web + database, app + Redis) into a folder, never over an existing one. Create networks and volumes, and copy any container as the `docker run` command that would make it again.

**Podman**: a server with Podman works in the same app. Davish checks once whether the server has `docker`, `podman` or both (a read-only `command -v`, never through sudo), uses Podman when it is the only one, and shows a **Docker | Podman** switch when there are both. Everything works with Podman: containers, their logs and details, start, stop, restart and delete, images, volumes, the Disks card, new containers and networks, copy as `podman run`, and compose stacks, each confirmation showing the `podman …` line it runs. Compose goes into the project's folder first (`cd … && podman compose -p …`), which both podman-compose and docker-compose accept. A `docker` that is really Podman (`podman-docker`) is read right too.

<table><tr>
  <td><img src="assets/screenshots/en/docker.jpg" alt="Docker with a compose project and a container in a restart loop"></td>
  <td><img src="assets/screenshots/en/docker-images.jpg" alt="An image and its layers"></td>
</tr></table>

## Cron

Your crontab and the system ones, schedules in plain words, next runs in the server's time zone, safe edits with a backup. If you may use sudo, root's crontab is listed and edited too, and system cron files you cannot read are read as root.

Each job lists the files and folders in its command (script, log, `cd` folder), one click from the Editor or Files. System jobs open their cron file and its folder.

**Report a failure through** a [Notify](#notify) channel: pick one when adding or editing a job and the line becomes `( command ) || "$HOME/.local/bin/davish-notify" -c channel "cron failed on $(hostname): …"`, so a message comes when the command exits with an error. The confirmation shows the whole crontab line, and editing the job again shows the command and the channel apart. Not offered for root's crontab.

<img src="assets/screenshots/cron.jpg" alt="Cron jobs with schedules in plain words" width="100%">

## Nginx

Sites, server blocks and upstreams; turn sites on or off, `nginx -t` before every reload, errors that open at the right line; TLS expiry alerts. Delete a site, and its Let's Encrypt certificate if no other site uses it.

**New site…** sets up a reverse proxy (to a port or a container, WebSocket optional), a static folder or PHP-FPM (the installed php-fpm socket is found for you). You see and can edit the generated config and the exact command before anything runs; the site is enabled only if `nginx -t` passes, otherwise it is turned off again and nginx's error is shown.

When the server has no nginx of its own but a running Docker or Podman container serves one (an `nginx`, `nginx-proxy-manager` or `nginx-unprivileged` image), the app manages that nginx instead of offering to install a second one that would fight it for ports 80 and 443: its sites, server blocks and certificates, read with `docker cp`, with `nginx -t` and the reload run in the container. Files that a bind mount or a volume puts on the server open in the Editor; files only in the container, and the hosts nginx-proxy-manager writes, are shown read-only. With several nginx containers, pick one in the sidebar. **Install nginx on the server anyway** is still there, for a container that leaves those ports free.

**Turn on HTTPS…** checks, from your machine, that each domain points to the server, warns about those that do not, then opens a terminal with `sudo certbot --nginx -d …` typed in (redirect HTTP to HTTPS optional).

**Quick change…** adds domains, points the proxy elsewhere (with what listens on the server as suggestions), turns gzip on or off and sets the upload size limit. The current file is backed up first and put back if `nginx -t` fails.

**Apache and Caddy** (#278): the app is called Web server now. When the server has Apache (`/etc/apache2` on Debian and Ubuntu, `/etc/httpd` on RHEL and Fedora) or Caddy (`/etc/caddy/Caddyfile` and the files its top-level `import` lines name), pick it at the top of the sidebar to see its sites: domains, listen addresses, document root, proxies and TLS certificates with their expiry, and open each file in the Editor at the right line. The sites are read over SFTP. The toolbar tests the config (`apache2ctl -t` or `apachectl -t`, `caddy validate`) and reloads after a passing test (`systemctl reload apache2`, `httpd` or `caddy`), each shown in a confirmation first; a failed test points at the file and line and nothing reloads. On Debian and Ubuntu, Apache sites in `sites-available` turn on and off with their link in `sites-enabled`, as nginx's do: turning one off removes only that link.

**OpenLiteSpeed** (#278): with `/usr/local/lsws/conf/httpd_config.conf` on the server, OpenLiteSpeed is in the same picker. Each virtual host of the main config is one entry: its domains and listen addresses come from the listeners' `map` lines, then its own config file (`configFile`) adds the document root, the external apps of type proxy and the `vhssl` certificate (or the listener's when it has none). A virtual host no listener maps serves nothing and shows as off. Also read only, over SFTP; `vhTemplate` members are not listed yet.

<table><tr>
  <td><img src="assets/screenshots/nginx.jpg" alt="Nginx site with TLS certificate"></td>
  <td><img src="assets/screenshots/remove.jpg" alt="Deleting an nginx site with its certificate"></td>
</tr></table>

## Packages

What apt, dnf, yum, zypper or apk installed and can upgrade, security fixes first, with an alert when you connect. The runtimes and server programs it finds (nginx, MariaDB, Redis, Docker, Node.js with nvm, PHP with php-fpm, Python…), each with its version, config files and service; also in Spotlight. Installing and upgrading type the `sudo` command into a terminal for you. On a host that has no terminal — a WSL distribution, which is reached with `wsl.exe` — the same command runs there instead: the dialog shows it with the packages it touches first — a removal is played on the host beforehand (`apt-get -s remove`, `dnf remove --assumeno`, `zypper --dry-run remove`) so the list holds every package that goes, the ones that depend on them too — Davish runs it as root through `sudo` (asking for the password once per session, as the other apps do), and the panel shows what it printed, line by line, with its exit code and its error output. The command is in the Command log like any other; on an SSH host nothing changes.

When Docker, nginx, git, MariaDB or PostgreSQL is missing, their app says so and shows the command that installs it for the server's Linux (apt, dnf, yum or apk), then enables and starts its service; one button types it into a terminal for you to check and run. Docker's command also adds you to the `docker` group, which the app warns is as good as root, and offers to reconnect so the group takes effect. Come back to the window once it is installed and the app opens. An account without sudo rights just gets told to ask whoever runs the server.

<p><img src="assets/screenshots/install.jpg" alt="Docker offering to install itself on a server without it"></p>

<table><tr>
  <td><img src="assets/screenshots/packages.jpg" alt="Pending updates, security fixes first"></td>
  <td><img src="assets/screenshots/packages-apps.jpg" alt="Programs found on the server"></td>
</tr></table>

## Database

MariaDB/MySQL, PostgreSQL and MongoDB databases with their size, and SQLite files, from Launchpad or Spotlight. Create a database and a user that owns it with a random password, shown once and kept nowhere; the statement goes on stdin, so the password is neither in the command log nor in a shell history. Delete a database after typing its name. Dump one to `~/db-backups` (`mysqldump` / `pg_dump`, compressed) and download it from Files, or restore a dump after seeing the exact command and typing the name. Open the database server through a tunnel to use your own tools. Davish connects as you or as `postgres`; when only root may connect, it goes through `sudo`, asking for the sudo password once per session, and your dumps still land in your own `~/db-backups`.

**MongoDB** shows each database with its collections. When authentication is on, log in once with host, port, user and password or a connection string: Davish tries it first and only then keeps it in this computer's keychain, like your SSH password, never in a file; **Forget login** removes it. The connection string reaches `mongosh` on stdin, so it is never on a command line, in `ps` or in the command log; `mongodump` and `mongorestore` read it from a file only you can read, removed the moment they finish.

**Find** looks, read-only, for the database servers running (with MongoDB's port and whether authentication is on) and for SQLite files in `/var/lib`, `/opt`, `/srv` and the home folders, to add with one click. **SQLite** files, also added by path or with **Open in Database** in Files, show their tables and rows; click a table to read its rows, read-only and 100 to a page, sorted by any column or filtered by the text a column contains, with long text cut and blobs shown only by size, so a peek stays light. MariaDB/MySQL and PostgreSQL databases open the same way: their tables and views, then the rows of one, read-only and 100 to a page, sorted by any column or filtered by the text a column contains, and exported as CSV, JSON, XML or SQL `INSERT` with that same order and filter. They back up with SQLite's online backup, safe while the app writes; putting one back is typed into a terminal, since the app using it has to stop first. **How does Davish connect?** in the app says all of this in plain words.

**Tables open in tabs**, as in MongoDB Compass: picking a table or a collection opens a tab, or goes to its tab if it has one. The shown tab stands out, each closes from its ×, and **+** goes back to the list to open another. A tab remembers its database, SQLite files included.

<img src="assets/screenshots/en/database.jpg" alt="MariaDB, PostgreSQL, MongoDB and SQLite in the Database app" width="100%">

<img src="assets/screenshots/en/sqlite-rows.jpg" alt="Reading the rows of a SQLite table, 100 to a page" width="100%">

## Ollama

Ollama models on the server, from Launchpad or Spotlight. **Find** looks, read-only, for containers of an `ollama` image, at the host port that publishes Ollama's (a container started with `-p 11435:11434` is found on 11435), and for an `ollama` process on the server itself, with the port from its `OLLAMA_HOST`. Add any other instance by its port, and by its address when it runs on another machine of the server's network: Davish asks it its version first and remembers it for that server. When Docker needs sudo, Find says so and searches the containers once you give the sudo password.

Each instance lists its models with their size, parameters, quantization and when they changed, and which are in memory right now. **Pull model…** takes a name from ollama.com/library and shows its progress; the download runs on the server and keeps going when you close the window. **Update** pulls a model again and **Delete** removes one, each after showing the exact request. The **Playground** chats with a model, the reply as it comes, with what a reasoning model thinks folded away and the tokens per second; nothing is saved.

Davish talks to Ollama's API through your SSH connection, over a channel to the port as the server sees it: nothing is installed on the server and nothing listens on your computer. The server's SSH must allow port forwarding (`AllowTcpForwarding`, on by default). Pulls and deletes go in the Command log as the `curl` command that does the same from the server.

## Deploy an app

From Launchpad or Spotlight: a wizard from a git repository, a Docker image or a folder already on the server, run as a systemd service (the unit file is generated from a form), with docker compose, as a container or as static files, behind an nginx site on your domains with a Let's Encrypt certificate. Every file and command shows before anything runs; then it all runs step by step in a terminal and stops at the first step that fails. The last page lists what was made and gives one command that removes it all, to start over.

**Tell when it ends, through** a [Notify](#notify) channel: the deploy sends a message when it is done, or when a step fails and it stops. A failed send never counts as a failed deploy.

## Notify

Messages from the server to **Telegram**, **Zalo Bot**, **Discord**, **WeCom** (WeChat Work), **ntfy** or any **webhook**, for cron jobs, deploys and your own scripts. Davish installs one small script, `~/.local/bin/davish-notify`, that needs only `sh` and `curl`; nothing runs in the background, and no service of Davish's sits in between: the server talks to the chat app directly.

Add a channel with its logo and a short how-to for its token (Telegram's @BotFather, Zalo Bot Manager, a Discord or WeCom group webhook, an ntfy topic). Each channel is one file in `~/.config/davish-notify/channels/` that only your user can read; the script reads it line by line and never runs it, and passes the secret to curl on standard input, so it never shows in `ps`. Davish keeps no copy of a secret: editing a channel asks for it again. **Send test** sends a message at once and says whether the service took it.

**Use it** gives the lines to copy for each channel:

```sh
davish-notify -c telegram "Backup done"
make deploy || davish-notify -c zalo "Deploy failed on $(hostname)"
tail -20 job.log | davish-notify -c discord -
davish-notify -c all "…"
```

Messages are cut to each service's limit. **Use on other servers…** (for the app or one channel) sets up the script and copies the picked channels to the picked servers in one step; a channel of the same name there is asked about before it is replaced. **Remove from this server…** lists the files it will delete, deletes only the ones Davish wrote, and says that cron lines calling the script stay for you to remove.

<img src="assets/screenshots/en/notify.jpg" alt="The Notify app with a Telegram and a Zalo Bot channel" width="100%">

## Git

Finds the repositories in your home, `/var/www`, `/srv` and `/opt`, or folders you add, grouped by the user or org of their remote (yours first). Branch, upstream and how far ahead or behind, changed files with their diffs, and a commit graph of every branch with merges and tags. Fetch, `pull --ff-only` (refused while the tree is dirty) and switch branches after confirming the exact command; `npm ci` / yarn / pnpm from the lockfile in a terminal. A rejected key leads to creating a deploy key.

The account at the top of the sidebar shows who the server works as for git: the SSH user, git's global name and email, whether HTTPS tokens are stored, the keys in `~/.ssh`, and the GitHub or GitLab account those keys sign in to. It is read only: each host is asked with `ssh -T` on its own, trusting only the host key it publishes, and one the server never reaches is simply left out. **Clone a repository…** (SSH or HTTPS, folder, branch) runs with one button when the server's key is accepted or the repository is public, and opens the new repository; one that needs a token is typed into a terminal for you to sign in there. For GitHub and GitLab over SSH, the host key they publish is added to `known_hosts` first; when no key is accepted, a button leads to creating a deploy key. **git init** and **Set a remote…** type the command into a terminal. **Deploy…** keeps a recipe per repository on your computer (pull, install, build, restart…) and runs it step by step in a terminal, stopping at the first step that fails. Davish looks at the repository (lockfile, `package.json` scripts, compose file, `go.mod`, `Makefile`) and at what runs the app from that folder (pm2, systemd, Docker compose), and offers the steps as switches: get the new code, install dependencies, build, restart the app, plus custom steps. Each step shows its exact command, and the choices are remembered. Deploy runs right away in a terminal; when a step needs sudo, the line is typed for you to press Enter and type the password. The terminal shows each step as done, running or failed with its time, a notification says when the deploy finished or which step failed, and the repository lists its last deploys with commit and duration.

<table><tr>
  <td><img src="assets/screenshots/en/git.jpg" alt="The commit graph of every branch"></td>
  <td><img src="assets/screenshots/git-changes.jpg" alt="Changed files and a diff"></td>
</tr></table>

**Deploy on push from GitHub Actions.** In the Deploy dialog, **On push…** sets up the same steps to run from GitHub Actions on every push to a branch: Davish makes a key in memory, shows the exact command that adds it to the deploy user's `authorized_keys` (limited with `restrict`, marked with the repository's name), shows the five secrets to paste into the repository once (the private key is never written to disk and is gone when the dialog closes), and writes `.github/workflows/deploy.yml` into the repository (asking before replacing one). The workflow uses `ssh` only, checks the host key Davish pinned, and runs no third-party action. A step with `sudo` is flagged, since nobody can type a password on Actions. **Stop deploying from Actions** lists the exact `authorized_keys` lines Davish added for the repository and removes only those.

## Ports & tunnels

Every TCP port the server listens on, with its process or container. Open one in Davish's own browser window, or forward it to `127.0.0.1` on your machine over the SSH connection you already have, open it in your browser or point a database tool at it, even as a domain name for nginx sites. Nothing is opened to the outside.

<img src="assets/screenshots/en/ports.jpg" alt="Listening ports and a tunnel" width="100%">

**Open to the Internet** tells, for each port, whether the Internet can reach it, from where it listens, ufw's rules (read with `sudo -n` when needed) and Docker, whose published ports bypass ufw. Open or close a port with `ufw`, typed into a terminal; the port of the SSH session in use is never closed, and closing 80/443 warns about nginx sites. Databases and admin tools found open (Redis, PostgreSQL, Grafana…) are listed with one command that closes them all.

## Browser

Type `localhost:3000` and see the web app running on the server, inside a Davish window: back, forward, reload, redirects and websockets (hot reload) stay on the server, logins keep working. It goes over SSH through a proxy on a random `127.0.0.1` port, so nothing clashes with what runs on your machine, and the page lives at its own origin, never able to reach Davish.

<img src="assets/screenshots/en/browser.jpg" alt="A web app on the server, opened inside Davish" width="100%">

## Disk

Where each disk's space goes, from one scan of the whole disk (as root through `sudo` when sudo needs no password or the session has it; otherwise **Measure with sudo…**). The overview splits the disk into measured folders, deleted files a process still holds open, what could not be measured and free space, and explains the gaps: the folders this user cannot read, with a `sudo du` to run in a terminal, and which process holds which deleted file. Folders open in place as a tree, deeper levels measured when opened; a Large files tab lists every file from 50 MB.

Delete a folder or file, or empty a file such as a log so the program writing it carries on, after seeing the exact command; anything from 1 GB, or a folder with content, asks for its name. System folders, package databases, Docker's and databases' data and home folders are refused, and root's files are deleted or emptied through `sudo` once you confirm. When a path goes through a link or a folder other users may change, Davish types the command into a terminal instead. Cleanups that need root run through `sudo` too; your own caches always run as you. Cleanups list the space they free: Docker images, stopped containers, build cache, volumes (flagged as data) and container logs, the journal, rotated logs, package caches, crash dumps, old temporary files, old snap revisions, `~/.cache` and the npm cache, each with its exact command. A full-disk alert opens it at the right mount.

<p><img src="assets/screenshots/en/disk.jpg" alt="Disk overview: what is measured, what is not and why, deleted files still open"></p>

<table><tr>
  <td><img src="assets/screenshots/disk-tree.jpg" alt="Folders as a tree, Docker's containers selected"></td>
  <td><img src="assets/screenshots/disk-clean.jpg" alt="Cleanups with the space they free"></td>
</tr></table>

## Security

Who logs in over SSH and who keeps trying. At the top, the week in numbers (failed logins, unknown users, addresses, banned, successful logins), failed logins hour by hour, and the addresses and user names tried most, with those fail2ban banned or ufw blocks marked. Below, who is logged in right now, every address with the names it tried, recent logins, ufw and fail2ban. Failed logins and blocked addresses are tables you can select and copy from: each address with its tries, the names it tried, its last try and whether it is blocked, with Block or Unblock on the row; tick several to block them at once. Every block, unblock, ban or unban shows the exact commands first and runs once you confirm, through `sudo` with the sudo password asked once per session; what needs root to read (`lastb`, ufw, fail2ban) is read as root too. **Allow password login** is a switch: turning it off first checks that your key logs in over a new connection, backs up the sshd settings, adds a drop-in that sits before the others, checks it with `sshd -t` and `sshd -T`, reloads sshd and checks the key again, and undoes it if the key no longer logs in. It is not offered when a `Match` block or `AuthenticationMethods` would make it lock people out or not apply, or when Davish itself logs in with a password. The dialog shows the whole script first; the same switch turns it back on.

<img src="assets/screenshots/en/security.jpg" alt="Failed logins per hour, the addresses and users tried most" width="100%">

**Firewall** manages ufw. It lists the rules as the commands that added them, and works while ufw is off too.

- **Add rule…** takes an action (Allow, Deny, Reject, Limit), a port, range or list, the protocol and a source address, and builds the `ufw` command from them. The new rule goes after the existing ones, and the first rule that matches decides.
- **Delete…** names the rule by its text, never by its number, which can change in between. The confirmation says what deleting it changes. `route` rules cannot be deleted from here yet.
- **Turn on…** first checks that a rule surely lets in the SSH port Davish uses. If none does, Davish does not go on and offers to add that rule, unless ufw lets incoming connections in by default. `sudo ufw enable` then runs in Terminal, where ufw may ask for itself.
- **Turn off…** shows the command and its effect: every port the server listens on can be reached, unless another firewall stands in front. The rules are kept.

Davish refuses to add a deny or reject rule that may block its own SSH login, and to delete a rule that may be what lets SSH in when no other rule surely does. In those cases the change is left to you, in Terminal.

<img src="assets/screenshots/en/firewall.jpg" alt="ufw rules, each with Delete, and the buttons to add a rule or turn ufw off" width="100%">

## SSH keys

The server's `authorized_keys` with the key Davish logs in with marked; add or remove keys with a backup. Create a deploy key on the server and test it against GitHub or GitLab, checked against their published host key. Generate a key on your machine, put it on the server and switch to it.

<img src="assets/screenshots/keys.jpg" alt="The server's authorized_keys" width="100%">

**Move a key between your devices.** On a key, **Send to phone** shows a QR code the phone scans; **Receive from phone** (the download icon in On this computer) shows one the phone scans to send its own key here. The device that receives shows six digits, typed on the one that sends before anything leaves it, and the key travels through davish.app sealed for that device alone. A second device scanning the same code ends the transfer.

With no network, **Save to a file** seals the key into a `.davishkey` file that opens only with a six-word code shown once on screen (Argon2id and XChaCha20-Poly1305; the code is not in the file). Copy the file by cable or USB drive and open it with **Open Key File…** in the Keys menu, or the import button on the phone. A mistyped word is caught at once, and five wrong codes lock that file until Davish restarts. The phone removes its own copy when you close the dialog; delete the others once the key is in.

<img src="assets/screenshots/en/keys-file.jpg" alt="A key sealed into a file, with the six-word code that opens it" width="100%">

## Users

A server's real Linux accounts, the ones people log in to every day with a key of their own. **Users** (in Launchpad) lists every person's account: its groups, how many keys it has, whether its password is locked, when it ends, and whether sshd lets it in at all (an `AllowUsers` or `AllowGroups` line that leaves it out is said in red). Accounts Davish made carry the group `davish-users`.

- **New account**: a name, the person's public key, an end day if you want one. The password is locked, so the account logs in by key only.
- **Rights, none by default**: folders to read or to read and write (by ACL, with what is made in them later), start, stop, restart or reload of the services you name, test and reload nginx, a crontab of its own, the system log, Docker and sudo, the last two marked as what they are: root. Saving shows what it gives and takes away and the exact command; Davish checks every folder, group and the sudoers file (`visudo`) before the first change, only ever writes its own `/etc/sudoers.d/davish-u-<name>`, and never takes the admin right from the account it logs in with.
- **Invite to log in**: a link, its QR code (a phone's camera opens it in Davish) or an email. The person opens it in Davish on their phone or laptop; their Davish makes a key there and sends you only the public half. You compare a 12-digit safety number with them before the key goes into the account, so a link that leaks cannot let someone else in. The invitation works once, for 7 days, and holds nothing secret.
- **Removing an account** first lists what goes: its processes, its crontab, the rights Davish gave, its home (kept unless you choose to delete it), and its files elsewhere, which stay.
- **What your own login may do** decides what Davish offers: an app the account cannot use at all is dimmed, with the reason, and Services offers only the actions sudo allows it.

<img src="assets/screenshots/en/users.jpg" alt="An account and its rights in Users" width="100%">

## Davish Access

Let someone into a server for a few hours, view only, without giving them your password or key: an intern who should read the logs, a contractor checking a deploy. the **Access** sections of **Users** (in Launchpad) set the server up once and creates an account for them; each time they want in, their Davish asks and yours signs a short-lived SSH certificate, 1 hour by default and 8 at most. When it ends, so does their way in. Linux and sshd decide what the account can do, not Davish: no sudo, no Docker, no port forwarding, read access only to the folders you pick, and a key they add to the account is ignored.

- **Setting a server up** adds one file for sshd and a few root-owned files under `/etc/ssh/davish`, after showing them. Davish checks your own login before and after, undoes the change if it fails, and the server undoes it by itself after two minutes if Davish never confirms. A server that already trusts a CA of its own is left alone.
- **Creating an account** first lists what any account on the server can already read: secret-looking files, open home folders, `/proc` showing other users' command lines. Removing one lists what goes, stops its processes, and keeps a home folder that holds files.
- **Asking and approving.** You send an invitation (a QR code or a text; it also pins the server's host key on their side). They ask, and you compare a 12-digit safety number before approving with Touch ID where the Mac has it. When you are both signed in to davish.app, requests and certificates go through your accounts, sealed end to end, and a notification says when one arrives; otherwise a QR code or the text does.
- **Issued** lists every certificate you signed, with **Revoke**, and the server's certificate logins of the last week. You can also send the people you work with a shared list of servers and saved commands; nothing is added or run on their side until they choose.

The design and its 40-odd attack scenarios are in [docs/access-spec.md](docs/access-spec.md).

![Approving an access request, with the safety number to compare](assets/screenshots/en/access.jpg)

## ~/.ssh/config, Ansible and ProxyJump

Import hosts from `~/.ssh/config` in one go, keys and `ProxyJump` included; Davish only reads the file. Servers behind a bastion connect through it, each hop with its own host key check, and the whole chain reconnects on its own. `ProxyCommand` works too: a host reached through a command (say `websocat` bridging a WebSocket) is imported with its command, and Davish runs it exactly as ssh would, with the same `%h`, `%p` and `%r` tokens. The command is also taken from a `Match host` block, as Coder and Devpod write it; only the `host` criterion is checked, so an `exec` on the same line never runs. A command that came from an import is shown first, with the exact line it will run, and Davish asks once (and again if it changes); one you type in the dialog runs at once.

Already use Ansible? The **Ansible inventory** tab reads an INI inventory (it finds `/etc/ansible/hosts`, `$ANSIBLE_INVENTORY` or the one in `~/.ansible.cfg`, or you choose the file): `ansible_host`, `ansible_user`, `ansible_port`, the key file and a `ProxyJump` in `ansible_ssh_common_args`, with group variables and ranges such as `web[01:03]`. Pick hosts one by one or a whole group at a time; groups are not saved. Passwords in the inventory are never read, and hosts that use templates, Vault or a non-SSH connection are listed as skipped, with the reason. YAML inventories are not read yet.

![Importing servers from an Ansible inventory](assets/screenshots/en/import-ansible.jpg)

Coming from PuTTY? When this computer has PuTTY sessions (the registry on Windows, `~/.putty/sessions` on Linux and macOS), the import dialog gets a **PuTTY** tab that lists them: host, user, port and the key file, `.ppk` included. Davish only reads them and never changes PuTTY's settings or copies a key. Telnet and serial sessions are skipped with the reason, and what a server does not take along (a proxy, port forwardings, a key file that is not there) is said under it. A proxy password PuTTY may keep is never read.

Use Tabby or Voltius? The import dialog also has a **Tabby** tab, which reads Tabby's `config.yaml` (found on its own, or chosen for a portable Tabby), and a **Voltius** tab, which reads a file exported from Voltius, plain or encrypted: Davish asks for its passphrase, decrypts it in memory and does not keep it. Folders become groups and jump hosts come along. Davish only reads and never changes either app's settings or copies a key. A host that logs in with a password is asked for it when it connects, unless you tick **Import passwords too** on the Voltius tab: then the password in the export goes straight into the keychain entry of each server the import adds, and the list marks which ones get it. A host whose key stays inside the app tries your SSH agent and `~/.ssh` keys. Entries Davish cannot use are listed with the reason before anything is saved, and what a server does not take along (a proxy, port forwards, port knocking, NetBird) is said under it. A Tabby config encrypted with Tabby's vault, or a very old one, is refused with a message.

Coming from FinalShell? The **FinalShell** tab finds its data folder in the usual place (`~/Library/FinalShell` on macOS, `~/.finalshell` on Linux, `%LOCALAPPDATA%\finalshell` on Windows), or you choose the folder FinalShell is installed in. Its folders become groups in All servers. Davish never reads a password or a key FinalShell keeps: a server that used a password asks for it when it connects, and one that used a key kept inside FinalShell tries your SSH agent and the keys in `~/.ssh`. Remote desktop connections are skipped with the reason.

## Export and import your setup

Moving to a new computer should not mean adding every server again. **File → Export setup to an encrypted file…** saves your servers (name, address, user, group, tag, jump host, key path and proxy command) and a few appearance settings, such as the theme and the Terminal and Editor looks, into one `.davish` file sealed with a passphrase you choose (at least 8 characters). It works with no account and no server in between: the file is yours to copy by hand, and without the passphrase it opens for nobody. Davish cannot recover a lost passphrase.

Passwords, key passphrases and private keys are never in the file, and neither are the settings that guard the app (the lock, the sudo prompt, updates), so a file cannot switch those off. The file is encrypted with Argon2id and XChaCha20-Poly1305 and its header is authenticated too: a wrong passphrase or a file that was changed after it was written is refused, and a file from a newer Davish says so instead of guessing.

![Importing a setup: the preview lists what changes before anything does](assets/screenshots/en/export-import.jpg)

**Import setup from an encrypted file…** asks for the file and its passphrase, then lists exactly what it would add, update, remove, keep and skip. Nothing changes until you confirm, and if your servers change in between, Davish refuses and shows the new list instead of doing something you did not see.

- **Merge** (the default) adds what is missing and updates a server only when the file's copy is provably newer than yours. It removes nothing.
- **Replace** makes your servers match the file. The servers the file does not list are removed from this computer together with their saved passwords and passphrases; the button is red and every server it would remove is named in the list.

What a file brings is checked again as if you had typed it: a record that is not a valid server is listed and skipped, and one bad record does not stop the others. A proxy command that arrives in a file is never trusted; it is listed under "To check after importing", and Davish asks you to confirm it the first time you connect. A server that uses a key needs the key at the same path on the new computer, and one that uses a password asks for it again.

### A portable Davish that keeps its data next to it

On Windows and Linux, Davish can keep its servers and settings next to the program instead of in your user folder. Create a folder named `davish-data` beside `Davish.exe` (or the `davish` binary) and open Davish again: everything it saves now goes there, so a Davish in a shared or synced folder shows the same servers on every computer you open it from. **Settings → About → Data folder** shows where the data is and opens the folder.

Passwords and passphrases stay in each computer's own password store, so the first time on a new computer you type them once. Servers you already have do not move by themselves: export your setup and import it into the portable Davish. The davish.app account is off in a portable Davish, because the computers sharing the folder would share one sync state. Do not open Davish from the same folder on two computers at once: there is no lock across a network drive, and one could overwrite what the other saved. Logs stay on each computer. macOS is not covered: it may run a downloaded app from a copy elsewhere, where no folder sits next to it.

## AI agents (MCP)

Ask the AI agent you already use why a server is slow, and let it look for itself. **Settings → AI agents (MCP)** lets Claude Code, Codex, Cursor or any agent that speaks the Model Context Protocol read the servers you tick, through the Davish already open. Davish talks to no AI provider and needs no API key: the agent does the talking, Davish only answers its questions.

Turn it on, tick the servers, and paste the line or snippet Settings shows into your agent (`claude mcp add davish -- …/Davish mcp` for Claude Code, a few lines of TOML for Codex, JSON for Cursor and most others). The agent then has eleven read-only tools: the list of servers, an overview (load, memory, uptime, disks), the busiest processes, disk use, containers and their last log lines, services and their journal, nginx sites, listening ports and cron jobs.

It is off by default, and only servers you tick can be read, only while they are connected and Davish is unlocked. No tool changes a server, runs a command the agent makes up, reads a file or reads environment variables, and nothing runs with sudo. Every command a tool runs is in the [command log](#command-log) as *AI agent (MCP)*. The agent reaches Davish through a socket in your own config folder with a token that changes each time you turn the feature on, and no network port is opened. What a tool returns goes to the AI provider your agent uses, and logs or command lines can hold secrets, so tick only the servers you are comfortable sharing.

## Assistant

Ask about a server without leaving Davish. The **Assistant** (in Launchpad) is a chat about the server on screen: ask "why is it slow?" or "what is filling the disk?", and the Claude Code installed and signed in on your computer reads the server with the same eleven read-only tools as [AI agents (MCP)](#ai-agents-mcp), then explains what it found. You need no API key in Davish and do not have to turn MCP on: each conversation gets its own access to this one server, which ends when the conversation does.

Each step shows in the answer (Read disk usage, Read the journal…) and opens to what it read; the commands are in the [command log](#command-log). A one-line command in an answer has **Run in Terminal**, which types it at a prompt on that server and leaves Enter to you; longer ones can be copied. Davish starts Claude Code with none of its own tools (no shell, no file reads or writes, no web), none of your settings, hooks or other MCP servers, in an empty folder, and with nothing saved to disk, so the agent can only read this server, through Davish. What the tools read goes to the AI provider your Claude Code uses and counts against your plan; Davish sends nothing itself.

![The Assistant answering why a server is slow, with the tools it used](assets/screenshots/en/assistant.jpg)

## Spotlight & Launchpad

A real menu bar (File, View, Go, Window, Help and the focused app's own commands) with every shortcut listed under `⌘/`, and a `?` on each app explaining what it does and which commands it runs. `⌘K` (or the magnifier in the menu bar) to open an app, a service, a container, a folder, a `/path`, or `> a command` typed into a terminal. Launchpad (`⌘⇧A`) starts with the five apps you opened last, then every app in groups (files & terminal, monitoring, web & containers, security & access, development, system), with a tab per group and a search across all of them; `+` pins an app to the Dock on all servers or only on the one open, `−` takes it off the same way (an outlined `−` marks a pin of this server alone), and one button puts the Dock back as it came, everywhere or on this server. The Dock's right-click menu offers the same choices, and its order is the same on every server.

<table><tr>
  <td><img src="assets/screenshots/spotlight.jpg" alt="Spotlight"></td>
  <td><img src="assets/screenshots/launchpad.jpg" alt="Launchpad"></td>
</tr></table>

## Menu bar and help

A real menu bar (File, View, Go, Window, Help and the focused app's own commands), every shortcut under `⌘/`, a `?` on each app explaining what it does and which commands it runs on the server, a first-run tour and a demo mode with sample data.

The menu bar also shows the CPU, RAM, disk and network of the server in use as small rings (hover one for its last 15 minutes). Until a server is connected they are this computer's, marked **This computer**, and before your first server the desktop shows a Monitor widget of it beside the welcome card. Davish reads the counters the system already keeps for this; it runs no command and sends nothing anywhere. **Settings → General → When Davish opens** picks what appears at start: **All servers**, the **last server** (it opens and connects to it, as Davish always did) or **nothing** (it opens the last server's workspace without connecting, for servers behind a VPN or in production). A new install opens on All servers; if you already have servers you keep the last server.

<table><tr>
  <td><img src="assets/screenshots/menu.jpg" alt="The Go menu with its shortcuts"></td>
  <td><img src="assets/screenshots/help.jpg" alt="An app's help"></td>
</tr></table>

## App lock

Touch ID or a password of its own covers everything when you step away. Set it in **Settings → Account**, along with your name and picture: they stay on this computer and show on the lock and sleep screens. With the lock on, waking from sleep asks for the password. Forgot the password? Resetting it removes the saved server passwords first, so it never opens a way into a server. Windows open, close and minimize into the Dock with a genie effect.

<table><tr>
  <td><img src="assets/screenshots/lock.jpg" alt="The lock screen"></td>
  <td><img src="assets/screenshots/genie.jpg" alt="The genie effect"></td>
</tr></table>

## Updates

Davish looks for a new release on GitHub when it starts and every six hours (you can turn that off in Settings, and check by hand from the menu). A new version shows what changed, with **Update**, **Later** and **Skip this version**. Update downloads the build for your machine, checks it against a checksum list signed with Davish's release key, swaps it in for the running app and restarts. Nothing to uninstall or reinstall; the previous copy is kept until the next start in case the new one fails to open. Right-click a Dock icon to open it, keep it in the Dock or close it, as on macOS.

## On your phone (Android and iPhone, preview)

The same Davish on an Android phone, from the APK attached to each release, or on an iPhone built from source (see the README's install section): the Go code and the apps are the desktop's, laid out for a small screen instead of shrunk. Each server has a frosted home screen with live widgets (CPU, services, disk, Docker), its apps in a grid and a Dock of four: Terminal, Services, Docker and Logs. Tap the handle at the edge for the server list. An app takes the whole screen; Android's Back closes what is open, then goes home. Lists such as Services and SSH keys show their filters as a row of chips, and a tapped row's detail slides over the list. The Terminal has a row of extra keys above the keyboard (Esc, Ctrl, Tab, arrows, `|`, `~`), and a confirmation still shows the exact command. Saved passwords are encrypted under a key in the Android Keystore; the app lock opens with a fingerprint and locks after time in the background. A private key can be imported from a file on the phone, or made there, then copied to the server from **SSH keys**. Davish reconnects when it comes back from the background.

What else it does on a phone:

- **Terminal tabs in tmux** when the server has it, so a dropped connection leaves the work running and the tab joins it again. The row of extra keys has Alt, locks Ctrl or Alt with a double tap, can be arranged in Settings, pastes from the phone's clipboard, makes the font bigger or smaller, and opens your saved commands. Text shared from another app lands at the prompt, typed and not run.
- **Files**: upload files picked on the phone, or shared to Davish from another app, into the folder you choose (on iPhone the share sheet keeps them until you open Davish); downloads go through the share sheet, and small text files open with a Save button.
- **Web pages of a server** open in Davish's Browser through SSH: type `localhost:<port>` as on the server, or tap **Open in browser** on a tunnel in Ports. Plain HTTP is allowed to the phone's own loopback only.
- **Alerts in the background** as the phone's notifications; a tap opens the server and what the alert is about, such as the failed service's log. A banner on screen goes away with a swipe up. On Android Davish keeps watching with a visible notification, which Settings → Alerts can turn off; with the app lock on no server is named.
- **Widgets**: the servers' last state on the home screen, as a list or one server per widget, and on the iPhone's lock screen too. A Terminal quick action sits on the icon. Nothing shows while the app lock is on.
- **No network**: the home screen shows each server's last readings with their time, and Davish connects again when the network comes back.
- **From the computer**: All servers → **Send to phone** shows a QR code the phone scans to add the same servers. No password, key or passphrase is in it.
- **Wake-on-LAN**, **share a server's status as a picture** (no host or address in it), **sync** with the davish.app account, and the fingerprint or Face ID before a destructive action if you turn it on.
- **Tablets and keyboards**: lists and details side by side on a tablet or a phone on its side, the apps' keyboard shortcuts from a hardware keyboard (⌘/Ctrl+1…9 picks a server, ⌘/Ctrl+M goes home), and split view.
- **Your Dock**: pick its four apps in Settings → Appearance; an app taken out goes to the grid.
- **Mascots in the top bar**: CPU, RAM and Disk show their mascots as the desktop's menu bar does, their mood following the load; pick them, or turn one off to see its number, in Settings → Menu bar.
- **More apps for being on call**: Security (failed logins, sessions, ufw rules, fail2ban unbans), Web server (test and reload, turn a site on or off), Database (a list, then one table at a time) and the Command log.
- **Siri** on iPhone answers "Server status in Davish" with the last state the app saw. It only reads: nothing runs on the servers.

<table><tr>
  <td><img src="assets/screenshots/en/phone-home.jpg" alt="The home screen of a server on a phone, with widgets and the Dock"></td>
  <td><img src="assets/screenshots/en/phone-terminal.jpg" alt="The Terminal on a phone with its row of extra keys"></td>
  <td><img src="assets/screenshots/en/phone-services.jpg" alt="A failed service's detail on a phone"></td>
  <td><img src="assets/screenshots/en/phone-keys.jpg" alt="A key imported on the phone, ready to copy to the server"></td>
</tr></table>

## Light and dark

Davish comes in a light and a dark look. By default it follows your computer and switches when the system does; pick Light or Dark in Settings → Appearance → Theme to keep one. Terminal and Logs stay dark either way, and the wallpaper color you chose carries over, dimmed for the night. Settings → Appearance can also use a **picture** from your computer as the wallpaper (PNG, JPEG or WebP, scaled down and kept on this computer, never uploaded) with a dim level so icons stay readable; the Light performance preset hides it, and without a picture nothing changes.

Settings → Performance picks how much Davish spends on its own look: **Beautiful** (frosted glass), **Balanced** (no blur), **Light** (solid fills, short shadow, flat wallpaper, no motion), or **Auto**, which keeps the full look and suggests Light when this computer renders slowly. **Advanced** sets each effect on its own. Contributed by @tian2992. **Dragging windows** picks how a window follows the pointer: **Live** (the whole window), **Simple** (the same, but the glass is switched off until you let go) or **Outline** (only an outline moves, and the window goes there when you let go), for computers where dragging feels slow. Outline has a light tint inside by default; **Fill the outline** turns it off for the lightest drag.

The Dock sits at the bottom by default; Settings → Dock moves it to the left, right or top edge (windows keep clear of it, minimizing shrinks a window into its tile) and can drop its glass so only the icons float over the wallpaper.

<img src="assets/screenshots/dark.jpg" alt="Davish in the dark theme">

<table><tr>
  <td><img src="assets/screenshots/dark-settings.jpg" alt="Settings with the theme picker"></td>
  <td><img src="assets/screenshots/dark-git.jpg" alt="Git in the dark theme"></td>
</tr><tr>
  <td><img src="assets/screenshots/dark-docker.jpg" alt="Docker in the dark theme"></td>
  <td><img src="assets/screenshots/dark-spotlight.jpg" alt="Spotlight in the dark theme"></td>
</tr></table>

## Language

The whole interface comes in English, Vietnamese, Simplified Chinese, Spanish (Spain), German, Korean, French and Russian: menus, dialogs, help, error messages, the dates and numbers. The first time, Davish follows your system's language; after that, pick one in Settings → General → Language. Davish restarts to switch, and your servers reconnect on their own. Arabic and Brazilian Portuguese are there as previews: Arabic falls back to English for text not yet translated, and Brazilian Portuguese was translated by an AI and not yet reviewed by a professional translator.
