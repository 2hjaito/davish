# Davish sync specification

**Status: draft 3.3, for review.** Draft 3 settles the questions the client needs before code (record ids, record contents, deletions that arrive by sync) and hardens the keys against a leaked database and a stolen account: a Secret Key mixed into the passphrase (5.1), pinned keys with a proof for every re-key (5.7) and optional two-step verification (4.8). Nothing in this document is implemented except what section 3 marks as shipped. The client (`2hjaito/davish`) and the server (`daeviz/davish-api`) both follow this file; a change to the wire format or the cryptography changes it first.

## 1. Goals and non-goals

Goals

- **Local-first.** The app always reads and writes its own files. Sync runs in the background and never blocks the interface. Without an account the app is complete and nothing leaves the computer.
- **End-to-end encrypted.** The server stores blobs it cannot read and cannot alter without the client noticing.
- **Per-record sync.** Servers, settings and so on sync one record at a time, never whole files.
- **A small server.** No server-side business logic that needs plaintext.

Requirements set by the maintainer (2026-12-08), which every section must meet:

- **A stolen account never exposes keys or servers.** Someone who takes over the account, the e-mail or the server's database cannot read servers, settings or saved commands, cannot obtain a private key, password or key passphrase (they never leave the computer), and cannot make a device encrypt under a key they chose.
- **Optional, and without cost when unused.** Not signing in changes nothing: no request goes to the sync API, no keychain entry of sync is read.
- **Linking an existing account works like an operating system's account pane**: Settings → Account → Sign in, confirmed in the browser where the person is already signed in to davish.app.
- **Never slower.** Signing in, unlocking and syncing never block the interface or lengthen the start of the app.
- **Slow and sure.** Each part ships alone, tested against a real `davish-api`, and the cryptography and auth are reviewed by someone outside the project before a public beta.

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
| **Secret Key** | 128 random bits made on the first device and kept in each device's keychain. It is mixed with the passphrase (5.1), so a copy of the server's database cannot be used to guess the passphrase. Never sent to the server. |
| **Recovery key** | A second way to unwrap the VK, shown once when sync is turned on. |
| **Emergency Kit** | The page shown once when sync is turned on, holding the Secret Key and the recovery key, to print or save and keep offline. |
| **K_id** | 32 random bytes kept next to the VK in the envelopes; it makes record ids (5.5). |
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
| `activity` | yes | One per device: the last 10 servers it connected to, for the device list. Store ids, no names or addresses. Written only by that device; takes no part in merging, deletions or history. |
| `layout` | later | Per-server desktop: icons, widgets, windows. |
| `note` | later | Free text per server. |

Whatever is added later follows the rule of ADR 0027: **an allowlist, never a blocklist**. A new field or key does not sync until someone classifies it, and a test lists every key the code writes and requires each one to be marked "syncs" or "does not sync". The `trusted` hash of a desktop script icon (ADR 0013) **never** syncs, so a script that arrives by sync asks again before its first run.

**Overlap to settle.** ADR 0027 (milestone M55, not implemented) proposes a separate, unencrypted settings export with parts for appearance, saved commands, per-server desktops and servers. The `.davish` export of ADR 0041 is encrypted and carries servers and the settings allowlist. They describe the same job for different scopes; they should become one file and one set of rules. Open question 9.

### 3.2 From local to an account, and back

A person who already uses Davish has servers, settings and saved commands on this computer and **no account**. That is not a second kind of account; it is the normal state, and it must stay complete (section 1). Getting from there to a synced account must never ask the user to sign out of anything, to start over, or to lose something.

**Principles**

1. **The app stays open and usable.** Linking runs from **Settings → Account** (and from a card on the welcome page); the browser step of 4.3 happens beside the app, which keeps working. Canceling at any step changes nothing.
2. **Nothing is written before the user has seen it.** The link ends in the same kind of preview as the `.davish` import: counts and names of what will be uploaded, added here, updated and left alone, with a "Show what will be sent" view (8.6).
3. **Nothing is deleted.** Linking never removes a local server, setting or saved command, and there is **no option to replace this computer's data with the account's**. Where both sides hold the same record, the normal rule of 8.4 applies (the later edit wins and the other copy goes to history).
4. **A backup comes first.** Before the first write to local data the client copies `servers.json` and `settings.json` to `*.bak-<time>` (the last three are kept), and Settings → Account has **Restore from backup**. A restore changes this computer only; what was already uploaded stays in the account and is merged again at the next sync.
5. **Two accounts are never mixed by accident** (see "Another account" below).

**The entry: create or link**

The Account pane offers **Create account** and **Sign in**, both opening davish.app in the browser with the device code of 4.3 (the page offers e-mail and password, GitHub and Google, see 4.6). When the browser confirms, the app learns which case it is in from the server's answer to `GET /v1/keys` and a count of the account's records:

