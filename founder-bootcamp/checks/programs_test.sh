#!/usr/bin/env bash
# founder-bootcamp checks: profile (ten questions, mode 600) and programs
# (safe/fair/long shot/does not fit matching). Stand-in data only, no
# network: BOOTCAMP_LIST_PIN/BOOTCAMP_LIST_META/BOOTCAMP_CHECKED point at
# fixtures in this directory's $work, never at the real data/ files.
set -eu
export BASHY_HINTS=off
here=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
runner=${BASHY_BIN:-bashy}
work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
export BOOTCAMP_DIR=$work/records BOOTCAMP_TODAY=2026-12-30 BOOTCAMP_TODO=0
bc() { "$runner" --bashsharp "$here/bootcamp.bsh" "$@"; }
pass=0
ok() { pass=$((pass+1)); printf 'ok %d - %s\n' "$pass" "$1"; }
fail() { printf 'FAIL - %s\n' "$1" >&2; exit 1; }

# ---- profile: ten questions, saved only to one file, mode 600 ----------
answers=$'Acme Labs, Inc.\nWe help founders find the right programs\nUnited States\nCA\nmvp\nyes\nno\n0\nno\nmedium\n'
out=$(printf '%s' "$answers" | bc profile)
grep -q 'mode 600' <<<"$out" || fail 'profile reports mode 600'
[[ -f $BOOTCAMP_DIR/profile.json ]] || fail 'profile.json written'
perm=$(stat -c '%a' "$BOOTCAMP_DIR/profile.json" 2>/dev/null || stat -f '%Lp' "$BOOTCAMP_DIR/profile.json")
[[ $perm == 600 ]] || fail "profile.json mode is $perm, want 600"
shown=$(bc profile show)
grep -q '^region: United States$' <<<"$shown" || fail 'profile show: region'
grep -q '^stage: mvp$' <<<"$shown" || fail 'profile show: stage'
bc profile show --json | "${JQ:-jq}" -e '.company == "Acme Labs, Inc." and .equity_ok == "no"' >/dev/null \
  || fail 'profile show --json'
ok 'profile: ten questions saved to one file, mode 600'

# Re-running profile with blank answers keeps the previous value (shown as
# the bracketed default); only the region is changed.
blank=$'\n\nUnited Kingdom\n\n\n\n\n\n\n\n'
printf '%s' "$blank" | bc profile >/dev/null
bc profile show | grep -q '^region: United Kingdom$' || fail 're-run: region changed'
bc profile show | grep -q '^company: Acme Labs, Inc.$' || fail 're-run: unrelated answer kept'
# restore for the rest of this file
printf '%s' "$answers" | bc profile >/dev/null
ok 'profile: re-running keeps blank answers at their previous value'

rm -rf "$BOOTCAMP_DIR"; mkdir -p "$BOOTCAMP_DIR"
if bc programs 2>/dev/null; then fail 'programs without a profile should refuse'; fi
printf '%s' "$answers" | bc profile >/dev/null
ok 'programs: refuses without a profile'

