# git-relay
A server used to automatically sync a local git repository with a remote. Provides a frontend for monitoring and status. Useful for use-cases where simple sync is required with no complex branching or PRs.

## How it works

git-relay works in the repository you point it at, on two schedules set by two dials (see Running it). Every pull interval it does steps 1 and 2; every commit/push interval it does step 3:

1. `git fetch origin`.
2. If `origin/main` is ahead of `main`, `git pull`, and emits a **pull** event.
3. If the working tree is dirty (`git status --porcelain`), `git add -A`, commits as `Auto-commit: <timestamp>`, `git push`, and emits a **push** event.
4. A failed step emits an **error** event (once per distinct error) and is shown on the page.

It assumes one branch named `main` with an `origin` remote and working git credentials (SSH keys or a credential helper) for the user running it. There is no conflict handling: if a pull or push fails, it reports the error and tries again next poll.

## Running it

Which repository to relay: `--repo <path>`, the first argument, or `$GIT_RELAY_REPO`. A configured path that is not a valid repository is ignored (logged, not shown as an error). A repository chosen on the page is remembered in a state file (`--state-file`, `$GIT_RELAY_STATE`, default `~/.config/git-relay/state.json`) and used at the next start when no valid explicit repository is given. With no repository it still starts, and you choose one on the page (a path box and **Use repository**); it starts relaying as soon as the path is accepted. The same box changes the repository later.

Two dials set how often it works, each 1 to 86400 seconds, default 15: the **pull interval** (fetch and pull) and the **commit/push interval** (commit and push local changes). Set them with `--pull-seconds` / `--push-seconds`, `$GIT_RELAY_PULL_SECONDS` / `$GIT_RELAY_PUSH_SECONDS`, or on the page (**Set intervals**; applied to the running monitor within a second). Values set on the page are saved in the state file and win over the flags and environment at the next start. A push can be rejected when the remote is ahead and a pull has not run yet; the error is reported and the push succeeds after the next pull.

The UI is served on `--port` (or `$GIT_RELAY_PORT`, default 8080), with relative URLs only, so it works at any base path.

```sh
make build && GIT_RELAY_REPO=/path/to/repo GIT_RELAY_PORT=8095 ./git-relay
# or: make run
```

Open `http://localhost:8095/`.

Docker: `docker run -p 8080:8080 -v /path/to/repo:/repo -v ~/.ssh:/root/.ssh git-relay`.

## As a UFA managed application

git-relay is a managed application of the United Federation of Agents (see AI-evo1-spiral `docs/ManagedApplications.md`). It knows nothing of UFA: it is no longer a plug-in, has no `representable` hello, and exposes no UI manifest. Its UI is an ordinary web page on its own port.

What a local-representative (LR) needs to manage it lives in the companion repo [git-relay-ufa-management](https://github.com/je-sidestuff/git-relay-ufa-management): the nature (`web-ui`), the port to open, and the launch environment (`GIT_RELAY_REPO`, `GIT_RELAY_PORT`). Register that repo's clone in LR (**managed app**); LR clones this repo beside it, builds it with `make build` and launches it with `make run`.
