# Repository Size Cleanup Guide

This repo currently contains large, generated, or binary artifacts (DB engine files, compiled binaries, etc.). Use this guide to clean the working tree and, optionally, rewrite history to reduce the Git repo size.

## 1) Ignore and remove heavy artifacts from the working tree

- Ensure `.gitignore` excludes these paths (already added):
  - `benchmarks/data/`, `*.ibd`, `*.ldf`, `*.mdf`, `*.ndf`, `*.sqlite*`
  - `mcpdb/bin/`, logs, and common binary outputs

- Remove tracked copies from the index (preserve files on disk):

```bash
# Remove from the index only (keeps files in your working directory)
git rm -r --cached benchmarks/data mcpdb/bin || true

# If more are still tracked, use the helper to discover them
bash scripts/find-large-files.sh 10 100
```

- Commit the removals and the new `.gitignore`:

```bash
git add .gitignore
git commit -m "chore: ignore heavy artifacts and untrack generated data"
```

## 2) (Optional) Set up Git LFS for future large files

```bash
# Install Git LFS (choose your platform)
# macOS: brew install git-lfs
# Ubuntu: sudo apt-get install git-lfs
# Windows (scoop): scoop install git-lfs

git lfs install
# Patterns pre-populated in .gitattributes; adjust as needed
# Example: track benchmark datasets if they must live in the repo
# git lfs track "benchmarks/data/**"

git add .gitattributes
git commit -m "chore: configure LFS for large artifacts"
```

## 3) (Optional) Rewrite history to actually shrink the repo

If large files have already been committed, removing them from HEAD doesn’t shrink Git history. Choose one of the following to rewrite history:

### Option A: git filter-repo (recommended)

```bash
# Install (macOS): brew install git-filter-repo
# Or: pipx install git-filter-repo

# Remove paths from entire history
git filter-repo \
  --path benchmarks/data --path-glob "*.ibd" \
  --path-glob "*.ldf" --path-glob "*.mdf" --path-glob "*.ndf" \
  --path mcpdb/bin --invert-paths

# Prune and repack
git reflog expire --expire=now --all
git gc --prune=now --aggressive

# Force push to update remote (coordinate with collaborators!)
git push --force --prune origin HEAD
```

### Option B: BFG Repo-Cleaner

```bash
# Download bfg-x.y.z.jar from https://rtyley.github.io/bfg-repo-cleaner/

java -jar bfg.jar --delete-folders benchm\* --delete-files "*.ibd,*.ldf,*.mdf,*.ndf" \
  --delete-folders mcpdb/bin

# Follow with a prune/gc and force push (as above)
```

## 4) Verify size reductions

```bash
# Largest working tree files
bash scripts/find-large-files.sh 10 50

# Largest Git blobs
bash scripts/find-large-git-objects.sh

# Git object stats
git count-objects -vH
```

## 5) Keep data out of Git

- Prefer ephemeral volumes for DB engines and benchmarks.
- Commit only seed SQL/CSV and tooling to regenerate datasets.
- Keep compiled binaries out of Git; rely on CI artifacts or release pipelines.