# ---- programs: stand-in list (never the real, 386-program data/) -------
cat > "$work/list.json" <<'JSON'
[
  {"name":"Global Cloud Credits","provider":"CloudCo","category":"cloud-credits","equity":"0% (Non-dilutive)",
   "maxValue":"$5,000 in credits","deadlineType":"Rolling","deadlineDate":null,"deadlineText":"Rolling",
   "regions":["Global"],"stages":["MVP / Pre-revenue","Solo Founder Friendly"],"status":"open","url":"https://example.com/cloud"},
  {"name":"US Research Grant","provider":"GovAgency","category":"govt-grant","equity":"0% (Non-dilutive)",
   "maxValue":"$50,000 grant","deadlineType":"Fixed","deadlineDate":"2027-06-01","deadlineText":"June 1, 2027",
   "regions":["United States"],"stages":["MVP / Pre-revenue"],"status":"open","url":"https://example.com/grant"},
  {"name":"Elite Fellowship Cohort","provider":"BigFund","category":"fellowship","equity":"0% (Non-dilutive)",
   "maxValue":"$100,000","deadlineType":"Cohort","deadlineDate":"2027-03-01","deadlineText":"Spring cohort",
   "regions":["Global"],"stages":["MVP / Pre-revenue"],"status":"open","url":"https://example.com/fellowship"},
  {"name":"Closed Program","provider":"GoneCo","category":"saas-perks","equity":"0% (Non-dilutive)",
   "maxValue":"was $1,000","deadlineType":"Rolling","deadlineDate":null,"deadlineText":"Rolling",
   "regions":["Global"],"stages":["MVP / Pre-revenue"],"status":"closed","url":"https://example.com/closed"},
  {"name":"Expired Fixed Deadline","provider":"PastCo","category":"private-grant","equity":"0% (Non-dilutive)",
   "maxValue":"$2,000","deadlineType":"Fixed","deadlineDate":"2026-01-01","deadlineText":"January 2026",
   "regions":["Global"],"stages":["MVP / Pre-revenue"],"status":"open","url":"https://example.com/expired"},
  {"name":"Europe Only Perk","provider":"EuroCo","category":"saas-perks","equity":"0% (Non-dilutive)",
   "maxValue":"50% off","deadlineType":"Rolling","deadlineDate":null,"deadlineText":"Rolling",
   "regions":["Europe"],"stages":["MVP / Pre-revenue"],"status":"open","url":"https://example.com/europe"},
  {"name":"Idea Stage Only","provider":"EarlyCo","category":"ai-credits","equity":"0% (Non-dilutive)",
   "maxValue":"$1,000","deadlineType":"Rolling","deadlineDate":null,"deadlineText":"Rolling",
   "regions":["Global"],"stages":["Idea / Pre-incorporation"],"status":"open","url":"https://example.com/idea"},
  {"name":"Equity Seed Note","provider":"SeedCo","category":"private-grant","equity":"5% SAFE",
   "maxValue":"$25,000","deadlineType":"Rolling","deadlineDate":null,"deadlineText":"Rolling",
   "regions":["Global"],"stages":["MVP / Pre-revenue"],"status":"open","url":"https://example.com/safe"},
  {"name":"Regional Accelerator","provider":"RegioCo","category":"private-grant","equity":"0% (Non-dilutive)",
   "maxValue":"$20,000","deadlineType":"Rolling","deadlineDate":null,"deadlineText":"Rolling",
   "regions":["United States"],"stages":["MVP / Pre-revenue"],"status":"open","url":"https://example.com/regional"}
]
JSON
listsha=$(sha256sum "$work/list.json" | cut -d' ' -f1)
echo '{"source_repo":"https://example.com/stand-in","source_path":"list.json","license":"MIT","credit":"Stand-in test data; not a real list.","pinned_commit":"stand-in","sha256":"'"$listsha"'","program_count":9,"read_at":"2026-12-30"}' > "$work/list.meta.json"
export BOOTCAMP_LIST_PIN=$work/list.json BOOTCAMP_LIST_META=$work/list.meta.json

cat > "$work/checked.json" <<'JSON'
[
  {"name":"Global Cloud Credits","money":"confirmed $5,000, no card required","equity":"0% (Non-dilutive)",
   "date":"Rolling","page":"https://example.com/cloud","date_read":"2026-12-29","found":"matches the stand-in list"},
  {"name":"US Research Grant","money":"$50,000 grant (unchanged)","equity":"0% (Non-dilutive)",
   "date":"2027-06-01","page":"https://example.com/grant","date_read":"2026-10-01","found":"checked 90 days ago"},
  {"name":"Equity Accelerator X","money":"$125,000 for 7%","equity":"7% common stock",
   "date":"2027-02-15","page":"https://example.com/accelerator-x","date_read":"2026-12-20","found":"standard deal as published"},
  {"name":"Expired Accelerator Y","money":"$150,000 for 6%","equity":"6% common stock",
   "date":"2026-01-01","page":"https://example.com/accelerator-y","date_read":"2026-12-15","found":"deadline already passed"},
  {"name":"No Data Program","money":"not found","equity":"not found",
   "date":"not found","page":"https://example.com/no-data","date_read":"2026-12-28","found":"not found"},
  {"name":"Regional Accelerator","money":"$20,000 grant, Kansas City office space","equity":"0% (Non-dilutive)",
   "date":"Rolling","page":"https://example.com/regional","date_read":"2026-12-29","found":"not found",
   "move_to":"Kansas City, Missouri"},
  {"name":"Regional Grant Only","money":"$10,000 non-dilutive","equity":"0% (Non-dilutive)",
   "date":"Rolling","page":"https://example.com/regional-only","date_read":"2026-12-29","found":"not found",
   "move_to":"New York City"}
]
JSON
export BOOTCAMP_CHECKED=$work/checked.json
rm -rf "$BOOTCAMP_DIR/cache"

