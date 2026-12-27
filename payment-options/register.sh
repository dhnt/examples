#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
runner=${BASHY_BIN:-bashy}
chmod +x "$here/payment-options.bsh"
guide=$("$runner" --bashsharp "$here/payment-options.bsh" --skill)
"$runner" commands add payment-options --force \
  --set "exec.0=$runner" --set exec.1=--bashsharp --set "exec.2=$here/payment-options.bsh" \
  --set synopsis='Offer payment choices and manage approved Stripe test links' \
  --set "long=$guide" --set group=platform \
  --set effects.0=read --set effects.1=write --set effects.2=exec --set effects.3=net --set effects.4=spend
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
printf '%s\n' "$guide" > "$tmp/SKILL.md"
"$runner" skill add "$tmp" --force
echo 'Registered the payment-options command and skill.'
