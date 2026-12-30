#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
runner=${BASHY_BIN:-bashy}
chmod +x "$here/selling-guide.bsh"
guide=$("$runner" --bashsharp "$here/selling-guide.bsh" --skill)
"$runner" commands add selling-guide --force \
  --set "exec.0=$runner" --set exec.1=--bashsharp --set "exec.2=$here/selling-guide.bsh" \
  --set synopsis='Guide a person with no coding skill through a garage sale, step by step' \
  --set "long=$guide" --set group=platform \
  --set effects.0=read --set effects.1=write --set effects.2=exec
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
printf '%s\n' "$guide" > "$tmp/SKILL.md"
"$runner" skill add "$tmp" --force
echo 'Registered the selling-guide command and skill.'