rows() { bc programs --json | "${JQ:-jq}" -r "$1"; }
[[ $(rows '.programs | length') == 13 ]] || fail 'programs: 9 list + 7 checked, 2 merged by name (no double count)'

[[ $(rows '.programs[] | select(.name=="Global Cloud Credits") | .bucket') == safe ]] || fail 'safe: self-serve cloud credit'
[[ $(rows '.programs[] | select(.name=="Global Cloud Credits") | .money') == 'confirmed $5,000, no card required' ]] \
  || fail 'checked.json money overrides the list for a matched program'
[[ $(rows '.programs[] | select(.name=="Global Cloud Credits") | .read') == read ]] || fail 'freshness: read (1 day old)'
[[ $(rows '.programs[] | select(.name=="US Research Grant") | .bucket') == fair ]] || fail 'fair: grant, rolling/fixed, no equity'
[[ $(rows '.programs[] | select(.name=="US Research Grant") | .read') == stale ]] || fail 'freshness: stale (90 days old)'
[[ $(rows '.programs[] | select(.name=="Elite Fellowship Cohort") | .bucket') == 'long shot' ]] || fail 'long shot: cohort selection'
[[ $(rows '.programs[] | select(.name=="Elite Fellowship Cohort") | .read') == unread ]] || fail 'freshness: unread (no checked.json record)'
[[ $(rows '.programs[] | select(.name=="Closed Program") | .bucket') == 'does not fit' ]] || fail 'does not fit: closed'
[[ $(rows '.programs[] | select(.name=="Closed Program") | .reason') == 'program is marked closed' ]] || fail 'reason: closed'
[[ $(rows '.programs[] | select(.name=="Expired Fixed Deadline") | .bucket') == 'does not fit' ]] || fail 'does not fit: deadline passed'
[[ $(rows '.programs[] | select(.name=="Europe Only Perk") | .bucket') == 'does not fit' ]] || fail 'does not fit: region'
[[ $(rows '.programs[] | select(.name=="Europe Only Perk") | .reason') == 'not open to United States' ]] || fail 'reason: region'
[[ $(rows '.programs[] | select(.name=="Idea Stage Only") | .bucket') == 'does not fit' ]] || fail 'does not fit: stage'
[[ $(rows '.programs[] | select(.name=="Equity Seed Note") | .bucket') == 'does not fit' ]] || fail 'does not fit: takes equity, profile says no'
[[ $(rows '.programs[] | select(.name=="Equity Seed Note") | .equity') == '5% SAFE' ]] || fail 'equity is always shown, even on a does-not-fit row'
[[ $(rows '.programs[] | select(.name=="Equity Accelerator X") | .bucket') == 'long shot' ]] && fail 'equity accelerator should not fit while profile equity_ok=no'
[[ $(rows '.programs[] | select(.name=="Equity Accelerator X") | .bucket') == 'does not fit' ]] || fail 'checked-only equity program gated by profile equity_ok'
[[ $(rows '.programs[] | select(.name=="Expired Accelerator Y") | .bucket') == 'does not fit' ]] || fail 'checked-only: deadline passed'
[[ $(rows '.programs[] | select(.name=="No Data Program") | .money') == 'not found' ]] || fail 'checked-only: "not found" passed through as data, not a crash'
[[ $(rows '.programs[] | select(.name=="No Data Program") | .bucket') == 'does not fit' ]] || fail 'checked-only: unknown equity treated as taking it'
[[ $(rows '.programs[] | select(.name=="No Data Program") | .reason') == 'equity unknown; treated as taking equity; your profile says no equity' ]] \
  || fail 'reason names the field as unknown, not as a false claim it takes equity'
ok 'programs: safe/fair/long shot/does not fit, reasons, equity shown, 30-day freshness, checked.json merge'

