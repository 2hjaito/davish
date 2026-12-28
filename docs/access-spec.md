# Davish Access specification

**Status: draft 1, for review. Nothing here is implemented yet.** Davish Access lets the owner of a server give another person (an intern, a contractor) time-limited, read-only access to it, without handing over any password or key. The owner's device signs a short-lived OpenSSH user certificate; the server's own `sshd` and Linux permissions decide what that person can do. Davish installs nothing on the server.

The decision record is ADR 0051. A change to the certificate format, the server configuration or the threat model changes this file first.

## 1. Goals and non-goals

Goals

- **No shared secrets.** The person's private key never leaves their device. The owner's CA key never leaves the owner's device. Nothing that crosses between them can log in on its own.
- **Short-lived by default.** Every login needs a certificate that expires: 1 hour by default, 8 hours at most, enforced by the signing code.
- **The server enforces it.** What the person can do is decided by `sshd` and the Linux account, not by the Davish app. A modified Davish gives them nothing more.
- **Agentless.** One drop-in file for `sshd`, a few root-owned files and one Linux user per person. No daemon, no agent, no proxy.
- **Every destructive step is shown first.** Setting up, creating a user, revoking and removing all follow the project's rule for destructive actions: the exact commands, the effect, a read-only listing first where a selector is involved.
- **No lockout.** Setting it up must never cost the owner their own access.

Non-goals (draft 1)

- Recording what the person types. Davish knows who logged in, when, and with which certificate; not each command.
- Blocking outbound network use from the server during a session.
- Roles beyond "view only" (an operator role with chosen `sudo` rules is a later draft).
- Servers without `/etc/ssh/sshd_config.d/` (OpenSSH older than 8.2, or a distribution that does not include it).

## 2. Terms

| Term | Meaning |
|---|---|
| Owner | The person who already administers the server and grants access. |
| Member | The person who receives access. |
| Owner device | A computer or phone of the owner running Davish. Each has its own CA key. |
| CA key | An Ed25519 key pair that signs user certificates. Private half in the owner device's keychain (Keychain, Credential Manager, libsecret, Android Keystore). |
| Access user | The Linux account Davish creates for a member on one server, named `davish-<name>`. |
| Principal | The name a certificate is valid for: `davish-<name>@<server id>`. |
| Identity key | An Ed25519 key pair of each Davish installation, used to sign requests and to recognise a member's device. |

## 3. Server configuration

### 3.1 Files

All under root, directories `0755`, files `0644`, owner `root:root`.

```
/etc/ssh/sshd_config.d/50-davish-access.conf
/etc/ssh/davish/ca.pub                   one CA public key per owner device
/etc/ssh/davish/principals/davish-<name> one line: davish-<name>@<server id>
/etc/ssh/davish/revoked.krl              key revocation list, may be empty
/etc/ssh/davish/grants/davish-<name>     the folders shared with that user, one per line
```

The drop-in:

```
TrustedUserCAKeys /etc/ssh/davish/ca.pub
AuthorizedPrincipalsFile /etc/ssh/davish/principals/%u
RevokedKeys /etc/ssh/davish/revoked.krl

Match User davish-*
    AuthorizedKeysFile none
    PasswordAuthentication no
    KbdInteractiveAuthentication no
    AllowTcpForwarding no
    AllowAgentForwarding no
    AllowStreamLocalForwarding no
    X11Forwarding no
    PermitTunnel no
    PermitUserRC no
```

- A user with no file under `principals/` accepts no certificate, so `root` and every existing account keep working exactly as before and cannot be reached with a Davish certificate.
- `AuthorizedKeysFile none` means an access user can only log in with a certificate: a key the member adds to `~/.ssh/authorized_keys` is ignored.
- If `RevokedKeys` names a file that is missing or unreadable, `sshd` refuses public key authentication for every user. The file is therefore created before the drop-in and removed after it.
- The server id in the principal is Davish's id for that server, so a certificate for one server is not valid on another server that trusts the same CA.