| Account on the server | This computer | What happens |
|---|---|---|
| **new** (no key envelopes) | has data | Set the passphrase and recovery key (6.1), then upload everything. Nothing local changes. |
| **new** | empty | Set the passphrase and recovery key; nothing to upload. |
| **has data** | empty | Ask for the passphrase and Secret Key (6.2), pull everything. |
| **has data** | has data | Ask for the passphrase and Secret Key, pull, and **show the merge preview** below. |

Setting the passphrase (the first two rows) also makes the Secret Key and shows the Emergency Kit (6.1).

**The merge preview** (both sides have data) lists, by record id:

- *Only on this computer*: will be uploaded.
- *Only in the account*: will be added here.
- *On both, identical*: nothing to do.
- *On both, different*: the later edit wins; the other copy goes to history. Each line says which side is newer.
- *Probably the same server under two ids* (same host, user and port, different ids, typical when two computers each added the same server): the user chooses per pair **Join them** or **Keep both**. Nothing is joined without that answer.

The only choices are **Merge** and **Not now** (keep this computer unlinked; nothing changes). There is deliberately no "use the account's data and drop mine".

**Joining two ids.** The surviving id is the account's, since other computers know it. The client first **copies** every local thing keyed by the old id to the new one: the keychain entries (saved password and key passphrase), per-server settings such as `logs:<id>`, the desktop layout, and jump-host references in other servers. It deletes the old entries only after every copy succeeded. A failure at any step leaves both ids in place and reports it.

**Order of operations, so a crash is safe.** The link is a short saga, persisted step by step in a local `link_state` file and resumable:

1. keys (set up or unwrap), 2. pull, 3. preview and confirmation, 4. backup, 5. write the merged result locally, 6. push what is only here (with an `op_id`, so a retry is harmless), 7. mark the device linked and store the account id.

Until step 5 the only change on this computer is the backup. After a crash, the next start offers to continue or to cancel.

How the client keeps that promise (draft 3.3, `internal/sync/link`):

- **Every run works the plan out again.** A first run and a run after a crash both pull the whole account, read the local files as they are now and do what is still missing; a step that already happened is found done (an account record already written here is "identical"). Only what cannot be worked out again is stored in `link_state`: the pairs chosen to join, the fingerprint of the preview the person confirmed, the step reached, and a sealed batch that may have reached the server. Before step 5, a run whose outcome differs from the confirmed fingerprint writes nothing and goes back to the preview. From step 5 on, the person's Merge stands: a record another device added meanwhile is merged by the same rules, and is written here before the link is marked done, so the stored cursor never claims a record this computer does not have.
- **A batch is stored before it is sent**, with its `op_id`, and sent again byte for byte after a crash or a lost answer, so the server replays its first answer (8.3).
- **Writes are whole files.** settings.json is changed in one write per step, servers.json in one, so a crash leaves each as it was before or after a step, never between.
- **Joining** copies the saved passwords to the account's id first (never over a different one: a pair whose copy fails, or meets another password, stays two servers and the result names it). Then settings.json gets a copy of everything kept for the old id under the new id: keys with the id as a `:` part (`logs:<id>`), object fields named by the id or starting with `<id>:` (per-server maps, `<id>:<folder>` histories), and strings equal to the id (a saved command's `serverID`, a jump host). Then servers.json loses the old id, and only then its passwords and its entries in settings.json; that last clean-up runs the copy again first, whatever step a crash stopped at.
- **The backup** is three files with one stamp: `servers.json.bak-<stamp>`, `settings.json.bak-<stamp>` and `link.json.bak-<stamp>`, which names the account and the joins (stamp `YYYYMMDDTHHMMSSZ`, files readable by the user only). Pruning removes the files of older stamps and nothing whose name is not exactly one of these. **Restore** lists the servers it would remove (with "has saved passwords"), add and change, and the settings keys it would change; it first copies a joined server's passwords back to its old id, then makes servers.json and settings.json the backup's. It changes nothing in the account.
- **A tombstone in the account against a local item** under the same id: linking never deletes, so the local copy is uploaded again (the preview marks it). A local item without an edit time (settings and saved commands carry none on this computer before sync) never wins a difference: the account's copy is written here and the local one stays in the backup.
- A local item that another device's checks would refuse (9) stays here and is listed as not uploaded; an account record this version cannot open or does not know is counted and left untouched.

**Another account**

The device remembers the id of the account it last synced with (`link_state.last_account`). If someone signs in as a different account, the records on this computer came from the first one, and the client **does not merge silently**: it names both accounts and asks whether to merge this computer's data into the new account (the same preview as above) or to keep this computer unlinked. This protects a shared computer from carrying one person's servers into another person's account, and protects a person who signs in with the wrong account from uploading everything into it.

