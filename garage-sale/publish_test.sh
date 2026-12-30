#!/usr/bin/env bash
# Checks for garage-sale.bsh publish-outpost / unpublish-outpost against
# stubbed outpost and bashy binaries (OUTPOST_BIN, BASHY_BIN).
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export BASHY_HINTS=off
runner=${BASHY_BIN:-bashy}

mkdir -p "$tmp/bin" "$tmp/apps/garage-sale"
printf '\n' > "$tmp/apps/garage-sale/icon"
printf 'system\n' > "$tmp/apps/garage-sale/auth"
cat > "$tmp/bin/bashy" <<EOF
#!/usr/bin/env bash
apps=$tmp/apps
printf 'bashy %s\n' "\$*" >> $tmp/calls
if [[ \${1:-} == app ]]; then
  case \$2 in
    show) [[ -d \$apps/\$3 ]] || exit 1
      if [[ \${4:-} == --field ]]; then cat "\$apps/\$3/\$5" 2>/dev/null; fi; exit 0 ;;
    set) [[ -d \$apps/\$3 && \$4 == --auth ]] || exit 1; printf '%s\n' "\$5" > "\$apps/\$3/auth"; exit 0 ;;
  esac
  exit 1
fi
if [[ \${1:-} == share && \${2:-} == qr ]]; then printf 'QR %s\n' "\$3"; exit 0; fi
exec "$(command -v "$runner")" "\$@"
EOF
cat > "$tmp/bin/outpost" <<EOF
#!/usr/bin/env bash
printf 'outpost %s\n' "\$*" >> $tmp/calls
reg=$tmp/outpost; touch "\$reg"
case \$1/\${2:-} in
  apps/add) grep -v "^\$3 " "\$reg" > "\$reg.new" || true; printf '%s\n' "\$*" | sed 's/^apps add //' >> "\$reg.new"; mv "\$reg.new" "\$reg" ;;
  apps/rm) grep -v "^\$3 " "\$reg" > "\$reg.new" || true; mv "\$reg.new" "\$reg" ;;
  status/--json) [[ ! -e $tmp/unpaired ]] || exit 1
    printf '{"cloudbox_url": "https://cloud.example/", "agent_name": "host-a"}\n' ;;
  *) exit 1 ;;
esac
EOF
chmod +x "$tmp/bin/bashy" "$tmp/bin/outpost"
export BASHY_BIN=$tmp/bin/bashy OUTPOST_BIN=$tmp/bin/outpost
fail() { echo "FAIL: $*" >&2; exit 1; }
sale() { "$runner" --bashsharp "$here/garage-sale.bsh" "$@"; }

# The documented form resolves: after the README's registration line,
# `bashy garage-sale publish-outpost` runs (no "command not found").
export BASHY_HOME=$tmp/home
"$runner" commands add garage-sale --set "exec.0=$runner" --set exec.1=--bashsharp --set "exec.2=$here/garage-sale.bsh" --set synopsis="Open a small shop for used things" --set effects.0=read --set effects.1=write --set effects.2=exec --set effects.3=net >/dev/null || fail 'README registration line failed'
out=$("$runner" garage-sale publish-outpost --json --dry-run) || fail "documented form failed: $out"
[[ $out == *'"verb":"publish"'* ]] || fail "documented form output: $out"
[[ $out == *'"staffUrl":"https://cloud.example/matrix/h/host-a/app/apps/garage-sale/"'* ]] || fail "documented form staffUrl: $out"

# Publish: public by default, prints the buyers' address, your Staff
# address (the Apps page), and a QR code for the buyers' address.
: > "$tmp/calls"
out=$(sale publish-outpost)
[[ $out == *'For buyers: https://cloud.example/matrix/h/host-a/app/garage-sale/'* ]] || fail "buyers address: $out"
[[ $out == *'For you, Staff: https://cloud.example/matrix/h/host-a/app/apps/garage-sale/'* ]] || fail "staff address: $out"
[[ $out == *'QR https://cloud.example/matrix/h/host-a/app/garage-sale/'* ]] || fail "qr: $out"
[[ $(cat "$tmp/apps/garage-sale/auth") == public ]] || fail 'publish left auth'
[[ $(cat "$tmp/outpost") == 'garage-sale --url http://127.0.0.1:22749/garage-sale/' ]] || fail "add line: $(cat "$tmp/outpost")"

# Unpublish closes it for strangers again.
out=$(sale unpublish-outpost)
[[ $out == *'removed garage-sale from outpost'*'Strangers can no longer open the shop.'* ]] || fail "unpublish: $out"
! grep -q '^garage-sale ' "$tmp/outpost" || fail 'unpublish left the entry'
[[ $(cat "$tmp/apps/garage-sale/auth") == system ]] || fail 'unpublish left the shop public'

# sheet.sh with "-" refuses while the shop is not open, with the next step.
mkdir -p "$tmp/sale/cmd/server"
printf '{"name":"Sale","items":[]}\n' > "$tmp/sale/cmd/server/catalog.json"
rc=0
POSTING_OWNER=true sh "$here/sheet.sh" "$tmp/sale" facebook sale - - "$tmp/sheet-out" >"$tmp/sheet.log" 2>&1 || rc=$?
[[ $rc -eq 2 ]] || fail "sheet on a closed shop exited $rc"
grep -q 'not open yet' "$tmp/sheet.log" || fail "sheet refusal: $(cat "$tmp/sheet.log")"
grep -q 'bashy garage-sale publish-outpost' "$tmp/sheet.log" || fail "sheet next step: $(cat "$tmp/sheet.log")"

# Unpublish with a dead outpost: the shop still closes first, the failure
# is loud, and the exit is non-zero.
cat > "$tmp/bin/outpost-dead" <<'EOF'
#!/usr/bin/env bash
exit 1
EOF
chmod +x "$tmp/bin/outpost-dead"
sale publish-outpost >/dev/null
[[ $(cat "$tmp/apps/garage-sale/auth") == public ]] || fail 'republish left auth'
rc=0
OUTPOST_BIN=$tmp/bin/outpost-dead sale unpublish-outpost >"$tmp/unpub.log" 2>&1 || rc=$?
[[ $rc -ne 0 ]] || fail 'unpublish with a dead outpost succeeded'
[[ $(cat "$tmp/apps/garage-sale/auth") == system ]] || fail 'dead-outpost unpublish left the shop public'
grep -q 'failed' "$tmp/unpub.log" || fail "dead-outpost unpublish was quiet: $(cat "$tmp/unpub.log")"

# No pairing: plain words for what is missing, with the next step.
touch "$tmp/unpaired"
out=$(sale publish-outpost)
[[ $out == *'no public address yet'*'not linked to your account'*'outpost register'*'bashy garage-sale publish-outpost'* ]] || fail "unpaired: $out"
[[ $out != *'"url"'* ]] || fail "unpaired leaked json: $out"

echo 'garage-sale publish checks passed'