# Effort is derived independently of fit (CONTRACT.md assertion 6): a
# does-not-fit row still carries the right effort word.
[[ $(rows '.programs[] | select(.name=="Closed Program") | .effort') == low ]] || fail 'effort on a does-not-fit row: self-serve credit category is low'
[[ $(rows '.programs[] | select(.name=="Europe Only Perk") | .effort') == low ]] || fail 'effort on a does-not-fit row (region): still low for its category'
[[ $(rows '.programs[] | select(.name=="Equity Seed Note") | .effort') == high ]] || fail 'effort on a does-not-fit row: equity-taking is high even though it does not fit'
ok 'programs: effort is set on every row, including does not fit'

# A `move_to` place (CONTRACT.md assertion 21) gates a program to does not
# fit for a founder whose own `state` answer does not match it — whether
# the record is joined to a pinned-list program (Regional Accelerator) or
# stands alone (Regional Grant Only, no pinned-list match at all).
[[ $(rows '.programs[] | select(.name=="Regional Accelerator") | .bucket') == 'does not fit' ]] || fail 'move_to: founder in CA, program needs Kansas City, Missouri'
[[ $(rows '.programs[] | select(.name=="Regional Accelerator") | .reason') == 'needs a move to Kansas City, Missouri' ]] || fail 'move_to reason text'
[[ $(rows '.programs[] | select(.name=="Regional Grant Only") | .bucket') == 'does not fit' ]] || fail 'move_to: checked-only row gated the same way'
[[ $(rows '.programs[] | select(.name=="Regional Grant Only") | .reason') == 'needs a move to New York City' ]] || fail 'move_to reason text (checked-only row)'

# A founder whose own state is already inside the required place sees it
# fit normally — no move needed, note disappears.
printf 'Acme Labs, Inc.\nWe help founders find the right programs\nUnited States\nMissouri\nmvp\nyes\nno\n0\nno\nmedium\n' | bc profile >/dev/null
[[ $(rows '.programs[] | select(.name=="Regional Accelerator") | .bucket') == 'fair' ]] || fail 'move_to: founder already in Missouri, program fits'
[[ $(rows '.programs[] | select(.name=="Regional Accelerator") | .reason') != *'needs a move'* ]] || fail 'move_to: no move note once the state matches'
printf '%s' "$answers" | bc profile >/dev/null
ok 'programs: move_to does not gate a founder already in the required place'

# `programs` (not --json) shows the program's own page and the
# data/checked.json AI-answer-use rule under every row (CONTRACT.md
# assertion 20); --json carries the same `found` field.
plain=$(bc programs --all 2>/dev/null)
grep -qF 'https://example.com/cloud' <<<"$plain" || fail 'plain programs: page shown under the row'
grep -qF 'AI-answer rule: matches the stand-in list' <<<"$plain" || fail 'plain programs: found text shown'
grep -qF 'AI-answer rule: not found' <<<"$plain" || fail 'plain programs: missing found falls back to "not found"'
[[ $(rows '.programs[] | select(.name=="Global Cloud Credits") | .found') == 'matches the stand-in list' ]] || fail '--json: found field carries the checked.json text'
[[ $(rows '.programs[] | select(.name=="Elite Fellowship Cohort") | .found') == '' ]] || fail '--json: found is blank with no checked.json record'
ok 'programs: page and the AI-answer rule shown on every row, in --json and plain text'

# A founder willing to give equity sees the checked-only accelerator fit.
printf 'Acme Labs, Inc.\nWe help founders find the right programs\nUnited States\nCA\nmvp\nyes\nno\n0\nyes\nmedium\n' | bc profile >/dev/null
[[ $(rows '.programs[] | select(.name=="Equity Accelerator X") | .bucket') == 'long shot' ]] || fail 'equity_ok=yes: accelerator becomes long shot'
[[ $(rows '.programs[] | select(.name=="Equity Accelerator X") | .effort') == high ]] || fail 'effort: high for an equity program'
printf '%s' "$answers" | bc profile >/dev/null
ok 'programs: equity_ok=yes lets an equity-taking program fit, as long shot / high effort'

# Every program shows equity and a reason, and the chance never appears as
# a percent anywhere in the output (the stand-in data never publishes one).
rows '.programs[] | select(.equity == null or .reason == null or .reason == "")' > "$work/missing.json"
[[ ! -s $work/missing.json ]] || fail 'every row has equity and a reason'
bc programs --json | grep -Eq '[0-9]+% chance' && fail 'no invented percent chance anywhere in the output'
ok 'contract: equity and a reason on every row; no invented percent chance'

