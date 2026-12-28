#!/bin/sh
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
bashy --bashsharp "$here/../storefront/storefront.bsh" source "${1:?Choose a fresh shop folder}"
cp "$here/catalog/catalog.json" "$1/cmd/server/catalog.json"
cp "$here"/catalog/photos/*.png "$1/cmd/server/photos/"
