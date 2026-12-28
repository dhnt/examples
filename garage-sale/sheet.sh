#!/bin/sh
set -eu
umask 077
[ "${POSTING_OWNER:-}" = true ] || { echo 'Only the owner can open this page.' >&2; exit 2; }
if [ "$#" -ne 6 ]; then
    echo 'Use sheet.sh SHOP_FOLDER facebook|nextdoor item|sale ITEM_ID|- PUBLIC_LINK NEW_FOLDER.' >&2
    exit 2
fi
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
source=$1/cmd/server
case "$2:$3" in
    facebook:item|facebook:sale) recipe=recipes/marketplace.json; place=$3 ;;
    nextdoor:item) recipe=recipes/nextdoor.json; place=item ;;
    nextdoor:sale) recipe=recipes/nextdoor.json; place=event ;;
    *) echo 'Choose Facebook or Nextdoor and an item or the whole sale.' >&2; exit 2 ;;
esac
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
bashy jq -e --arg kind "$3" --arg id "$4" --arg link "$5" '
    def money: . as $c | "$\(($c / 100)|floor).\(("0"+(($c % 100)|tostring))[-2:])";
    def description: .name + " · " + (.price_cents|money) + (if (.condition // "") != "" then " · " + .condition else "" end);
    def photos: map(.photo // empty);
    if $kind == "item" then
        ([.items[] | select(.id == $id)] | first // error("Choose an item in the catalog.")) |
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
bashy --bashsharp "$here/../posting/posting.bsh" sheet "$recipe" "$place" "$work/draft.json" "$6"