# ---- programs: credit and licence are always shown ----------------------
first_line=$(bc programs 2>/dev/null); first_line=${first_line%%$'\n'*}
grep -q 'MIT' <<<"$first_line" || fail 'licence shown'
grep -qi 'stand-in test data' <<<"$first_line" || fail 'credit shown'
ok 'programs: licence and credit printed every run'

# ---- a corrupted or tampered pinned list is refused, not silently used --
rm -rf "$work/badrecords"; mkdir -p "$work/badrecords"
echo '{"source_repo":"x","source_path":"x","license":"MIT","credit":"x","pinned_commit":"x","sha256":"0000000000000000000000000000000000000000000000000000000000000000","program_count":8,"read_at":"2026-12-30"}' > "$work/list.badmeta.json"
if BOOTCAMP_DIR=$work/badrecords BOOTCAMP_LIST_PIN=$work/list.json BOOTCAMP_LIST_META=$work/list.badmeta.json \
   "$runner" --bashsharp "$here/bootcamp.bsh" programs --json >/dev/null 2>"$work/badmeta.err"; then
  fail 'a checksum mismatch between the pinned file and its meta should be refused'
fi
grep -qi 'checksum mismatch' "$work/badmeta.err" || fail 'checksum mismatch: clear reason printed'
[[ ! -e $work/badrecords/cache/programs.json ]] || fail 'checksum mismatch: no cache written from the untrusted file'
ok 'programs: a pinned-file/checksum mismatch is refused, not used'

# ---- hostile entry: text is data, never a command, a path, or a rule ---
canary=$work/canary_should_not_exist
rm -f "$canary"
cat > "$work/hostile.json" <<JSON
[
  "a bare string, not an object",
  42,
  null,
  ["nested","array"],
  {
    "name": "\$(touch $canary)\`touch $canary.bt\`; rm -rf / #",
    "provider": "evil\tprovider\nwith\tcontrol\u001fchars",
    "category": "ai-credits",
    "equity": "0% (Non-dilutive)",
    "maxValue": "\"; DROP TABLE programs; --",
    "deadlineType": "Rolling",
    "deadlineDate": null,
    "deadlineText": "Rolling",
    "regions": ["Global", {"evil":"object-in-array"}, 7],
    "stages": ["MVP / Pre-revenue"],
    "status": "open",
    "url": "https://example.com/\$(id)"
  }
]
JSON
hostilesha=$(sha256sum "$work/hostile.json" | cut -d' ' -f1)
echo '{"source_repo":"x","source_path":"x","license":"MIT","credit":"hostile fixture","pinned_commit":"x","sha256":"'"$hostilesha"'","program_count":1,"read_at":"2026-12-30"}' > "$work/hostile.meta.json"
bc_hostile() {
  BOOTCAMP_LIST_PIN=$work/hostile.json BOOTCAMP_LIST_META=$work/hostile.meta.json \
    BOOTCAMP_CHECKED=$work/does_not_exist.json BOOTCAMP_DIR=$work/hostile_records \
    "$runner" --bashsharp "$here/bootcamp.bsh" "$@"
}
mkdir -p "$work/hostile_records"
printf '%s' "$answers" | bc_hostile profile >/dev/null
out=$(bc_hostile programs --json 2>"$work/hostile.err")
[[ -s $work/hostile.err ]] && fail "hostile entry caused stderr output: $(cat "$work/hostile.err")"
echo "$out" | "${JQ:-jq}" -e '.programs | length == 1' >/dev/null || fail 'hostile: only the one well-formed object survives, others skipped, no crash'
[[ ! -e $canary && ! -e $canary.bt ]] || fail 'hostile entry executed a command (canary file exists!)'
echo "$out" | "${JQ:-jq}" -e '.programs[0].name | test("rm -rf")' >/dev/null || fail 'hostile name shown as inert text'
echo "$out" | "${JQ:-jq}" -e '.programs[0].bucket == "safe"' >/dev/null || fail 'hostile entry still classified by the normal rules'
ok 'hostile entry: skipped if malformed, otherwise only ever displayed as text, never run, no file written outside the records dir'

echo "all $pass checks passed"
