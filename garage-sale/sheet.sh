#!/bin/sh
set -eu
umask 077
[ "${POSTING_OWNER:-}" = true ] || { echo 'Only the owner can open this page.' >&2; exit 2; }
if [ "$#" -ne 6 ]; then
    echo 'Use sheet.sh SHOP_FOLDER facebook|nextdoor item|sale ITEM_ID|- PUBLIC_LINK|- NEW_FOLDER. A - link uses the address from bashy garage-sale publish-outpost.' >&2
    exit 2
fi
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
source=$1/cmd/server
parent=$(CDPATH= cd -P -- "$(dirname -- "$6")" && pwd) ||
    { echo 'Choose a new folder inside an existing directory.' >&2; exit 2; }
output=$parent/$(basename -- "$6")
if git -C "$parent" rev-parse --show-toplevel >/dev/null 2>&1 &&
   ! git -C "$parent" check-ignore -q -- "$output/"; then
    echo 'Save the sheet outside the checkout or in a git-ignored folder.' >&2
    exit 2
fi
case "$2:$3" in
    facebook:item|facebook:sale) recipe=recipes/marketplace.json; place=$3 ;;
    nextdoor:item) recipe=recipes/nextdoor.json; place=item ;;
    nextdoor:sale) recipe=recipes/nextdoor.json; place=event ;;
    *) echo 'Choose Facebook or Nextdoor and an item or the whole sale.' >&2; exit 2 ;;
esac
link=$5
if [ "$link" = "-" ]; then
    auth=$("${BASHY_BIN:-bashy}" app show garage-sale --field auth 2>/dev/null) || auth=
    [ "$auth" = "public" ] || { echo 'The shop is not open yet. Run: bashy garage-sale publish-outpost, then make the sheet again.' >&2; exit 2; }
    json=$(bashy --bashsharp "$here/garage-sale.bsh" publish-outpost --json --dry-run 2>/dev/null) || json=
    link=$(printf '%s' "$json" | sed -n 's/.*"url":"\([^"]*\)".*/\1/p' | head -n 1)
    [ -n "$link" ] || { echo 'There is no public address yet. Run: bashy garage-sale publish-outpost, then make the sheet again.' >&2; exit 2; }
fi
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
if [ -n "${STOREFRONT_URL:-}" ]; then
    curl --fail --silent --show-error --max-time 10 "${STOREFRONT_URL%/}/catalog.json" > "$work/live.json"
else
    cp "$source/catalog.json" "$work/live.json"
fi
bashy jq -e --slurpfile live "$work/live.json" --arg kind "$3" --arg id "$4" --arg link "$link" '
    def money: . as $c | "$\(($c / 100)|floor).\(("0"+(($c % 100)|tostring))[-2:])";
    def description: .name + " · " + (.price_cents|money) + (if (.condition // "") != "" then " · " + .condition else "" end);
    def photos: map(.photo // empty);
    (if ($live[0].items | type) != "array" then error("Could not read shop stock.") else . end)
    | ($live[0].items | map(select(.stock > 0) | .id)) as $available
    | .items |= map(select(.stock > 0 and (.id as $id | $available | index($id) != null)))
    | if $kind == "item" then
        ([.items[] | select(.id == $id)] | first // error("Choose an item currently in stock.")) |
        {title:.name, price:(.price_cents|money), text:((.condition // "" | select(length > 0)) // "See the shop for details."), photos:([.]|photos), link:$link}
    else
        {title:(if (.name // "") == "" then "Garage sale" else .name end),
         text:([.items[] | description] | join("\n")), photos:(.items|photos), link:$link}
    end
' "$source/catalog.json" > "$work/draft.json"
bashy jq -er '.photos[]?' "$work/draft.json" > "$work/photos" || [ ! -s "$work/photos" ]
while IFS= read -r photo; do
    case "$photo" in ''|.*|*/*|*\\*) echo 'Use a photo filename without a folder.' >&2; exit 2 ;; esac
    [ -f "$source/photos/$photo" ] && [ ! -L "$source/photos/$photo" ] || exit 2
    cp "$source/photos/$photo" "$work/$photo"
done < "$work/photos"
bashy --bashsharp "$here/../posting/posting.bsh" sheet "$recipe" "$place" "$work/draft.json" "$output"
