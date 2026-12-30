#!/usr/bin/env bash
# Register `bashy challenge-guide` (command + skill).
set -euo pipefail
export BASHY_HINTS=off
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
runner=${BASHY_BIN:-bashy}
guide=$("$runner" --bashsharp "$here/challenge-guide.bsh" --skill)
"$runner" commands add challenge-guide --force \
  --set "exec.0=$runner" --set exec.1=--bashsharp --set "exec.2=$here/challenge-guide.bsh" \
  --set synopsis='Guide a person or team through the nine stages of an online AI or coding challenge' \
  --set "long=$guide" --set group=platform \
  --set effects.0=read --set effects.1=write --set effects.2=exec \
  --set args.positionals.0.name=verb --set args.positionals.1.name=subverb \
  --set args.positionals.2.name=arg1 --set args.positionals.3.name=arg2 \
  --set args.flags.0.name=rules --set args.flags.0.type=string \
  --set args.flags.1.name=state --set args.flags.1.type=string \
  --set args.flags.2.name=id --set args.flags.2.type=string \
  --set args.flags.3.name=mode --set args.flags.3.type=string \
  --set args.flags.4.name=participants --set args.flags.4.type=string \
  --set args.flags.5.name=now --set args.flags.5.type=string \
  --set args.flags.6.name=tz --set args.flags.6.type=string \
  --set args.flags.7.name=by --set args.flags.7.type=string \
  --set args.flags.8.name=note --set args.flags.8.type=string \
  --set args.flags.9.name=title --set args.flags.9.type=string \
  --set args.flags.10.name=summary --set args.flags.10.type=string \
  --set args.flags.11.name=public-data --set args.flags.11.type=string \
  --set args.flags.12.name=days --set args.flags.12.type=int \
  --set args.flags.13.name=prompt --set args.flags.13.type=string \
  --set args.flags.14.name=judging --set args.flags.14.type=string \
  --set args.flags.15.name=picks --set args.flags.15.type=string \
  --set args.flags.16.name=prize-category --set args.flags.16.type=string \
  --set args.flags.17.name=ready-on --set args.flags.17.type=string \
  --set args.flags.18.name=fallback --set args.flags.18.type=string \
  --set args.flags.19.name=ics --set args.flags.19.type=string \
  --set args.flags.20.name=repo-dir --set args.flags.20.type=string \
  --set args.flags.21.name=repo-url --set args.flags.21.type=string \
  --set args.flags.22.name=prior-work --set args.flags.22.type=string \
  --set args.flags.23.name=entry-dir --set args.flags.23.type=string \
  --set args.flags.24.name=ai-note --set args.flags.24.type=string \
  --set args.flags.25.name=url --set args.flags.25.type=string \
  --set args.flags.26.name=file --set args.flags.26.type=string \
  --set args.flags.27.name=kind --set args.flags.27.type=string \
  --set args.flags.28.name=backup --set args.flags.28.type=string \
  --set args.flags.29.name=lesson --set args.flags.29.type=string \
  --set args.flags.30.name=repair --set args.flags.30.type=string \
  --set args.flags.31.name=kb-note --set args.flags.31.type=string \
  --set args.flags.32.name=stage --set args.flags.32.type=string \
  --set args.flags.33.name=json --set args.flags.33.type=bool \
  --set args.flags.34.name=skill --set args.flags.34.type=bool \
  --set args.flags.35.name=help --set args.flags.35.type=bool \
  --set args.flags.36.name=recommend --set args.flags.36.type=bool \
  --set args.flags.37.name=fresh-clone-ok --set args.flags.37.type=bool \
  --set args.flags.38.name=rough-approved --set args.flags.38.type=bool \
  --set args.flags.39.name=rehearsed --set args.flags.39.type=bool \
  --set args.flags.40.name=online --set args.flags.40.type=bool \
  --set args.flags.41.name=confirm-person --set args.flags.41.type=bool \
  --set args.flags.42.name=side-forms-done --set args.flags.42.type=bool \
  --set args.flags.43.name=start-brainstorm --set args.flags.43.type=bool \
  --set args.flags.44.name=role --set args.flags.44.type=string
tmp=$(mktemp -d)
trap 'rm -rf "${tmp:?}"' EXIT
printf '%s\n' "$guide" > "$tmp/SKILL.md"
"$runner" skill add "$tmp" --force
echo 'Registered challenge-guide: run `bashy challenge-guide --help` or `bashy challenge-guide status`.'
