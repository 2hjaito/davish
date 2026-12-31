# Security

Davish holds the keys to your servers, so its design puts safety before convenience. This page explains what it stores, what it runs on your servers and how to report a vulnerability.

## Reporting a vulnerability

Please report privately through [GitHub Security Advisories](https://github.com/2hjaito/davish/security/advisories/new). Do not open a public issue. Include the version, your OS and steps to reproduce. You will get an answer within a few days; a fix ships in a release before the advisory is published.

Only the latest release is supported.

## Where secrets live

- **Passwords and passphrases** are stored only in the OS keychain (macOS Keychain, Windows Credential Manager, Secret Service on Linux). They are never written to files or logs and never sent to the UI.
- **Private keys** stay where they are. Davish stores the path to your key (usually in `~/.ssh/`), never a copy. An SSH agent is used when available.
- **`sudo` passwords** are never saved. When a command needs root and `sudo` asks for a password, Davish asks for it once per server and session and keeps it in memory only: never on disk, in the keychain, in a log or in the command log. It hands the password to `sudo` on its standard input, never on the command line. It is forgotten after 15 minutes unused (5 minutes, 1 hour or the whole session, in Settings → Security), when you disconnect or the connection drops, when the app locks, or when you choose "Forget sudo password". You can always run the command in a terminal yourself and type the password there instead, and Settings → Security → Type sudo passwords in Davish turns the prompt off altogether: Davish then only uses root or `sudo` without a password, and offers the terminal for the rest.
- **The lock password** is never stored. Davish keeps a random key in the keychain, encrypted with a key derived from the lock password with argon2id. Changing the lock password encrypts the same key again, so the old password, with a copy of the old keychain item, still opens the saved passwords. Touch ID can unlock only after the lock password has been typed once since Davish started.
- **Saved server passwords** are encrypted with that random key while the lock is on, so only the lock password opens them. If the key's keychain item is deleted, they cannot be recovered; type them again. A lock set in an older version of Davish leaves them plain until the first unlock with the password. With the lock off, they sit in the keychain as plain items, and any program running as your user can read them (on macOS the keychain library stores items through `/usr/bin/security`, which any such program can run). Turn the lock on to protect them.
- Removing a server also removes its secrets from the keychain.
- **On an Android phone** (the preview app) there is no OS keychain. Each saved password is encrypted with AES-256-GCM under a key kept in the Android Keystore, which never leaves it, and is stored in the app's private storage. The app excludes itself from Android backups, so a backup or a phone transfer carries no secret. A key file you import is copied byte for byte into the app's private `~/.ssh` (an encrypted key stays encrypted). The fingerprint unlocks the app lock as Touch ID does on a Mac.
- **On an iPhone** each saved password is a Keychain item readable only while the phone is unlocked and only on this device (never synced to iCloud, not moved by a backup to another phone); Face ID or Touch ID unlocks the app lock. Davish's data folder is excluded from backups.
- **Importing from ~/.ssh/config, an Ansible inventory, PuTTY, Tabby, Voltius or FinalShell** only reads them. From FinalShell, Davish reads each connection's name, host, port, user, folder and whether it uses a key; the password field is never decoded and `config.json`, where FinalShell keeps its keys, is never opened. From PuTTY, Davish reads a session's host, user, port, key path, proxy method and port forwardings, never its proxy password, and never writes to PuTTY's settings. From Tabby, Davish reads config.yaml and never the passwords Tabby keeps in the keychain. From Voltius, it reads an exported file; an encrypted one is decrypted in memory with the passphrase the user types, which is not kept, and only host details are read out. Keys, passphrases and the other secrets in the file are never decoded. Its password fields are decoded only when the user ticks **Import passwords too**. Only the password of a connection that logs in with one is kept, and it goes straight to the keychain entry of a server the import adds. Until then it is held in memory, for at most 10 minutes, and never shown, logged or written to a file.
- **Saved commands** are kept in plain text in Davish's settings on your computer. When one looks like it holds a password, token or key, Davish warns you before you save it; leave the secret out and type it when you run the command.

## What Davish runs on your server

- Nothing is installed or left behind. Davish needs only `sshd` and SFTP and runs everything from your machine over SSH.
- No new port is opened on the server.
- Every argument in a command is shell-quoted; user input is never pasted into a command line.
- Commands that need root run through `sudo`, after you confirm the exact command. What could lock you out of the server stays in a terminal, with one exception: turning password login off from Security. It first checks that your key logs in over a new connection, backs up the sshd settings, adds one drop-in file, checks the key again after reloading sshd, and undoes the change if the key stops working. The confirmation shows the whole script.
- Destructive actions (removing files, stopping services, removing containers, replacing a crontab…) show the exact command and wait for your confirmation.
- The command log records everything Davish ran on your behalf.
- Saved commands, Spotlight's `> command` and the command log's "Type into Terminal again" type a command at the prompt; you press Enter.
- Host keys are checked on every connection. A changed host key refuses the connection; there is no "ignore" button.

## Users: accounts and invitations

The Users app (ADR 0057) changes real accounts as root, through the same sudo path as the other apps; every command is shown before it runs and checked again by the server side. It writes only its own `/etc/sudoers.d/davish-u-<name>` (checked with `visudo -cf` before it is moved in), its record in `/etc/davish-users/`, ACL entries for the account it is changing, and group memberships; it never takes the admin right from the account Davish logs in with.

An invitation to an account carries no secret: the server, its pinned host key, the account name and the owner's identity, signed. The invited device makes its own key and sends the public half, signed with its identity. **The safety number is what stops a stolen link**: anyone holding the link could send a key of their own, so the owner must compare the 12 digits with the person, out of band, before approving. An invitation is used once and expires after 7 days; a key with options (`command=`, `from=`) or a certificate is refused.

## Exporting a table

Database → a table → Export writes the whole table to a file on your computer, as CSV, JSON, XML or SQL INSERT statements, in the place you choose. Davish reads it read-only, 1,000 rows per statement, the same way the table view reads a page, and each of those reads appears in the command log. The file holds the table's data as it is on the server, not encrypted: anything secret in the table (password hashes, tokens, personal data) is then on your disk in plain text. The file is created readable by your user only, and is written to its place only once the export finished.

## The terminal on this computer

A **Tab on This Computer** in Terminal runs your own shell (your login shell on macOS and Linux, PowerShell or cmd on Windows) on the computer running Davish, with your user's rights, exactly as a terminal app would. Nothing in it goes to a server or anywhere else, and it is not recorded in the command log. The app lock stops typing into it as it does for a server's terminal. With Settings → Terminal → Davish prompt on, a zsh or bash shell there gets Davish's prompt from files Davish keeps in its own cache folder; your own startup files are read first and never changed.

## This computer's numbers

While no server is connected, the menu bar shows the CPU, memory, disk and network use of the computer running Davish, marked "This computer". Davish reads counters the operating system already keeps (`/proc` on Linux, Mach and sysctl on macOS, the Windows API on Windows). It runs no command to get them, writes nothing to disk, and sends them nowhere.

## Ollama

The Ollama app talks to Ollama's API through your existing SSH connection, a forwarded channel to the address the server sees, like `ssh -L` but with no port opened on your computer or the server. Ollama's API has no password, so nothing listens anywhere. Finding Ollama only reads (`ps`, `systemctl show`, `docker ps`, `docker inspect`, keeping only `OLLAMA_HOST` from a container's environment). Pulling and deleting a model show the equivalent `curl` line first and go in the command log; chats are not saved.

## AI agents (MCP)

Settings → AI agents (MCP) is off by default. Turned on, it lets an AI agent on your computer (Claude Code, Codex, Cursor…) read the servers you tick, through the Davish already open (ADR 0048):

- The agent runs `Davish mcp`, which relays to the app over a socket in your own config folder (`mcp.sock`, readable by you only), after presenting a random token the app writes next to it (`mcp.token`) each time the feature is turned on. No network port is opened.
- Only servers you tick, only while they are connected, and only while Davish is unlocked. The agent gets no password, key or new connection.
- The tools only read: system overview, top processes, disks, containers and their logs, services and their journal, nginx sites, listening ports, cron jobs. There is no tool that runs a command you or the agent type, changes a server, reads a file or reads environment variables, and no sudo. Every command a tool runs is in the command log as "AI agent (MCP)".
- Davish sends nothing to an AI provider itself. What a tool returns goes wherever your agent sends it, and logs or process command lines can hold secrets.

## Assistant

The Assistant app (ADR 0049) runs the Claude Code installed on your computer as a child process of Davish, about one server at a time:

- Davish starts it in print mode with no built-in tool (`--tools ""`: no shell, no file reads or writes, no web), only Davish's MCP server (`--strict-mcp-config`), none of your settings, hooks or slash commands (`--setting-sources ""`, `--disable-slash-commands`), nothing saved to disk (`--no-session-persistence`), and an empty working folder. It refuses a Claude Code whose help lacks any of these switches, and stops an agent whose first message lists a tool that is not Davish's.
- Your question goes to the agent's standard input, never onto its command line.
- Each conversation gets its own random token for the MCP socket. That token opens only the one server of the conversation, works whether or not Settings → AI agents (MCP) is on, never changes which servers outside agents may read, and is refused while Davish is locked. It reaches only the `Davish mcp` bridge, through a config file readable by you only that is deleted when the conversation ends; it is kept out of the agent's own environment.
- Closing the window, Stop, locking Davish and quitting end the agent; one that does not exit is killed after three seconds.
- The tools and the command log are those of AI agents (MCP) above. A command in an answer is only typed into a terminal, through the same check as other text not written by you, and only when it is one line; Enter is yours.
- Davish holds no API key and calls no AI provider. Claude Code uses its own sign-in, and what the tools read goes to its provider.

## Network and telemetry

- No telemetry, analytics or crash reporting.
- Besides your servers, Davish talks to one place on its own: the GitHub Releases API, to check for updates. Updates are verified against a signature before they are installed. On Windows, a copy an older installer put in Program Files updates by running the new `setup.exe`, checked the same way; it installs Davish for the current user and uninstalls the old copy with that copy's own uninstaller, after Windows asks for permission.
- Git author pictures are off until you turn them on in Settings → Security. On, the Git app loads commit authors' and your GitHub account's pictures from GitHub and Gravatar, which see the GitHub login or a hash of the email; off, it shows initials and contacts neither.

## Out of scope

The app lock protects against someone using your unlocked computer. It does not encrypt data at rest, except saved server passwords; use full-disk encryption for that.
