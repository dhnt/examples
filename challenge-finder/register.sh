#!/usr/bin/env bash
# Register `bashy challenge-finder` (command + skill).
set -euo pipefail
export BASHY_HINTS=off
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
runner=${BASHY_BIN:-bashy}
guide=$("$runner" --bashsharp "$here/challenge-finder.bsh" --skill)
"$runner" commands add challenge-finder --force \
  --set "exec.0=$runner" --set exec.1=--bashsharp --set "exec.2=$here/challenge-finder.bsh" \
  --set synopsis='List open online AI and coding challenges with their source and rules' \
  --set "long=$guide" --set group=platform \
  --set effects.0=read --set effects.1=write --set effects.2=net \
  --set args.positionals.0.name=verb --set args.positionals.1.name=arg1 \
  --set args.flags.0.name=json --set args.flags.0.type=bool \
  --set args.flags.1.name=all --set args.flags.1.type=bool \
  --set args.flags.2.name=site --set args.flags.2.type=string \
  --set args.flags.3.name=skill --set args.flags.3.type=bool \
  --set args.flags.4.name=help --set args.flags.4.type=bool
tmp=$(mktemp -d)
trap 'rm -rf "${tmp:?}"' EXIT
printf '%s\n' "$guide" > "$tmp/SKILL.md"
"$runner" skill add "$tmp" --force
echo 'Registered challenge-finder: run `bashy challenge-finder` or `bashy challenge-finder --json`.'
