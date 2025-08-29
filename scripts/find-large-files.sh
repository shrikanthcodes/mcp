#!/usr/bin/env bash
set -euo pipefail

# List largest files in working tree (excluding .git), default top 50 over 10MB
THRESH_MB=${1:-10}
LIMIT=${2:-50}

find . -type f -not -path './.git/*' \
  -exec sh -c 'for p do s=$(wc -c <"$p"); printf "%s\t%s\n" "$s" "$p"; done' _ {} + \
  | awk -v min=$THRESH_MB '($1/1048576) >= min { printf "%7.1f MB\t%s\n", $1/1048576, $2 }' \
  | sort -n | tail -n "$LIMIT"