### 3.2 Setting up (once per server)

Read-only checks first; any failure stops before anything is written.

1. `sshd -T` (with `sudo`) must not already set `TrustedUserCAKeys`, `AuthorizedPrincipalsFile` or `RevokedKeys`. Davish never overrides a CA setup it did not make.
1. Logins limited by `AllowUsers`: the drop-in adds `AllowUsers davish-*` (sshd adds AllowUsers lines together). On a server without AllowUsers the line is left out, since there it would shut out every other account. `AllowGroups` stops the setup in this draft, as does a `DenyUsers` or `DenyGroups` pattern that could match `davish-*` (a pattern Davish cannot read counts as matching).
2. The main config must include `sshd_config.d/*.conf` and `sshd -V` must report OpenSSH 8.2 or later.
3. No existing account matches `davish-*` (the `Match` block would apply to it).
4. The server clock is within 2 minutes of the owner device's, or the owner is warned.
5. None of the target paths is a symbolic link.

Then, as root:

1. Create `/etc/ssh/davish/` and `principals/`, write `ca.pub` and an empty `revoked.krl` (`ssh-keygen -k -f`), each through a temporary file in the same root-owned directory and `mv`.
2. Write the drop-in the same way and run `sshd -t`. On failure remove the drop-in and stop.
3. Start a rollback timer that removes the drop-in and reloads `sshd` after 120 seconds unless cancelled.
4. `systemctl reload ssh` (or `sshd`); never `restart`, so open sessions stay.
5. Open a **second** connection with the owner's existing credentials. On success, cancel the timer. On failure, the timer restores the previous configuration.

Removing the setup is the reverse, listed first: the drop-in, then the files Davish wrote, never the directory if it holds anything else.

### 3.3 Access user

Created only after a read-only scan (3.4) has been shown to the owner.

- `useradd --create-home --shell /bin/bash --user-group davish-<name>`; password field `*` (no password, not locked, so certificate login works with PAM).
- No supplementary groups except `systemd-journal` when the owner ticks "can read logs". After creation `id davish-<name>` is checked; any other group means the user is removed and an error shown.
- Folders are absolute, clean paths of ordinary characters. Never shared whole: `/`, `/root`, `/etc`, `/home`, `/var`, `/usr`, `/opt`, `/srv`, `/boot`, `/tmp` (a folder inside them may be chosen). Never shared at all, nor anything under them: `/root`, `/etc/ssh`, `/etc/ssl/private`, `/proc`, `/sys`, `/dev`, `/run`, `/boot`, `/var/lib/docker`, `/var/backups`. The chosen folders are recorded in `grants/davish-<name>`, so removal takes back exactly those ACL entries.
- Read access to the folders the owner chose: `setfacl -R -m u:davish-<name>:rX <folder>` and the default ACL for new files. Requires the `acl` package; when missing, Davish says so and does not install it.
- Added to `/etc/cron.deny` and `/etc/at.deny`; `loginctl show-user` must not report lingering.
- A process limit in `/etc/security/limits.d/50-davish-<name>.conf`.
- `chage -E <date>` when the owner sets an end date.
- The principal file is written last, so the account is unreachable until everything else succeeded.

Names: `davish-` followed by `[a-z][a-z0-9-]{1,20}`. Every argument goes through `shellx.Quote`.

### 3.3a Access group (ADR 0054)

A group gives the same read access to several access users, each still its own account.

