# Git Sync Setup

`kb sync` can stage, commit, rebase, and push the files managed by `kb`, but only when the vault lives inside a Git repository. That repository can be either:

- a parent repository that already contains the vault
- a repository initialised directly inside the vault

## What `kb sync` manages

`kb` only syncs files under:

- `wiki/`
- `outputs/`
- `assets/`

It does not stage unrelated personal notes that live elsewhere in the same repository.

## One-time setup

If no repository exists yet, create one first:

```bash
git -C <vault-path> init
```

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
