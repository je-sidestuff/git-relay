# git-relay
A server used to automatically sync a local git repository with a remote. Provides a frontend for monitoring and status. Useful for use-cases where simple sync is required with no complex branching or PRs.

## How it works

Every 15 seconds git-relay, in the repository you point it at:

1. `git fetch origin`.
2. If `origin/main` is ahead of `main`, `git pull`, and emits a **pull** event.
3. If the working tree is dirty (`git status --porcelain`), `git add -A`, commits as `Auto-commit: <timestamp>`, `git push`, and emits a **push** event.
4. A failed step emits an **error** event (once per distinct error) and is shown on the page.

It assumes one branch named `main` with an `origin` remote and working git credentials (SSH keys or a credential helper) for the user running it. There is no conflict handling: if a pull or push fails, it reports the error and tries again next poll.

## Running it as a UFA plug-in

git-relay is an external plug-in for the United Federation of Agents (see AI-evo1-spiral `docs/PluginSubApps.md`), like TimeToMAAS or HyenaExternalUfaPlugin. It says hello to local-representative (LR) over `representable` (vendored in `third_party/representable`), serves `/ui-manifest.json` and an icon, and shows up as a **Git Relay** tab. Its page is sandboxed (no cookies, storage or host access), uses relative URLs only, and is served with its state, falling back to reloading itself when no WebSocket can be made.

Which repository to relay: `--repo <path>`, the first argument, or `$GIT_RELAY_REPO`. When LR launches the plug-in it passes only `--lr-host`, `--lr-port`, `--port`, `--name` and `--dev-mode`, so set `GIT_RELAY_REPO` in the environment LR runs in. With no repository it still starts, and you choose one on the page (a path box and **Use repository**); it starts relaying as soon as the path is accepted. The same box changes the repository later.

Through LR's system tab:

1. Check the repo out beside the watched AI-evo1-spiral checkout, as `../git-relay`.
2. Press **plugin dev repo** with `../git-relay` in the path box (app id `git-relay`). This approves the app id on this host.
3. LR runs `make deploy-dev-binaries DEV_PLUGIN_BIN=...` when a commit tagged `[condocv2-xxxx]` or `[ufabuild]` is pulled in, or when you press **build**. Then press **launch**.
4. Open the **Git Relay** tab (`/apps/git-relay/`).

By hand: `make build && ./git-relay --lr-port 8082 --port 8095 --repo /path/to/repo`, then approve `git-relay` in LR's plugins tab.

Standalone, without LR: `./git-relay --lr-port "" --repo /path/to/repo` and open `http://localhost:8080/`. The Docker image defaults to this (`docker run -p 8080:8080 -v /path/to/repo:/repo -v ~/.ssh:/root/.ssh git-relay`).

Flags: `--port` (8080), `--name` (git-relay), `--lr-host` (localhost), `--lr-port` (8082, `""` for standalone), `--dev-mode`, `--repo`.