- Setup, once per server, after the read-only scan (3.4): `groupadd davish-g-<name>` (`davish-g-` then `[a-z][a-z0-9-]{1,16}`), stopping when a group or account of that name exists. The folders, checked like a user's, are written to `grants/davish-g-<name>` before any ACL, then `setfacl -R -P -m "g:davish-g-<name>:rX" <folder>` and the default ACL, so folders made later are read too. A failure takes back what was done.
- A member is an access user (3.3) created with `-G davish-g-<name>`; the create stops unless that group exists and has a grants file, so only a group Davish set up can be joined. The `id` check accepts exactly the user's own group, `systemd-journal` when chosen, and that access group.
- An access user's name may not start with `davish-g-`, since `useradd --user-group` gives each user a group of its own name.
- Removing a group: list first (the group, its members, the folders in its grants file) with the same paths the removal uses. Removal refuses while the group has members (each is removed as an access user first) and refuses a group without a grants file; it takes back `g:davish-g-<name>` and `d:g:davish-g-<name>` on the recorded folders only, then `groupdel`.

### 3.4 Read-only scan before creating an access user

The scan runs as `nobody` (`runuser -u nobody -- find … -readable`), so it lists what an unprivileged account can actually read, not what root sees.

Listed to the owner, each with its path and mode:

- Files readable by every user that look like secrets, under `/var/www`, `/srv`, `/opt`, `/home`, `/etc`: `.env`, `*.env`, `wp-config.php`, `*.pem`, `*.key`, `id_rsa`, `id_ed25519`, `*.sqlite`, `*.db`, `config.php`, `database.yml`, `settings.py`.
- Home directories readable by others.
- `/proc` mounted without `hidepid` (every user sees the command lines of every process, which may carry passwords).

The owner fixes what they want and confirms. The dialog says that a view-only user can still read everything the system lets every user read.

### 3.5 Revoking and removing

- **Revoke a certificate**: add its serial to the KRL (`ssh-keygen -k -u -s ca.pub -f revoked.krl <spec>`), then stop the user's processes (`pkill -u davish-<name>`), since a certificate only gates logging in.
- **Remove an access user**: list first (the account, its principal file, the ACL entries Davish added, its running processes, its cron/at deny lines) with the same constants the removal uses; then remove exactly those. Never `userdel -r`: the home directory is removed only if it holds nothing but what `useradd` created, otherwise it is listed and left.

## 4. Certificates

| Field | Value |
|---|---|
| Type | user certificate |
| Key | the member's public key: Ed25519, ECDSA P-256, or RSA of 3072 bits or more; anything else refused |
| Signature | the owner device's Ed25519 CA key |
| ValidPrincipals | exactly one: `davish-<name>@<server id>` of a user Davish created on that server |
| ValidAfter | now − 5 minutes |
| ValidBefore | now + duration; default 1 hour, the signing code caps it at 8 hours whatever is asked |
| KeyId | `davish:<member identity fingerprint>:<request id>` |
| Serial | 64 random bits, kept in the owner's issuance log |
| Critical options | none |
| Extensions | `permit-pty` only; extensions asked for in a request are ignored |

Signing asks for biometric or device authentication every time.

## 5. Requesting and approving (draft 1: offline, by QR)

1. **Pairing**, once, in person. Each device shows a QR code with its identity public key; both show the same 12-digit safety number derived from the two keys (SHA-256 over both keys in a fixed order). The owner's device pins the member's identity key.
2. **Request.** The member's device makes an SSH key pair in its keychain and shows a QR code holding: request id (128 random bits), server id, access user, duration asked, reason, the SSH public key, an expiry 10 minutes ahead, and an Ed25519 signature by the member's identity key over all of it.
3. **Approve.** The owner scans it. Davish checks the signature against the pinned identity key (unknown key: no Approve button), the expiry, that the request id has not been seen, that the access user exists on that server. It shows server name, environment label, user, duration, reason and the member's name; the owner approves with biometrics.
4. **Certificate.** The owner's device shows the certificate as a QR code; the member's device scans it, checks that it certifies its own public key, and stores it with its expiry.

### 5.1 Through the account (draft 1.1)

