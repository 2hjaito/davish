# Contributing to Davish

Thanks for wanting to help. Bug reports, ideas and pull requests are welcome.

## Before you open a pull request

1. **Sign the CLA.** Davish is licensed under the GPL-3.0, and the maintainer may also offer it under other terms. The [Contributor License Agreement](CLA.md) lets your work be part of both. The CLA check on your first pull request explains how to sign; it takes one comment.
2. **Open an issue first** for anything bigger than a small fix, so we agree on the approach before you write it.
3. **Keep to the project rules:**
   - Nothing is installed on the server; everything goes over SSH and SFTP.
   - Every shell argument is quoted with `internal/shellx`; never build a command with string formatting.
   - Anything destructive (deleting, stopping, overwriting) shows the exact command in a confirmation dialog first.
   - No password, passphrase, key or token in logs, config files, tests or error messages.
   - The Wails bindings in `internal/app` stay thin; logic lives in the other `internal/*` packages.
   - New dependencies need a reason in the pull request.

## Working on the code

```bash
wails dev            # run the app with hot reload
make check           # go vet, golangci-lint, go test, svelte-check, eslint, vitest
make sshd-up         # the throwaway test server (Docker)
make test-integration
```

Never point tests or scripts at a real server; use the test sshd in `test/sshd/`.

To run a second, separate copy of Davish on the same computer, for example to try sync between two "computers", set `DAVISH_PROFILE` to a short name (lowercase letters, digits, dashes). That copy keeps its own config folder, logs and keychain entries, and its window title shows the name. Build once with `wails build`, then start it beside the one `wails dev` runs:

```bash
DAVISH_PROFILE=b ./build/bin/Davish.app/Contents/MacOS/Davish   # macOS
DAVISH_PROFILE=b ./build/bin/Davish                             # Linux
```

On Windows, set the variable and run `build\bin\Davish.exe`.

Commits follow Conventional Commits (`feat(git): add the Git app`), in English. Text shown in the UI goes in every language file in `frontend/src/lib/i18n/`.

CI also checks the size of the built JS. Run `npm run build && npm run budget` in `frontend/` with Node 26 before you push, and do not raise the limits in `bundle-budget.mjs` yourself: if you need the room, put the measured numbers in the pull request and the maintainer decides.

If you use an AI coding assistant, `CLAUDE.md` holds the rules it should follow. Keep your own notes for it in `CLAUDE.local.md`, which git ignores; if you already have an untracked `CLAUDE.md` in the repo, rename it to that before you pull.

## Security issues

Do not open a public issue for a vulnerability. Email the maintainer at the address on the GitHub profile instead.
