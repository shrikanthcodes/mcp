#!/usr/bin/env bash
set -euo pipefail

if ! git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  echo "Not a git repository" >&2
  exit 1
fi

packs=(.git/objects/pack/*.idx)
if [ ! -e "${packs[0]}" ]; then
  echo "No pack index found. Consider running: git gc" >&2
  exit 0
fi

# Show the 20 largest blob objects in the repo history and their paths if resolvable
git verify-pack -v .git/objects/pack/*.idx \
  | awk '$2=="blob" {print $1, $3}' \
  | sort -k2 -n \
  | tail -n 20 \
  | while read -r sha size; do
      path=$(git rev-list --all --objects | awk -v sha="$sha" '$1==sha { $1=""; sub(/^ /, ""); print; exit }')
      mb=$(awk -v s="$size" 'BEGIN { printf "%.1f", s/1048576 }')
      printf "%6.1f MB\t%s\t%s\n" "$mb" "$sha" "${path:-<unknown>}"
    done

echo
echo "Tip: After removing large files, run 'git gc --prune=now --aggressive'"