When the owner is signed in to davish.app, the invitation also carries the owner's account id and **box key** (an X25519 key derived from the identity seed with HKDF-SHA256, info `davish/access/box/v1`), inside the signed body. A member signed in too adds its own account id and box key to the request, and sends it to the owner's account: sealed with an ephemeral X25519 key, HKDF-SHA256 and XChaCha20-Poly1305 (`DAB1` ‖ ephemeral key ‖ nonce ‖ ciphertext, the two public keys as additional data). The approved reply goes back the same way. The text inside stays the signed text of a QR code and is checked the same way, so the box only hides it from the server.

davish-api's mailbox (`/v1/access/messages`) stores the sealed bytes, who sent them to whom and when, for a day at most; only confirmed accounts use it, an account sends 30 an hour and holds 50 waiting. A running Davish looks at the mailbox every minute (never while locked), keeps arriving requests for approval, saves a reply from the owner of an accepted invitation as that server's certificate, and deletes every message it read. It shows a notification for either. There are no push services: a device not running Davish sees its mail when it next runs. The QR flow stays, and works without any account.

| # | Attack | Defence | Test |
|---|---|---|---|
| B6 | The API reads or changes a message | Sealed to the recipient's box key; the text inside is signed. Limit: the API sees who wrote to whom, when and how much | A tampered box, or one for another identity, does not open |
| B8 | A forged reply sealed to the member | Accepted only when signed by the owner of an invitation this device accepted, with a certificate from its CAs | A reply signed by another key is dropped |

### 5.2 A shared list (draft 1.2)

An owner can send known members (pinned, and whose last request came through the account, so their account id and box key are known) a list of servers and saved commands: an address book for the team. The list is signed by the owner's identity, sealed to each member's box key, and goes through the mailbox (up to 60 KiB). It holds a server's name, host, port, user, group and pinned host key, and a command's name, text and tags; never a password, passphrase, key, key path, proxy command or notes. A member's device keeps a list only from an owner whose invitation it accepted, and only when it is newer than the one it holds from that owner. Nothing is added by arriving: the person adds a server (saved with the default login, its host key pinned from the list) or a command to their saved commands, and a command never runs by arriving.

| # | Attack | Defence | Test |
|---|---|---|---|
| F1 | A stranger sends a list with a harmful command | Kept only from an owner whose invitation this device accepted; nothing is added or run by arriving | A list from an unknown owner is dropped |
| F2 | An old list replayed to undo a change | A list replaces only an older one from the same owner | An older list is ignored |
| F3 | A list smuggles a proxy command or odd user | Only the fields above; user and host are checked as a saved server's, commands refuse control characters | Bad hosts, users and commands are refused |
| F4 | A removed member keeps the list | Limit: what was sent stays on that device, as with any address book | — |

### 5.3 Group invitations (ADR 0054)

