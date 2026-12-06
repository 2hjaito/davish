# Davish sync specification

**Status: draft 1, for review.** Nothing in this document is implemented except what section 3 marks as shipped. The client (`2hjaito/davish`) and the server (`daeviz/davish-api`) both follow this file; a change to the wire format or the cryptography changes it first.

## 1. Goals and non-goals

Goals

- **Local-first.** The app always reads and writes its own files. Sync runs in the background and never blocks the interface. Without an account the app is complete and nothing leaves the computer.
- **End-to-end encrypted.** The server stores blobs it cannot read and cannot alter without the client noticing.
- **Per-record sync.** Servers, settings and so on sync one record at a time, never whole files.
- **A small server.** No server-side business logic that needs plaintext.

Non-goals for v1

- Syncing **private keys, passwords or key passphrases**. They never leave the computer. A synced server that logs in with a password asks for it again on each device.
- Sharing between users or teams (a later product).
- Real-time push. Clients poll; a push channel can be added later without changing the record format.

## 2. Terms

| Term | Meaning |
|---|---|
| **Account** | An email and a login password on the server. It identifies the owner of blobs; it does not grant the ability to read them. |
| **Passphrase** | A secret only the client knows. It protects the vault key. It is **not** the login password and is never sent to the server. |
| **Vault key (VK)** | 32 random bytes made on the first device. Everything synced is encrypted under keys derived from it. |
| **Recovery key** | A second way to unwrap the VK, shown once when sync is turned on. |
| **Device** | One installation of the app, with an id, a name and refresh tokens. |
| **Record** | One synced item: a server, a setting, a saved command. |
| **Epoch** | A counter of the VK's generation. It rises when the VK is replaced (section 6.4). |

## 3. Relation to what exists

