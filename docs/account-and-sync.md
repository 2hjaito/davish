# Local use, the davish.app account and sync

Davish works fully without an account. The account and sync are optional, in beta, and off unless you turn them on. This page says what leaves your computer in each case, and what the davish.app server can and cannot do with it.

[Tiếng Việt](account-and-sync.vi.md)

## Without an account (local only)

Everything stays on your computer. Davish talks to:

- **Your own servers**, over SSH and SFTP, from this computer. Nothing is installed on them.
- **GitHub, to check for a new version** (`api.github.com`, and GitHub's download servers when you install one). Turn it off in Settings → About → **Check for new versions**. Before installing, Davish checks the download against a checksum list signed with the project's key.
- **github.com, for profile pictures**, only if you add a GitHub account in the Git app.

That is all: no telemetry, no analytics, and nothing goes to davish.app. Server details live in your data folder; passwords, passphrases and the app lock's secrets live in the system keychain.

## With an account and sync (beta)

Signing in to davish.app and turning sync on keeps your servers, settings and saved commands the same on your computers. Then Davish also talks to **`api.davish.app`**, and only to send and receive what sync needs.

### What is synced

- **Servers:** name, host, port, user, login method, the path of the key file (not the key), colour, tag, group, jump host, proxy command.
- **Settings** from a fixed list of ones that make sense on another computer.
- **Saved commands.**

Never synced: passwords, passphrases, SSH private keys, the app lock, anything in the keychain, files from your servers, terminal history, logs.

### End-to-end encryption

Everything synced is encrypted **on your computer**, before it leaves, with keys the server never has:

- Your **passphrase** (not your davish.app password) and a **Secret Key** made on your computer open the account's keys. The **recovery key** opens them too. Both keys are in your **Emergency Kit**, shown once when you turn sync on.
- Each record is sealed with XChaCha20-Poly1305 and tied to its account, its id, its version and the key epoch, so the server cannot move one record into the place of another, or change it, without the app noticing and refusing it.
- Davish never sends the passphrase, the Secret Key or the recovery key anywhere.

### What the server can see

The server stores encrypted records it cannot read. It does see: your e-mail address, the names, systems and Davish versions of your signed-in computers and when they were last seen, how many records you have, their padded sizes, and when they change. It cannot see server names, hosts, users, commands or settings.

### If the server is attacked or misbehaves

Assume the worst: someone controls davish.app. Then:

- **They cannot read your data.** They have only ciphertext and no key to open it.
- **They cannot slip in keys of their own.** Each computer remembers a fingerprint of the account's key and refuses a different one; a new key is accepted only with a proof made with the old key (after you change keys yourself). If something does not check out, sync stops with a red status and writes nothing.
- **They cannot change what arrives.** A record that does not open, or does not match its id, is refused. A server that arrives by sync has its proxy command unconfirmed: it does not run until you have seen it and said yes.
- **They cannot empty your computer.** What is on your computer stays there. A deletion that arrives for more than a few items is held until you decide, a deleted item can be put back with Undo, and a copy replaced by sync is kept in local history.
- **What they can do:** stop sync, or delete the encrypted copy they hold. Your computers keep their data; you can sign out and keep working locally.

### Your keys, your responsibility

Because nobody else holds the keys, nobody can recover them for you:

- Forgot the passphrase or lost the Secret Key? Use the **recovery key**: you set a new passphrase and get a new Secret Key.
- Lost a computer? In Settings → Account, sign it out and **change the account's keys**: it can no longer read what is synced afterwards. It keeps what it had already downloaded.
- Lost the passphrase **and** the recovery key? The synced data cannot be opened by anyone, davish.app included. What is on your computers is not affected.

### Turning it off

Settings → Security can turn every account feature off. Signing out keeps everything on this computer. The details of the design are in [sync-spec.md](sync-spec.md).