**Signing out** (and **Turn off sync**) stops all traffic, deletes the tokens and the cached vault key from the keychain, and **keeps every local server, setting and saved command** as ordinary local data. v1 never removes local data when signing out; a "remove everything that came from sync from this computer" option, for a computer that is being handed over, is a later feature and would follow the rules for destructive actions (list the servers and saved passwords it removes, name them, ask once).

**Deleting the account** (section 10) is separate: it removes the account's data on the server and leaves this computer as it is.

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

### 4.6 Sign in with GitHub or Google

Both use OAuth 2.0 authorization code with PKCE, **on the website** (4.2); the app still gets its own tokens through the device flow of 4.3 and never sees a provider token. A provider only proves who someone is.

- **Identity key.** An account is linked to a provider by the provider's stable subject id (`identities(user_id, provider, subject, email, email_verified)`), never by e-mail alone.
- **Linking to an existing account** happens only when the provider reports the e-mail as **verified** and it equals the account's e-mail **and** the person proves they own the account (signs in to it, or clicks a code sent to that e-mail). Otherwise anyone who can create a provider account with someone else's e-mail could take over the Davish account. For GitHub only the primary, verified e-mail is used.
- **Scopes** are the least that give an e-mail: `read:user user:email` for GitHub, `openid email` for Google. Provider tokens are discarded right after the one request that reads the profile.
- An account made with a provider has **no login password** until the user sets one. **The passphrase is separate and still required for sync**: signing in with GitHub or Google never gives the ability to decrypt.
- Losing access to the provider account is recoverable through the verified e-mail; losing the **passphrase and recovery key** is not (6.5).
- Open question 10: whether to add other providers (Apple, Microsoft) later.

### 4.7 E-mail

E-mail is sent for verification, password reset, a new-device notice and a security notice (a refresh token reused, a password changed). Nothing else: no marketing, no tracking pixels. The sender domain needs SPF, DKIM and DMARC before the first public beta. Messages carry a one-time code or a link that expires (verification 24 hours, reset 30 minutes) and never contain a token that works without the page it opens. Sending goes through one provider behind a small interface, so Resend, SES or an SMTP relay can be swapped; a failing provider must not make registration or login fail in a way that leaks whether an e-mail exists (4.1).

### 4.8 Two-step verification

Optional, turned on by the user on davish.app. It protects the account (who may sign in, revoke devices or delete data); it never takes part in decryption, which stays with the passphrase and the Secret Key.

- **Methods.** TOTP first (RFC 6238: SHA-1, 6 digits, 30-second steps, one step of drift either way, and each step accepted only once: the server keeps the last step used). Passkeys (WebAuthn) later. The TOTP secret is stored encrypted under a server key (`TOTP_KEY`, section 16).
- **Recovery codes.** Ten single-use codes, shown once when two-step verification is turned on, stored only as keyed hashes.
- **E-mail is never a second factor** and never a way around one. A code sent by e-mail would make the mailbox the whole account, and a mail outage or an exhausted sending quota must never stop an existing user from signing in (4.7).
- **When it is asked.** At every sign-in on the website (password, GitHub or Google), and again before a sensitive action when the last check is more than five minutes old: deleting the account, revoking all devices, changing the e-mail, turning two-step verification off, making new recovery codes, replacing key envelopes outside a re-key.
- **The app never asks for it.** The device flow (4.3) is approved on the website, inside a session that already passed the check; the app's own tokens then refresh without it.
- **Lost authenticator and recovery codes.** Davish does not turn two-step verification off on request, since a support desk that can be talked into it is a hole. Local data on the person's computers is unaffected and the synced data stays encrypted. The page that turns it on says so.
- TOTP attempts count against the login limits of 4.5.

## 5. Cryptography

All primitives are from `golang.org/x/crypto` (already required by the app) or the Go standard library. The only new construction is the key hierarchy below; no primitive is invented.

### 5.1 Key hierarchy

```
passphrase ──Argon2id(salt, t, m, p)───────────────────────────► P (32 bytes)
Secret Key ──HKDF-SHA256(salt = user_id, info = "davish/secret-key/v1")──► S (32 bytes)
P ‖ S ──HKDF-SHA256(info = "davish/kek/v1")──► KEK_p ─┐
                                                      ├─ each wraps ─► VK ‖ K_id
recovery key ──HKDF-SHA256(info = "davish/recovery/v1")──► KEK_r ─┘

VK ──HKDF-SHA256(info = "davish/record/v1/" + epoch)──► K_rec   (encrypts records)
VK ──HKDF-SHA256(info = "davish/rotate/v1")───────────► K_rot   (proves a re-key, 5.7)
VK ──HKDF-SHA256(info = "davish/fingerprint/v1")──────► FP      (16 bytes, pinned, 5.7)
VK ──HKDF-SHA256(info = "davish/pair/v1")─────────────► K_pair  (reserved)
K_id: 32 random bytes made once, kept across re-keys, makes record ids (5.5)
```

