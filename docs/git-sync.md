# Git Sync Setup

`kb sync` can stage, commit, rebase, and push the files managed by `kb`, but it assumes your vault repository has already been connected to a personal remote once.

## What `kb sync` manages

`kb` only syncs files under:

- `raw/`
- `wiki/`
- `outputs/`
- `assets/`

It does not stage unrelated personal notes that live elsewhere in the same repository.

## One-time setup

Inside the repository that contains your vault, run:

```bash
git -C <vault-path> remote add origin <your-repo-url>
git -C <vault-path> push -u origin main
```

If the remote already exists, skip the first command.

## What the TUI checks

The dashboard and Settings screen warn when sync is not fully ready yet. `kb` currently checks:

- the vault is inside a Git repository
- the configured remote exists
- the current branch has an upstream configured

Once those are in place, `kb sync` can be used as the normal workflow.
