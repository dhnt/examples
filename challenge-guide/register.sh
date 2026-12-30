#!/usr/bin/env bash
# Register `bashy challenge-guide` (command + skill) with free-argument pass-through.
set -euo pipefail
export BASHY_HINTS=off
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
runner=${BASHY_BIN:-bashy}
guide=$("$runner" --bashsharp "$here/challenge-guide.bsh" --skill)
"$runner" commands add challenge-guide --force \
  --set "exec.0=$runner" --set exec.1=--bashsharp --set "exec.2=$here/challenge-guide.bsh" \
  --set synopsis='Guide a person or team through the nine stages of an online AI or coding challenge' \
  --set "long=$guide" --set group=platform \
  --set effects.0=read --set effects.1=write --set effects.2=exec
tmp=$(mktemp -d)
trap 'rm -rf "${tmp:?}"' EXIT
printf '%s\n' "$guide" > "$tmp/SKILL.md"
"$runner" skill add "$tmp" --force
echo 'Registered challenge-guide: run `bashy challenge-guide --help` or `bashy challenge-guide status`.'