1. **Invitation.** The owner invites a named person into an access group (one of the owner's templates): a `ginvite` signed by the owner's identity, holding a random 128-bit id, the group, the person's name, the owner's identity and name, an expiry (3 days by default, at most 7) and, when signed in, the owner's account id and box key. It names no server, host, user or CA, so it can travel by email. It is shown as a QR code and as a link `https://davish.app/join#<ginvite>`; the part after `#` never reaches the web server. Davish does not send email: a button opens the owner's mail program with the link.
2. **Join.** The person's device opens the text or the link, shows the owner's name and the 12-digit safety number, and answers with a `join` signed by its own identity: a random id, the invitation id, the group, its identity, the name it gives, an expiry 24 hours ahead and, when signed in, its account id and box key. The join goes through the mailbox when both sides have an account, otherwise as a QR code or text. The device remembers the invitation it answered.
3. **Compare and approve.** The owner's device keeps a join only when it answers an invitation it made, of the same group, unexpired and not used. It shows the invited name, the name given, the group and the safety number, marked "not compared". The owner compares the number with the person over a channel other than the one the link went by; only then does "the numbers match" pin the identity, and only a pinned identity can be let into the group. Approving uses up the invitation. It grants nothing on a server: each access user is still created with its own confirmation (3.3, 3.3a) and each certificate approved on its own, with the owner's authentication.
4. **Server invitations.** When the owner creates the access user for a member, Davish makes that server's invitation (5) and, when both sides have an account, sends it through the mailbox. The member's device keeps a server invitation only from an owner whose group invitation it answered, and adds nothing by itself: the person adds or declines it.

5. **Links.** Davish registers the `davish:` scheme (desktop, Android, iPhone). `davish://join#<text>` and `davish://access#<text>` open the Access app with the text filled in: an invitation or a certificate on My access, a join or a request on Approve. The text is read as a pasted one would be; nothing is accepted, saved or sent by arriving. Anything else, or a text over 8 KiB, is ignored.

| # | Attack | Defence | Test |
|---|---|---|---|
| G1 | Someone who reads the email uses the link first | One use, a named person, an expiry; no approval before the safety number is compared and pinned | A join cannot be approved before the number is matched; a second answer to a used invitation is refused |
| G6 | A forged join, or one answering another device's invitation | Signed by the identity it carries; kept only when it answers an invitation of this device | A join for an invitation this device never made is not kept |
| G8 | A page or app opens a davish:// link to push a text into Davish | The link only fills in the box and shows the text with its safety number; the person accepts or not, as with a paste | A link for an unknown kind, or with spaces or control characters, opens nothing |
| G7 | A stranger sends the member a server invitation | Kept only from an owner whose group invitation the device answered; nothing added by arriving | An invitation signed by another owner is dropped |

### 5.4 Approving several, and login notices (ADR 0054, step 4)

- **Several at once.** Approve lists the waiting requests with their member, group, server, account and reason. Only a request whose member is pinned (safety number compared) can be picked. The owner approves the picked ones of a server with one fingerprint check (`ApproveMany`, at most 20); each request is checked as a single one is, again just before it is signed (the hourly limit counts those signed a moment before), and gets its own certificate, serial and log line. One that fails does not stop the others; each result says why.
- **Login notices.** While Davish is connected to a server with a certificate issued in the last 24 hours, it reads that server's sshd log once a minute (the read of 6) and notifies the owner of each certificate login it had not seen, with who, where, when and from which address, and a Revoke button that opens the revocation confirmation (3.5). The first read only notes what is there. Davish hears of a login only while connected to that server (agentless); it catches up on the next read after reconnecting. A server where the read needs a sudo password Davish does not hold is skipped, not asked. The reads change nothing and stay out of the Command log (`audit.Background`), as Monitor's readings do.

| # | Attack | Defence | Test |
|---|---|---|---|
| G9 | A batch signs a request the owner would not have signed alone | Each request is checked as a single one, a member must be pinned, the limit is checked again before each signature | An unpinned member's request in a batch is not signed; the others are |

## 6. Audit

- The owner device keeps an append-only issuance log: time, member, server, user, duration, reason, serial, request id.
- Davish reads the server's `sshd` log with the owner's rights and shows each certificate login (`Accepted publickey for davish-… ID davish:… serial N CA …`).
- Access users cannot write `/var/log` or the journal.

## 7. Threat model

Attackers considered: a malicious or deceived member; someone holding the member's or the owner's laptop or phone; someone controlling the network or davish-api; another user on the same server.

Every row has a defence enforced by code, `sshd` or Linux, and a test required before the slice that builds it is merged. "Limit" marks what cannot be fully prevented; the interface says so.

### 7.1 Certificates and CA keys

| # | Attack | Defence | Test |
|---|---|---|---|
| A1 | Member edits the expiry of a certificate | The CA signature breaks; the signing code caps durations at 8 hours | A tampered certificate is refused; a 48-hour request yields 8 hours |
| A2 | Certificate for `root` or the owner's account | Signing accepts only principals of access users Davish created; other users have no principal file | Signing for `root` fails; a self-made `root` certificate is refused by `sshd` |
| A3 | Certificate for server A used on server B | Principal bound to the server id | A's certificate is refused on B |
| A4 | Request asks for port, agent or X11 forwarding | Only `permit-pty`; the `Match` block disables forwarding too | Issued certificates carry no other extension; `ssh -L/-D/-R` refused |
| A5 | Weak member key (RSA 1024, DSA) | Key type and size allow-list | Table test per key type |
| A6 | Member's key and certificate stolen | Keychain storage, 8-hour cap, KRL revocation. Limit: usable until expiry or revocation | A revoked certificate is refused |
| A7 | Member lends access to someone else | As A6; KeyId in the `sshd` log. Limit: cannot tell who types | The login log shows the right KeyId |
| A8 | Malware on the owner device takes the CA key | Keychain, biometrics for each signature, one CA per device. Limit: a fully compromised device can sign | Signing without authentication fails |
| A9 | Owner loses a phone | App lock and biometrics; "Remove device" deletes its CA line on every server from another device | After removal its certificates are refused, others still work |
| A10 | Server clock skew stretches validity | 5-minute back-dating only; skew over 2 minutes warned at setup | Warning on a server 10 minutes off |
| A11 | Serial collision revokes the wrong person | 64-bit random serials | Revoking one serial leaves another certificate working |

### 7.2 Requesting and approving

| # | Attack | Defence | Test |
|---|---|---|---|
| B1 | Forged request with the attacker's key | Signed by the member's pinned identity key; unknown key cannot be approved | A request signed by another key is refused |
| B2 | QR swapped during pairing | Both screens show the same safety number to compare | Equal keys give equal numbers, different keys different |
| B3 | Replay of an approved request | Random request id, 10-minute expiry, seen ids remembered | A repeated or expired request is refused |
| B4 | Member tricks the owner into broad access on production | Draft 1 has only the view-only profile; the approval screen shows server, environment label, user, duration and reason; default 1 hour | The approval screen shows every field |
| B5 | Request flooding to wear the owner down (online draft) | 5 requests an hour per member, biometrics for each, no bulk approval | The sixth request is refused |
| B6 | davish-api swaps keys or reads requests (online draft) | End-to-end encryption to the owner's identity key, signed by the member. Limit: the API sees who asks whom and when | A request altered in transit is refused |
| B7 | davish-api is down | The QR flow needs no network | The QR flow works offline |

### 7.3 Server setup

| # | Attack | Defence | Test |
|---|---|---|---|
| C1 | A broken config locks the owner out | `sshd -t`, reload, second connection, 120-second rollback | A deliberately broken config rolls back and the owner still logs in |
| C2 | Missing KRL makes `sshd` refuse every key | KRL written before the drop-in, removed after it | The owner's key works after setup and after removal |
| C3 | Davish overrides an existing CA setup | Stop when `sshd -T` already sets any of the three directives | Setup refuses on a server with `TrustedUserCAKeys` |
| C4 | Another local user edits `ca.pub` or a principal file | Root-owned, 0755/0644, checked on every visit | Wrong modes are reported in red |
| C5 | Symlink swapped in to redirect a root write | Temporary file in the root-owned directory then `mv`; refuse if the target is a link | A planted link stops setup and its target is unchanged |
| C6 | Shell characters in names or folders | Name pattern; every argument through `shellx.Quote` | Bad names are refused |
| C7 | The `Match` block catches an existing `davish-*` account | Setup stops when one exists | An existing `davish-x` stops setup |
| C8 | The drop-in's `AllowUsers` line shuts out every other account on a server that had none | The line is added only when `sshd -T` already shows AllowUsers; `AllowGroups` and matching Deny patterns stop the setup | Status tests for each; the test container (which has AllowUsers) still lets its users in after setup |

### 7.4 Access user on the server

| # | Attack | Defence | Test |
|---|---|---|---|
| D1 | Member adds their own key to `authorized_keys` to keep access | `AuthorizedKeysFile none`, no password or keyboard-interactive for `davish-*` | The added key is refused |
| D2 | Tunnelling into the internal network | Forwarding, tunnels and `~/.ssh/rc` disabled in the `Match` block | `ssh -L/-D/-R` refused |
| D3 | Escalation through `sudo`, `wheel`, `docker`, `lxd`, `disk`, `adm` | Never added; `id` checked after creation | The new user has only its own group (and `systemd-journal` if chosen, and its access group) |
| D4 | Reading world-readable secrets | Scan and list before creation. Limit: Linux lets every user read them | A tree with a 0644 `.env` shows it in the list |
| D5 | Reading passwords from other processes' command lines | Warn when `/proc` has no `hidepid`. Limit: Davish does not change it | The warning shows without `hidepid` |
| D6 | Reading other users' homes | Homes readable by others are listed | A 0755 home is listed |
| D7 | Background processes outliving the certificate (`nohup`, cron, at, user services) | cron/at deny, no lingering, running processes listed, stopped on revoke. Limit: a certificate gates login only | `crontab -e` refused; a background process is listed and stopped on revoke |
| D8 | Using the server as a stepping stone (curl, scans) | Limit in draft 1, stated in the interface | — |
| D9 | Fork bomb, filling the disk | Process limit. Limit: no disk quota in draft 1 | Excess processes refused |
| D10 | Kernel or setuid exploits | Out of scope; Packages shows pending updates. Limit: applies to every unprivileged user | — |
| D11 | Erasing logs | Logs are root's; access users cannot write them | Writing `/var/log` fails |
| D12 | Removal deletes data Davish did not create | List first with shared constants, no `userdel -r` | A tree with files that must stay still has them after removal |

| G2 | A user `davish-g-x` takes the name of group `davish-g-x` | User names may not start with `davish-g-` | A user so named is refused |
| G3 | A member joins another group, or a dangerous one | Only `davish-g-` names, only a group with a grants file; `id` checked | Joining a hand-made `davish-g-` group without grants fails and leaves no account |
| G4 | Removing a group strips other ACL entries | Only `-x g:<group>` on the folders in its grants file | Another group's and user's entries, and the group's entry on a folder outside its grants, are still there |
| G5 | A group is given a refused folder | The folder checks of 3.3 | `/etc/ssh` is refused |

### 7.5 The member's device and the app

| # | Attack | Defence | Test |
|---|---|---|---|
| E1 | A modified Davish ignores "view only" | Irrelevant: `sshd` and Linux enforce it | D1–D3 tests run with plain `ssh` |
| E2 | Member's private key taken from a file | Made and kept in the keychain, never written as a file | No key file in the app's data folder |
| E3 | Owner forgets a member who left | Certificates expire; account end date; reminder for members not seen for 30 days | After the end date a fresh certificate is refused |
| E4 | Forged KeyId in logs | KeyId is inside the signed certificate | A certificate with an edited KeyId is refused |

## 8. Test plan

Every test in section 7 runs in `make test-integration` against the test sshd in Docker, with plain `ssh` as well as Davish's own client. The tree used for setup and removal tests holds files Davish must not touch (an existing `sshd_config.d` file, another user's home, an unrelated ACL), and each test checks they are unchanged.

## 9. Open questions

1. CA key on iOS: the Secure Enclave holds P-256, not Ed25519. Draft 1 keeps Ed25519 in the Keychain with user presence; an ECDSA P-256 CA in the Secure Enclave is the alternative.
2. `systemd-journal` lets the user read the whole journal, which may hold secrets another service logged. Offer it, with that sentence in the dialog, or not at all?
3. An operator profile (chosen `sudo` rules, for example `systemctl restart <unit>`) for a later draft.