- **KEK_p**: Argon2id with the parameters stored in the envelope, minimum t=3, m=64 MiB, p=4 at creation; a client refuses to open an envelope whose parameters exceed the caps in `internal/vault` (m ≤ 512 MiB, t ≤ 10, p ≤ 16).
- **Secret Key** (after 1Password's two-secret key derivation): 16 random bytes made on the first device, shown as `DK1-XXXXX-XXXXX-XXXXX-XXXXX-XXXXXX-C`: 26 characters of Crockford base32 (no I, L, O, U; reading back accepts O for 0, I and L for 1, any case, spaces and dashes) and one check character from SHA-256 of a label and the key. It is kept in the keychain of each device, never sent to the server and never derivable from anything the server holds. Because KEK_p needs both P and S, a copy of the passphrase envelope cannot be attacked offline by guessing the passphrase: the attacker would also have to guess 128 random bits. Binding `user_id` as the HKDF salt means a Secret Key from another account mixes to a different S.
- **Recovery key**: 32 random bytes, shown as 52 Crockford base32 characters in groups of 4 plus a 4-character check, **once**. High entropy, so KEK_r = HKDF-SHA256 over it, with no password hashing needed.
- **VK** never leaves a client unwrapped and is never sent to the server in any form the server can open.

### 5.2 Key envelopes

An envelope is the VK and K_id sealed with XChaCha20-Poly1305 under a KEK:

```
envelope = { kind: "passphrase" | "recovery",
             epoch,                    // the VK generation it opens
             kdf: { alg, salt, t, m, p },   // passphrase only
             nonce, wrapped,           // wrapped = AEAD(KEK, nonce, VK ‖ K_id, AAD): 64 bytes + tag
             rotation }                // epoch > 1 only, see 5.7
AAD = "davish/envelope/v2" | user_id | kind | epoch | kdf params | salt
```

Exact encoding (draft 3.1, `internal/vault/keys.go`): the AAD is the label, then each field with its length so that no two different envelopes share it, `"davish/envelope/v2" ‖ lp(user_id) ‖ lp(kind) ‖ u32(epoch) ‖ lp(alg) ‖ u32(t) ‖ u32(m) ‖ u32(p) ‖ lp(salt)`, where `lp` is a 2-byte big-endian length then the bytes and `u32` is big-endian; a recovery envelope has an empty `alg` and salt and zero costs. Fixed inputs and outputs are in `internal/vault/testdata/keys_vectors.json` for any other client.

The passphrase envelope's AAD label moves to `v2` because KEK_p now includes the Secret Key; no `v1` envelope exists in production, so nothing is migrated.

Binding `user_id`, `kind` and `epoch` as additional data stops the server from handing one user's envelope to another, or an old epoch's to a new one. `internal/vault` gains an optional `context` argument that is appended to the AAD it already authenticates; the `.davish` export passes none.

### 5.3 Records

```
ciphertext = XChaCha20-Poly1305(K_rec, nonce, plaintext, AAD)
nonce      = 24 random bytes per encryption (never reused, never derived)
AAD        = "davish/record/v1" | user_id | record_id | version | epoch
plaintext  = JSON { type, localId, data, updatedAt, deviceId, deleted }   (5.6)
```

Exact encoding (draft 3.2, `internal/sync/records`): `AAD = "davish/record/v1" ‖ lp(user_id) ‖ lp(record_id) ‖ u64(version) ‖ u32(epoch)`, with `lp` and the big-endian numbers as in 5.2. `K_rec` is that of the record's epoch (5.1). Before sealing, the plaintext JSON is padded: one `0x80` byte, then zero bytes up to the next size bucket of 1, 2, 4, … 64 KiB, and above that to the largest plaintext a record may have (128 KiB less the 16-byte tag). A padded plaintext whose length is not a bucket, or that does not end in `0x80` and zeros, is refused. Fixed inputs and outputs are in `internal/sync/records/testdata/records_vectors.json`.

- The record **type, the host name and every field are inside the plaintext**. The server sees only: an opaque id, a size, a version, an epoch, a deleted flag and timestamps (section 11).
- `version` in the AAD is the version **this ciphertext is stored under**, which the server sets to `base_version + 1` (8.3). Moving an old ciphertext to a new version, to another record id, or to another user makes it fail to open.
- `deleted` is sealed in the plaintext as well as stored in the clear (8.1), and a client refuses a record whose two flags differ, so the server cannot turn a live record into a tombstone or back.
- **Failure to decrypt, to authenticate or to validate a record skips that record** and logs a warning with the record id. It never crashes the app and never overwrites local data.

### 5.4 What cannot be fixed by cryptography

A revoked or stolen device already holds the VK and every record it downloaded. Re-keying (6.4) protects what is written **after** the revocation; it cannot un-read what the device saw. The UI says so.

### 5.5 Record ids

The server accepts only lower-case UUIDs; the app names servers with 16 hex characters, settings with their key and saved commands with the frontend's id. A record id is therefore derived, not stored:

```
mac = HMAC-SHA256(K_id, "davish/id/v1" ‖ 0x00 ‖ type ‖ 0x00 ‖ local_id)
id  = mac[0:16] with the version nibble set to 8 and the variant bits to 10 (RFC 9562 UUIDv8), as lower-case text
```

- Every device holding K_id computes the same id for the same local item, so a setting edited on two computers is one record, and a server keeps its identity when sync is turned on.
- The server cannot tell a setting from a server, and the same setting in two accounts has two unrelated ids.
- K_id survives re-keys (6.4), so ids never change. A revoked device keeps K_id; it can recognise ids of records it already knew but read nothing new.
- The plaintext carries `type` and the local id (5.6). After decrypting, the client recomputes the id and **skips the record if it does not match**.

### 5.6 What each record holds

`plaintext = { type, localId, data, updatedAt, deviceId, deleted }`, as JSON, padded to the size buckets of section 11. `updatedAt` is RFC 3339 and required; `deviceId` is the sending device's id; `deleted` is present only on a tombstone, which carries no `data`.

| type | `localId` | `data` |
|---|---|---|
| `server` | the 16-hex store id | the fields of `portable.Record`, without `version`/`updatedAt` (they are outside) and **never** `ProxyTrust`, the control socket path or the detected distribution |
| `setting` | the key | `{ key, value }`, and only keys on the allowlist of `internal/portable`. The keys are fields of the frontend's `settings` object in `settings.json`, not entries of their own |
| `snippet` | the frontend id | `{ id, name, command, serverID, tags?, alias? }`, as `Snippet` in `apps/snippets/snippets.ts`; `serverID` is `""` for a command of every server. Name at most 200 characters, command at most 16 KiB with no control characters but tab and line breaks, at most 20 tags of 40 characters, alias as the app's own rule |
| `activity` | the device's id, equal to `deviceId` | `{ servers: [{ id, distro?, at }] }`: at most 10, the latest first; `id` is the store id, `distro` the logo key, `at` when it last connected |

An unknown `type` is skipped. Unknown fields inside a known type are dropped, never stored, so a newer client cannot smuggle data through an older one. A client runs the same checks on what it sends, so it never pushes a record another device would refuse; a local item that fails them stays on that computer. Every record is validated as in section 9 before it reaches the store.

### 5.7 Pinned keys and proof of a re-key

Nothing a device has not checked for itself may become the key it encrypts with. Otherwise a stolen account or a hostile server could replace the envelopes with ones for a key it chose and read whatever is written next.

- After the first unlock a device stores the pair `(epoch, FP)` in its local sync state. This is not a secret.
- Within the pinned epoch the device keeps using the VK cached in its keychain and never takes a key from the envelopes. Whenever it does open an envelope (an unlock, a passphrase changed on another device), the payload at the pinned epoch must give the pinned FP.
- A **higher epoch** is accepted only when both hold:
  1. its envelope opens with this person's passphrase and Secret Key (or recovery key), and
  2. its `rotation` field verifies under the **old** key: `rotation = HMAC-SHA256(K_rot(old VK), "davish/rotate/v1" ‖ user_id ‖ old_epoch ‖ new_epoch ‖ FP_new)`.
- A **lower epoch** than the pinned one is a rollback and is refused.
- **On any failure** the client stops syncing, shows a red status in Settings → Account and the menu, writes nothing locally and pushes nothing. It never offers "set up sync again" as the way out, since that is exactly what an attacker would want; it tells the person to check from another of their devices.
- A device that has never been linked has no pin. It trusts the first envelopes it can open with the passphrase and Secret Key; nobody without both can make such an envelope.

Limit: a person whose device was fully compromised (its keychain read **and** the passphrase typed while watched) can be impersonated, as in 5.4.

## 6. Keys API and lifecycle

### 6.1 Turning sync on (first device)

1. The user signs in (device flow), chooses a passphrase and sees a strength hint. Davish does not enforce rules beyond a minimum length of 10 and rejects the most common passwords.
2. The client makes the VK, K_id, the Secret Key, the recovery key and both envelopes, stores the Secret Key in the keychain, pins `(1, FP)` and `PUT /v1/keys` with `epoch: 1` and `expected_version: 0`, so it can never overwrite keys that already exist.
3. The **Emergency Kit** (Secret Key and recovery key) is shown with the warning in 6.5, to print or save. Sync starts only after the user confirms they kept it.
4. The first push uploads local records (section 8.5).

### 6.2 Adding a device

Two ways, both ending with the new device holding the VK:

- **Passphrase and Secret Key.** The device signs in, `GET /v1/keys`, asks for the passphrase and the Secret Key (typed from the Emergency Kit, or shown on a signed-in device under Settings → Account after its passphrase is entered again), derives KEK_p, opens the passphrase envelope and pins the key (5.7). The new device then **appears in the Devices list of every other device** so an unexpected one is noticed.
- **Approval from an existing device** (v1.1, not required for the first release). The new device makes an ephemeral X25519 key pair and a pairing session. Key transfer must not rely on the server relaying a public key that the user only compares as a 6-digit number: an attacker controlling the relay could try about a million key pairs until the digits match. Therefore:
  - preferred: a **QR code** shown by the old device that carries a 128-bit secret, which authenticates the exchange (the relay cannot forge it);
  - the short **6-digit code** may be used only with a PAKE (CPace), where guessing is limited to one try per session.

  The old device then sends the VK, K_id and the Secret Key sealed to the new device's key. Open question 2: which CPace implementation to use (a new dependency).

### 6.3 Passphrase change

The client unwraps the VK, makes a new passphrase envelope with a new salt and the same Secret Key, and `PUT /v1/keys` with compare-and-swap on the **envelope version**. The VK and the epoch do not change; no record is rewritten.

**Secret Key lost** with no signed-in device left: the person opens the recovery envelope with the recovery key, then sets a passphrase again. The client makes a **new Secret Key** and a new Emergency Kit and replaces the passphrase envelope; the VK, K_id and epoch stay. Other devices keep working with their cached VK and ask for the new Secret Key at their next unlock.

### 6.4 Re-key (after a device is revoked, or on request)

1. Make VK′ and `epoch + 1`; keep K_id. Compute the `rotation` proof of 5.7 with the old VK and put it in both new envelopes.
2. Re-encrypt **every record** under K_rec′ and push them in one atomic batch together with the new envelopes (`PUT /v1/keys` and the pushes are one transaction on the server).
3. Other devices notice the new epoch on their next pull (their records no longer match their epoch), fetch the envelope, unwrap it with the passphrase and the Secret Key from their keychain, and check the rotation proof against their pinned key (5.7) before using VK′. A device that cannot (a revoked one) stays on the old epoch and receives nothing it can read.

The server rejects a push whose epoch is not the current one with `409 stale_epoch`.

### 6.5 What the user is told, in the UI, in these words or close

- Davish **cannot recover your data** if you lose both the passphrase and the recovery key.
- Keep the **Emergency Kit** offline. A new computer needs the passphrase **and** the Secret Key; a computer that is already signed in can show the Secret Key again after you type the passphrase.
- The server cannot read your servers. It sees that you have an account, how many devices and records, and when you sync.
- Passwords, key passphrases and private keys are not synced.

### 6.6 Endpoints

| | |
|---|---|
| `GET /v1/keys` | Both envelopes, their versions and the current epoch. |
| `PUT /v1/keys` | Replace envelopes. Body carries `expected_version`; a mismatch is `409`. A change of epoch is accepted only together with the re-encrypted records (6.4). |

## 7. Devices

`devices(id, user_id, name, os, public_key?, last_seen, revoked_at)`. Name, OS and last seen are plaintext: the user needs them to tell devices apart. `systems` is plaintext too, and empty unless the person turns it on (below).

- `GET /v1/devices` lists them.
- `DELETE /v1/devices/:id` revokes: tokens are deleted at once, and the client that asked is offered the re-key of 6.4.
- A device can revoke itself (sign out).
- **Which servers each device connected to** is shown in the app only, under each device, from the sealed `activity` records (5.6). A computer signed in and linked notes a connection locally, again for the same server only after 10 minutes, and the next cycle sends it: connecting makes no request of its own. davish.app cannot read it. The names come from the servers of the computer that shows the list, and are masked until the person asks.
- **The types of system on the website** are a separate choice, off by default: a switch under the device list lets davish.app show which types of system this device connected to (`ubuntu`, `linux`, `windows`…). The device then sends `PUT /v1/devices/current/systems` `{systems: [...]}`, sorted and once each, from its own `activity` list: no server name, address, id, count or time. The server keeps only words of its fixed list. It works without sync too: with the switch on, a computer that is signed in but not linked notes its connections as above and sends the list itself, when it changed, after a connection. The choice belongs to one sign-in on one device and does not sync; a new sign-in starts turned off. Turning it off sends an empty list at once, or at the next cycle (without sync: the next connection, window focus or start) when offline, and signing the device out clears it.
- Last-seen is updated at most once a minute, and no IP address is stored with it.

## 8. Sync protocol

### 8.1 Records on the server

```
records(id uuid, user_id, version bigint, epoch int, ciphertext bytea, nonce bytea,
        deleted bool, seq bigint, updated_at timestamptz)
record_versions(record_id, version, ciphertext, nonce, epoch, created_at)   -- history
```

- `id` is the derived UUID of 5.5, so a server that exists before sync keeps its identity.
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
- **Nothing runs when sync is not used.** With no account linked, or sync turned off, the client creates no HTTP client for the sync API, reads no keychain entry of sync and runs no timer.
- **Nothing of sync is on the start-up path.** Keychain reads and network calls start after the first window is drawn; Argon2id runs only when the user unlocks, off the interface thread, with progress. The start time with sync on, off and never used must not differ beyond measurement noise.
- **Beta switch.** Settings → Account shows a "Sync between computers" switch under the davish.app account heading, off by default. Until it is turned on, Settings asks nothing of sync, the engine does not start and no keychain entry of sync is read. A build or run with `NoAccount` or `DAVISH_NO_ACCOUNT=1` shows no switch at all.
- **No keychain** (a Linux desktop without Secret Service): tokens and the Secret Key are not stored. The person signs in and types the passphrase and Secret Key at each start; a line says why.

### 8.7 Deletions that arrive by sync

A tombstone deletes something on this computer, so it follows the project's rules for destructive actions.

- A tombstone removes only a local item whose record id this device already received from **this** account. Nothing is ever deleted because it looks the same (host, user, name).
- Deletions applied by one pull are listed by name in a notice with **Undo**. Undo restores the local copy from history and pushes it back as a new version.
- If one pull would delete **more than 3 servers, or more than 20 % of the servers** on this computer (the same for saved commands), the client applies none of them, lists them all and asks: **Delete these** or **Keep them** (keep pushes them back).
- The passwords and key passphrases a deleted server had in the keychain are kept for 30 days under its old id, so Undo brings them back; then they are removed.
- The wording never promises more than the code does (no "safe", no "nothing is lost").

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

- `DELETE /v1/account` deletes the user, devices, tokens, keys, records and history in one transaction, after a fresh login, the two-step check of 4.8 when it is on, and a typed confirmation. An e-mail tells the owner it happened. Backups age out within 35 days; this is stated in the privacy policy.
- A user can always leave with their data: **Export** (`.davish`) works with no account and with sync off.

## 11. What the server sees

| The server stores | Visible to the server |
|---|---|
| email, login password hash, verification state | yes |
| devices: name, OS, last seen, revoked | yes |
| types of system a device connected to | only when turned on for that device (section 7); otherwise nothing |
| key envelopes | opaque blobs |
| records | id, size, version, epoch, deleted, timestamps; **never** the type or any field |
| record history | same as records |
| logs | request line, status and latency; **never** bodies, tokens, passwords or full IP addresses (truncated for rate limits, kept 24 hours) |

The `activity` record of a device gets a new version in the cycle after it connects, so the server can see that a record changed at about that time; it cannot tell which record it is or which server.

Record **count and sizes** reveal roughly how many servers a user has. Padding ciphertext to size buckets (1, 2, 4, 8, … KiB) is cheap and is adopted in v1.

## 12. API summary (v1)

```
GET    /v1/health
GET    /v1/version                      min_client, current_api
POST   /v1/auth/register | login | logout | refresh | verify-email | forgot-password
POST   /v1/auth/device/code | /v1/auth/device/token
GET    /v1/auth/oauth/github | google   and their /callback (4.6)
GET    /v1/account       DELETE /v1/account       PUT /v1/account/profile (also with a device token, after the beta)
POST   /v1/account/2fa/totp | /v1/account/2fa/totp/confirm | /v1/account/2fa/recovery-codes    DELETE /v1/account/2fa
POST   /v1/auth/login/2fa                (second step of a login that answered second_factor_required)
PUT    /v1/devices/current/systems       (off by default, section 7)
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
| Server database is read | Email, device names and timing leak. Records and envelopes are opaque. A leaked passphrase envelope **cannot be attacked by guessing the passphrase**: opening it also needs the 128-bit Secret Key, which never reaches the server (5.1). The recovery envelope resists guessing. |
| Server is written to | Records cannot be altered (AEAD). A record swapped for another id, version, epoch or user fails to authenticate. The server can **withhold** or **roll back** records; rollback to an older version is visible as a lower version and is logged by the client. Deleting everything is detectable by the user. |
| Server serves malicious data | Sizes bounded, JSON validated, store validation applied, no record runs anything (section 9). |
| Account password stolen | With two-step verification on, the password alone does not sign in (4.8). Without it, the attacker can download blobs but cannot decrypt without the passphrase **and** Secret Key, or the recovery key. They can push deletions: clients apply them only under the rules of 8.7, history keeps 30 days, and the user's other devices keep their copies. |
| Keys substituted (by a stolen account or a hostile server) | A replaced envelope, a lower epoch or a new epoch without a valid rotation proof stops sync on every linked device, which writes and pushes nothing (5.7). |
| Passphrase stolen without the account | Useless without the blobs, which need a login, and without the Secret Key. |
| Account, passphrase and Secret Key all stolen | Full access. This is why a new device is announced on all others, by e-mail and in the Devices list. |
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
- **Linking** (3.2): a crash after each of the seven steps resumes or cancels with no loss; canceling at any step leaves local data and the backup untouched; **no link path ever removes a local record** (a test with local-only servers and saved passwords checks they are all still there); joining two ids copies the keychain entries before deleting the old ones and keeps both ids if a copy fails; signing in as a different account does not merge without the question; a restore from backup changes only this computer.
- **OAuth** (4.6): an unverified provider e-mail never links to an existing account; the same e-mail with a different provider subject needs proof of the account first.
- **Secret Key** (5.1): an envelope opens only with both the passphrase and the Secret Key; a wrong Secret Key fails with the same error as a wrong passphrase; a Secret Key of another account fails.
- **Pinned keys** (5.7): a substituted envelope, a lower epoch, a new epoch with no rotation proof or a wrong one each stop sync with nothing written and nothing pushed; a correct re-key is accepted on every other device.
- **Record ids** (5.5): fixed vectors; the same local id under two types gives two ids; another K_id gives other ids; a record whose recomputed id differs is skipped.
- **Deletions** (8.7): a tree of local servers, saved passwords and saved commands where only some are tombstoned keeps every other item; the thresholds stop and ask; Undo restores the keychain entries; nothing is deleted by a host match.
- **Not used means not running** (8.6): with sync off or never linked, a test transport that fails on any request sees none, and no keychain entry of sync is read; the start time is measured with sync on, off and never used.
- **Two-step verification** (4.8): a TOTP code is accepted once; codes outside the window fail; a recovery code works once; no path lets an e-mail stand in for the second step; sign-in of an existing account works while the mail provider fails.
- **Security contract** (section 9): a record that carries `ProxyTrust`, a command, a setting outside the allowlist or an invalid id is rejected or neutralised.

## 15. Open questions

1. **OPAQUE** for the login password (4.1), or plain Argon2id over TLS for v1. Less pressing in draft 3: the login password never decrypts, and two-step verification covers a stolen password.
2. ~~PAKE library for the 6-digit pairing code~~ **Settled (draft 3):** v1 adds devices with the passphrase and Secret Key or the recovery key; the QR path comes in v1.1; the 6-digit code waits for a CPace implementation and its own ADR.
3. **Hybrid logical clock** instead of clamped client time (8.4).
4. **Who reviews** the cryptography and the auth module before the first public beta (roadmap phase 9). Settled that someone outside the project must; who is open.
5. **Quotas** for a free account (records, bytes, devices) and what Pro adds.
6. **Email provider** (Resend or SES) and its data-processing terms.
7. **Padding buckets** (section 11): confirm the sizes and that the cost in bandwidth is acceptable.
8. **Retention**: confirm 90 days of tombstones, 30 days and 20 versions of history.
9. **One export, not two**: merge ADR 0027 (M55) into the `.davish` format of ADR 0041, or keep the unencrypted per-part export as a separate feature. Settled that it does not block the client: sync uses the allowlist of `.davish`; the merge is decided after the beta.
10. **More OAuth providers** (Apple, Microsoft) than GitHub and Google, and whether the first beta needs both.
11. **Remove synced data on sign-out** for a computer that is being handed over (3.2): in v1 or later.
12. **Prompting to link**: whether the welcome page card is enough, or the app should also suggest linking after the user has added some number of servers.

## 16. Server configuration

What `davish-api` needs from its environment; the repository ships a `.env.example` with these names and no values. Secrets come from environment variables or a secret manager and are never committed. **Staging and production use separate values everywhere**, including separate OAuth applications, so a test can never touch production data.

| Variable | Purpose |
|---|---|
| `DATABASE_URL` | PostgreSQL connection. |
| `PUBLIC_URL`, `WEB_URL` | The API's and the website's public origins; used for redirect URIs, cookies and links in e-mail. |
| `SESSION_SECRET`, `TOKEN_PEPPER` | Keys for session cookies and for hashing tokens at rest. Rotatable. |
| `MAIL_PROVIDER`, `MAIL_API_KEY`, `MAIL_FROM` | The e-mail provider (4.7) and the sender address. |
| `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET` | The GitHub OAuth application; its callback is `${PUBLIC_URL}/v1/auth/oauth/github/callback`. |
| `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | The Google OAuth client; callback `${PUBLIC_URL}/v1/auth/oauth/google/callback`. |
| `RATE_LIMIT_*` | The limits of 4.5, so they can change without a release. |
| `TOTP_KEY` | Encrypts TOTP secrets at rest (4.8). Rotatable. |
| `LOG_LEVEL` | Logging never records bodies, tokens or passwords (section 11). |

Each provider is optional at start-up: with no GitHub or Google variables set, those buttons are not offered, so a developer can run the server with only a database and a mail sink (a local mailbox that writes to the log).