Shipped (PR #425, ADR 0041): the `.davish` export. `internal/vault` seals a blob under a passphrase (Argon2id, XChaCha20-Poly1305, header authenticated as additional data) and `internal/portable` defines the record shape (`id`, `updatedAt`, `version`, `deleted`) that sync reuses as is. A `.davish` file and a sync batch therefore describe servers the same way, and the same validation applies to both (section 9).

### 3.1 Record types

| Type | v1 | Notes |
|---|---|---|
| `server` | yes | The fields of `portable.Record`: no secrets, no `ProxyTrust`, no control socket. |
| `setting` | yes | One record per key, only keys on the allowlist (the same list as the `.davish` export). |
| `snippet` | yes | Saved commands. Never run by themselves (section 9). |
| `layout` | later | Per-server desktop: icons, widgets, windows. |
| `note` | later | Free text per server. |

Whatever is added later follows the rule of ADR 0027: **an allowlist, never a blocklist**. A new field or key does not sync until someone classifies it, and a test lists every key the code writes and requires each one to be marked "syncs" or "does not sync". The `trusted` hash of a desktop script icon (ADR 0013) **never** syncs, so a script that arrives by sync asks again before its first run.

**Overlap to settle.** ADR 0027 (milestone M55, not implemented) proposes a separate, unencrypted settings export with parts for appearance, saved commands, per-server desktops and servers. The `.davish` export of ADR 0041 is encrypted and carries servers and the settings allowlist. They describe the same job for different scopes; they should become one file and one set of rules. Open question 9.

## 4. Accounts and authentication

### 4.1 Login password

- The server stores `Argon2id(password)` with a per-user salt, tuned to about 250 ms on the server hardware (start at m=64 MiB, t=3, p=1) and re-tunable: the parameters are stored with the hash and a hash is upgraded on the next successful login.
- Login, registration and password reset give **the same response whether or not the email exists**, and take comparable time, so they cannot be used to list accounts.
- Email must be verified before sync is enabled. A reset link is single-use and expires in 30 minutes. **Resetting the login password does not reset the passphrase** and cannot decrypt anything.
- Open question 1: OPAQUE would keep even the login password off the server. It adds a dependency and complexity; v1 sends the password over TLS.

### 4.2 Web

Session cookie, `HttpOnly`, `Secure`, `SameSite=Lax`, with CSRF protection on every state-changing request. The website **never decrypts sync data** and never asks for the passphrase.

### 4.3 App: device flow

1. App: `POST /v1/auth/device/code` with `{device_name, os, app_version}`. The server replies `{device_code, user_code, verification_uri, expires_in: 600, interval: 5}`. `device_code` is 256-bit random; `user_code` is 8 characters from an alphabet without look-alikes (`BCDFGHJKMPQRTVWXY346789`), shown as `ABCD-EFGH`.
2. The app shows `user_code` and opens `verification_uri` (on davish.app). The user signs in on the web and confirms the code, seeing the device name and OS.
3. App polls `POST /v1/auth/device/token` with `device_code`. Replies: `authorization_pending`, `slow_down`, `expired`, `denied`, or the tokens.
4. Tokens: an **access token** (opaque, 15 minutes) and a **refresh token** (opaque, bound to the device, rotating). The server stores only SHA-256 of each.

`user_code` attempts are rate limited per code and per IP; five wrong attempts burn the code.

### 4.4 Refresh and revocation

- Every refresh returns a new refresh token and invalidates the old one. **Using an invalidated refresh token revokes the whole device's token family** and the user is told, since it means a copy of the token exists somewhere.
- Refresh tokens expire after 60 days without use.
- Revoking a device (section 7) deletes its tokens at once; its next request answers `401 device_revoked`.
- Tokens live in the OS keychain (Keychain, Credential Manager, Secret Service), never in a plain file. Where there is no keychain the app does not store them and asks the user to sign in again each start.

### 4.5 Rate limits (minimum)

| Endpoint | Limit |
|---|---|
| login, per account and per IP | 5 per 15 minutes per account, 30 per hour per IP, then a growing delay |
| register, per IP | 10 per hour |
| forgot-password, per account and per IP | 3 per hour |
| device code, per IP | 20 per hour |
| sync push and pull, per device | 120 per minute |

## 5. Cryptography

All primitives are from `golang.org/x/crypto` (already required by the app) or the Go standard library. The only new construction is the key hierarchy below; no primitive is invented.

### 5.1 Key hierarchy

```
passphrase ──Argon2id(salt, t, m, p)──► KEK_p ─┐
                                               ├─ wraps ─► VK (32 random bytes)
recovery key ──HKDF-SHA256──────────► KEK_r ─┘

VK ──HKDF-SHA256(info = "davish/record/v1/" + epoch)──► K_rec   (encrypts records)
VK ──HKDF-SHA256(info = "davish/pair/v1")────────────► K_pair  (reserved)
```

- **KEK_p**: Argon2id with the parameters stored in the envelope, minimum t=3, m=64 MiB, p=4 at creation; a client refuses to open an envelope whose parameters exceed the caps in `internal/vault` (m ≤ 512 MiB, t ≤ 10, p ≤ 16).
- **Recovery key**: 32 random bytes, shown as 52 base32 characters in groups of 4 plus a 4-character check, **once**. High entropy, so KEK_r = HKDF-SHA256 over it, with no password hashing needed.
- **VK** never leaves a client unwrapped and is never sent to the server in any form the server can open.

### 5.2 Key envelopes

An envelope is the VK sealed with XChaCha20-Poly1305 under a KEK:

```
envelope = { kind: "passphrase" | "recovery",
             epoch,                    // the VK generation it opens
             kdf: { alg, salt, t, m, p },   // passphrase only
             nonce, wrapped }          // wrapped = AEAD(KEK, nonce, VK, AAD)
AAD = "davish/envelope/v1" | user_id | kind | epoch | kdf params | salt
```

Binding `user_id`, `kind` and `epoch` as additional data stops the server from handing one user's envelope to another, or an old epoch's to a new one. `internal/vault` gains an optional `context` argument that is appended to the AAD it already authenticates; the `.davish` export passes none.

### 5.3 Records

```
ciphertext = XChaCha20-Poly1305(K_rec, nonce, plaintext, AAD)
nonce      = 24 random bytes per encryption (never reused, never derived)
AAD        = "davish/record/v1" | user_id | record_id | version | epoch
plaintext  = JSON { type, data, updatedAt, deviceId }
```

- The record **type, the host name and every field are inside the plaintext**. The server sees only: an opaque id, a size, a version, an epoch, a deleted flag and timestamps (section 11).
- `version` in the AAD is the version **this ciphertext is stored under**. Moving an old ciphertext to a new version, to another record id, or to another user makes it fail to open.
- **Failure to decrypt, to authenticate or to validate a record skips that record** and logs a warning with the record id. It never crashes the app and never overwrites local data.

### 5.4 What cannot be fixed by cryptography

A revoked or stolen device already holds the VK and every record it downloaded. Re-keying (6.4) protects what is written **after** the revocation; it cannot un-read what the device saw. The UI says so.

## 6. Keys API and lifecycle

### 6.1 Turning sync on (first device)

1. The user signs in (device flow), chooses a passphrase and sees a strength hint. Davish does not enforce rules beyond a minimum length of 10 and rejects the most common passwords.
2. The client makes the VK, the recovery key and both envelopes, and `PUT /v1/keys` with `epoch: 1`.
3. The recovery key is shown with the warning in 6.5. Sync starts only after the user confirms they saved it.
4. The first push uploads local records (section 8.5).

### 6.2 Adding a device

Two ways, both ending with the new device holding the VK:

- **Passphrase.** The device signs in, `GET /v1/keys`, derives KEK_p, opens the passphrase envelope. The new device then **appears in the Devices list of every other device** so an unexpected one is noticed.
- **Approval from an existing device** (v1.1, not required for the first release). The new device makes an ephemeral X25519 key pair and a pairing session. Key transfer must not rely on the server relaying a public key that the user only compares as a 6-digit number: an attacker controlling the relay could try about a million key pairs until the digits match. Therefore:
  - preferred: a **QR code** shown by the old device that carries a 128-bit secret, which authenticates the exchange (the relay cannot forge it);
  - the short **6-digit code** may be used only with a PAKE (CPace), where guessing is limited to one try per session.

  The old device then sends the VK sealed to the new device's key. Open question 2: which CPace implementation to use (a new dependency).

### 6.3 Passphrase change

The client unwraps the VK, makes a new passphrase envelope with a new salt, and `PUT /v1/keys` with compare-and-swap on the **envelope version**. The VK and the epoch do not change; no record is rewritten.

### 6.4 Re-key (after a device is revoked, or on request)

1. Make VK′ and `epoch + 1`.
2. Re-encrypt **every record** under K_rec′ and push them in one atomic batch together with the new envelopes (`PUT /v1/keys` and the pushes are one transaction on the server).
3. Other devices notice the new epoch on their next pull (their records no longer match their epoch), fetch the envelope and unwrap it with the passphrase. A device that cannot (a revoked one) stays on the old epoch and receives nothing it can read.

The server rejects a push whose epoch is not the current one with `409 stale_epoch`.

### 6.5 What the user is told, in the UI, in these words or close

- Davish **cannot recover your data** if you lose both the passphrase and the recovery key.
- The server cannot read your servers. It sees that you have an account, how many devices and records, and when you sync.
- Passwords, key passphrases and private keys are not synced.

### 6.6 Endpoints

| | |
|---|---|
| `GET /v1/keys` | Both envelopes, their versions and the current epoch. |
| `PUT /v1/keys` | Replace envelopes. Body carries `expected_version`; a mismatch is `409`. A change of epoch is accepted only together with the re-encrypted records (6.4). |

## 7. Devices

`devices(id, user_id, name, os, public_key?, last_seen, revoked_at)`. Name, OS and last seen are plaintext: the user needs them to tell devices apart.

- `GET /v1/devices` lists them.
- `DELETE /v1/devices/:id` revokes: tokens are deleted at once, and the client that asked is offered the re-key of 6.4.
- A device can revoke itself (sign out).
- Last-seen is updated at most once a minute, and no IP address is stored with it.

## 8. Sync protocol

### 8.1 Records on the server

```
records(id uuid, user_id, version bigint, epoch int, ciphertext bytea, nonce bytea,
        deleted bool, seq bigint, updated_at timestamptz)
record_versions(record_id, version, ciphertext, nonce, epoch, created_at)   -- history
```

- `id` is a client-made UUID; ids already used by the app (16 hex characters) map to UUIDs by a fixed, documented rule, so a server that exists before sync keeps its identity.
- `version` is per record and assigned **only by the server**: it is the previous version plus one.
- `seq` is a per-user, strictly increasing number assigned at every write. It is the pull cursor.
- `deleted` is plaintext because the server must purge tombstones. A tombstone keeps its row and carries a sealed plaintext like any record.

### 8.2 Pull

`GET /v1/sync/pull?since=<cursor>&limit=<n>` returns `{records: [...], cursor, more}` ordered by `seq`. `cursor` is opaque to clients. Limit default 200, maximum 500. `since` absent means from the start.

A cursor older than the tombstone retention window (90 days) answers `410 cursor_expired`; the client then does a **full resync that merges and never blind-deletes** (a record missing from the full list is only deleted locally if a tombstone says so).

### 8.3 Push

`POST /v1/sync/push`

```
{ op_id: "<uuid>", records: [ { id, base_version, epoch, ciphertext, nonce, deleted } ] }
```

- `base_version` is the version the client edited from (0 for a new record).
- Per record the server answers `{id, status: "ok", version, seq}` or `{id, status: "conflict", version}`. A record is applied or refused on its own; one conflict does not fail the batch.
- Conflict = `base_version` is not the server's current version. The server keeps nothing from a conflicting push.
- `op_id` makes a retry safe: the same `op_id` replays the stored answer instead of applying twice.
- Limits: 100 records and 4 MiB per push, 128 KiB per record ciphertext. Over the limit is `413`.

### 8.4 Conflicts

Sync is per record, with **last writer wins** decided by the client, and nothing is silently lost:

1. A push conflicts; the client pulls.
2. The client compares the two plaintexts' `updatedAt`; **the later wins, ties go to the larger `deviceId`**. The loser is not dropped: the server already keeps every accepted version in `record_versions`, and the client keeps its own losing copy in a local history.
3. The winner is pushed with the new `base_version`.
4. History is kept for 30 days and at most 20 versions per record; the user can restore one (`GET /v1/records/:id/history`, returned sealed as everything else).

Clock skew: a client clamps `updatedAt` to at most five minutes ahead of the server time it last saw, so a wrong clock cannot make a record win forever. Open question 3: replace this with a hybrid logical clock.

A **deleted** record against an edit: the later `updatedAt` wins as for any pair, so an edit after a delete brings the record back.

### 8.5 The first sync

Local records are pushed with `base_version: 0`. If the account already has records (a second device, or a re-install), the first step is a full pull and a **merge by record id** under 8.4. Two servers created independently on two computers have two ids and so stay two records; this is deliberate and the UI offers to merge duplicates by host, user and port, which the user confirms.

### 8.6 Client behaviour

- The sync goroutine writes nothing to the interface thread. Local writes mark a record dirty; a push follows after a short debounce (about 5 seconds); a pull follows at start, on focus and every few minutes.
- Errors back off exponentially up to 15 minutes. Offline is not an error the user is shown; a persistent failure shows a quiet status in the menu.
- Sync is **off by default** and a beta switch in Settings. Turning it off stops all traffic and keeps local data; signing out removes the tokens.
- **Show what will be sent.** A screen lists the ciphertext batch (ids, sizes, versions) so the user can verify that nothing readable is there.

## 9. What a synced record may do

These rules are the security contract of the client (roadmap section 8) and are tested.

1. **No secrets sync.** Passwords, key passphrases, private keys and `ProxyTrust` are never records.
2. **Host key fingerprints are local.** A changed host key is always a red warning. Sync data is never evidence that a key is right.
3. **A synced command never runs by itself.** A saved command that arrives by sync is shown and run only when the user presses run.
4. **A proxy command that arrives is unconfirmed** (ADR 0031), exactly as from an import: the user confirms it the first time they connect.
5. **A setting that guards the app does not sync** (the lock, the sudo prompt, updates). Only the allowlist in `internal/portable` travels, and a record naming another key is ignored.
6. **Every record is validated again** before it reaches the store, with the validation the same as Save and import apply, plus the id rule of `store.ValidID`.
7. **Sizes are bounded** before parsing, and a malicious server cannot make the client allocate without limit.
8. **A record that fails to decrypt is skipped with a warning**, never written over local data.

## 10. Account deletion and export

- `DELETE /v1/account` deletes the user, devices, tokens, keys, records and history in one transaction, after a fresh login and a typed confirmation. Backups age out within 35 days; this is stated in the privacy policy.
- A user can always leave with their data: **Export** (`.davish`) works with no account and with sync off.

## 11. What the server sees

| The server stores | Visible to the server |
|---|---|
| email, login password hash, verification state | yes |
| devices: name, OS, last seen, revoked | yes |
| key envelopes | opaque blobs |
| records | id, size, version, epoch, deleted, timestamps; **never** the type or any field |
| record history | same as records |
| logs | request line, status and latency; **never** bodies, tokens, passwords or full IP addresses (truncated for rate limits, kept 24 hours) |

Record **count and sizes** reveal roughly how many servers a user has. Padding ciphertext to size buckets (1, 2, 4, 8, … KiB) is cheap and is adopted in v1.

## 12. API summary (v1)

```
GET    /v1/health
GET    /v1/version                      min_client, current_api
POST   /v1/auth/register | login | logout | refresh | verify-email | forgot-password
POST   /v1/auth/device/code | /v1/auth/device/token
GET    /v1/auth/oauth/github            (later: sign in with GitHub)
GET    /v1/account       DELETE /v1/account
GET    /v1/devices       DELETE /v1/devices/:id       POST /v1/devices/pair (v1.1)
GET    /v1/keys          PUT /v1/keys
GET    /v1/sync/pull     POST /v1/sync/push
GET    /v1/records/:id/history
```

- JSON bodies, UTF-8. Binary fields are base64url without padding.
- Errors: `{"error": {"code": "stale_epoch", "message": "…"}}` with a stable `code`; the client maps codes to its own translated text and never shows server text.
- Versioning: the path carries `v1`. The server supports the previous API version for at least one app release, and `GET /v1/version` tells a client the oldest app version it still serves, so an old app is asked to update rather than failing in odd ways.
- The sync URL defaults to `https://api.davish.app`, overridable at build (`-ldflags`) and by `DAVISH_SYNC_URL`; a "Custom sync server" setting for self-hosting comes later. The app updates itself through GitHub Releases and **never through this API**.

## 13. Threat model

| Threat | Result |
|---|---|
| Server database is read | Email, device names and timing leak. Records and envelopes are opaque. A leaked passphrase envelope is open to an offline guess of the passphrase, limited by Argon2id; the recovery key resists guessing. |
| Server is written to | Records cannot be altered (AEAD). A record swapped for another id, version, epoch or user fails to authenticate. The server can **withhold** or **roll back** records; rollback to an older version is visible as a lower version and is logged by the client. Deleting everything is detectable by the user. |
| Server serves malicious data | Sizes bounded, JSON validated, store validation applied, no record runs anything (section 9). |
| Account password stolen | The attacker can sign in and download blobs but cannot decrypt without the passphrase or the recovery key. They can delete data and lock the user out of the account; history and the user's other devices retain copies. |
| Passphrase stolen without the account | Useless without the blobs, which need a login. |
| Both stolen | Full access. This is why a new device is announced on all others and appears in the Devices list. |
| Device stolen | Revoke it and re-key (6.4). It keeps what it already had (5.4). |
| Brute force on login | Per-account and per-IP limits, growing delay, no account enumeration. |
| Compromise of `davish-api` itself | Attacker with server code execution can serve malicious blobs (rejected as above), steal tokens (revoke all, notify, force sign-in) and read logs (they hold no secrets). A page **"If davish-api is compromised"** lists what Davish does and what users do. |
| Malicious update channel | Out of scope here: updates are signed and separate (ADR 0009). |

Limits stated plainly: a hostile server **can** deny service, withhold or roll back records and see timing and sizes. It cannot read or forge content.

## 14. Test plan

- **Vectors**: fixed passphrase, salt, nonce and record produce fixed ciphertext, checked in both the client and the server's own tests.
- **Negative**: wrong passphrase, tampered header, tampered ciphertext, swapped record id, swapped version, swapped epoch, other user's envelope, over-large parameters. Each fails with the same error and writes nothing.
- **Conflict**: two clients editing one record offline; delete against edit; a stale epoch; an expired cursor; a retried push with the same `op_id`.
- **Mock server** in the client repo first, so the client work does not wait for the backend.
- **Property**: any push order of the same set of edits converges to the same final records on two clients.
- **Security contract** (section 9): a record that carries `ProxyTrust`, a command, a setting outside the allowlist or an invalid id is rejected or neutralised.

## 15. Open questions

1. **OPAQUE** for the login password (4.1), or plain Argon2id over TLS for v1.
2. **PAKE library** for the 6-digit pairing code (6.2): which, and accept the dependency, or ship only the QR path first.
3. **Hybrid logical clock** instead of clamped client time (8.4).
4. **Who reviews** the cryptography and the auth module before the first public beta (roadmap phase 9).
5. **Quotas** for a free account (records, bytes, devices) and what Pro adds.
6. **Email provider** (Resend or SES) and its data-processing terms.
7. **Padding buckets** (section 11): confirm the sizes and that the cost in bandwidth is acceptable.
8. **Retention**: confirm 90 days of tombstones, 30 days and 20 versions of history.
9. **One export, not two**: merge ADR 0027 (M55) into the `.davish` format of ADR 0041, or keep the unencrypted per-part export as a separate feature, and decide which record types the file carries.
