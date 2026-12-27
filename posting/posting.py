"""Offline manual posting. Only trusted host code supplies the owner decision."""
import argparse
import json
import os
import re
import unicodedata
from urllib.parse import quote

UNKNOWN = "not checked"
SHARE_PAGE = "https://nextdoor.com/sharekit/"
PUBLIC_URL = re.compile(r"https://(?:[A-Za-z0-9-]+\.)+[A-Za-z]{2,}(?:/[A-Za-z0-9_./~-]*)?")
PRIVATE = re.compile(
    r"@|(?:\d[\s.+()/-]*){7}|"
    r"\b\d+\s+(?:[\w.'-]+\s+){1,5}(?:street|st|road|rd|avenue|ave|boulevard|blvd|"
    r"drive|dr|lane|ln|way|court|ct|circle|cir|place|pl|terrace|ter|highway|hwy|parkway|pkwy|trail|trl|loop)\b|"
    r"\b(?:paypal|venmo|zelle|cash\s*app|iban|routing number|bank account|card number)\b",
    re.I)


def require_owner(owner):
    if owner is not True:
        raise PermissionError("Only the owner can open this sheet.")


def keys(obj, required, optional=()):
    if not isinstance(obj, dict) or not set(required) <= obj.keys() <= set(required).union(optional):
        raise ValueError("Check required fields and remove unsupported fields.")


def clean(value, multiline=False):
    if not isinstance(value, str) or not value.strip() or any(
            unicodedata.category(c).startswith("C") and not (multiline and c == "\n")
            for c in value):
        raise ValueError("Use plain, nonempty text.")
    return value


def page(value):
    if not PUBLIC_URL.fullmatch(clean(value)):
        raise ValueError("Use a public HTTPS page without credentials or query parameters.")


def source(value):
    if value != UNKNOWN:
        page(value)


def validate(recipe):
    keys(recipe, ["site", "official", "places"])
    clean(recipe["site"])
    official = recipe["official"]
    keys(official, ["status", "source"])
    source(official["source"])
    if official["status"] not in (UNKNOWN, "needs approval", "unavailable", "available"):
        raise ValueError("Unknown official posting status.")
    if not isinstance(recipe["places"], dict) or not recipe["places"]:
        raise ValueError("Add a place.")
    for name, form in recipe["places"].items():
        clean(name)
        keys(form, ["name", "page", "fields", "steps", "source"],
             ["steps_source", "share", "encoded_limit", "limit"])
        clean(form["name"])
        page(form["page"])
        source(form["source"])
        source(form.get("steps_source", UNKNOWN))
        if not isinstance(form["steps"], list) or not form["steps"]:
            raise ValueError("Include manual steps.")
        for step in form["steps"]:
            clean(step)
        fields = form["fields"]
        if (not isinstance(fields, list) or "text" not in fields or
                any(f not in ("title", "price", "text", "photos") for f in fields)):
            raise ValueError("Check the form fields.")
        if "share" in form and (form["share"] != "sharekit" or form["page"] != SHARE_PAGE
                                or form.get("encoded_limit") != 3500):
            raise ValueError("Unsupported share page or limit.")
        limits = [form[k] for k in ("limit", "encoded_limit") if k in form]
        if len(limits) > 1 or any(type(n) is not int or n < 1 for n in limits):
            raise ValueError("Use one positive text limit.")


def fit(prefix, body, link, form):
    """Reserve space for the full public link before trimming the description."""
    limit = form.get("encoded_limit", form.get("limit"))
    suffix = "\n\n" + link
    if limit is None:
        return prefix + body + suffix, False
    encoded = "encoded_limit" in form

    def size(text):
        return len(quote(text, safe="")) if encoded else len(text)

    room = limit - size(prefix + suffix)
    for i, char in enumerate(body):
        room -= size(char)
        if room < 0:
            if not i:
                raise ValueError("Shorten the title or public link to fit this form.")
            return prefix + body[:i] + suffix, True
    return prefix + body + suffix, False


def prepare(recipe, place, draft, *, owner=False):
    require_owner(owner)
    validate(recipe)
    if place not in recipe["places"]:
        raise ValueError("Choose a listed place from this recipe.")
    form = recipe["places"][place]
    keys(draft, ["title", "text", "link"], ["price", "photos"])
    page(draft["link"])
    photos = draft.get("photos", [])
    if not isinstance(photos, list) or any(
            not re.fullmatch(r"[\w -]+\.(?:jpe?g|png|webp)", clean(p), re.I) for p in photos):
        raise ValueError("List only photo filenames, without folders.")
    for key in ("title", "price", "text", "link"):
        if key in draft:
            clean(draft[key], key == "text")
    if any("://" in draft.get(k, "") for k in ("title", "text", "price")):
        raise ValueError("Remove extra links. Use only the public link field.")
    for value in [draft["title"], draft["text"], draft["link"], draft.get("price", ""), *photos]:
        if PRIVATE.search(unicodedata.normalize("NFKC", value)):
            raise ValueError("Remove possible home address, phone, email or payment details first.")
    sheet = dict(site=recipe["site"], place=place, destination=form["name"],
                 page=form["page"], photos=list(photos))
    prefix = ""
    for key in ("title", "price"):
        if key in draft:
            if key in form["fields"]:
                sheet[key] = draft[key]
            else:
                prefix += draft[key] + "\n"
    sheet["text"], sheet["shortened"] = fit(prefix, draft["text"], draft["link"], form)
    if "share" in form:
        sheet["share"] = form["share"]
    return sheet


def approve(sheet, path, *, owner=False):
    require_owner(owner)
    try:
        with open(path, "x", encoding="utf-8",
                  opener=lambda name, flags: os.open(name, flags, 0o600)) as record:
            json.dump(sheet, record, ensure_ascii=False, indent=2)
    except OSError:
        raise ValueError("Approval not saved. Choose a new file in a writable folder.") from None


def matches(sheet, path, *, owner=False):
    require_owner(owner)
    try:
        with open(path, encoding="utf-8") as record:
            return json.load(record) == sheet
    except (OSError, ValueError):
        return False


def display(recipe, sheet):
    form = recipe["places"][sheet["place"]]
    print(f'Open sheet — {sheet["site"]} / {sheet["destination"]}')
    print("Keep your home address, phone number, email and payment details private.")
    print("Check the link and pictures too. Remove photo location data and visible addresses.")
    print("If anything changes, stop and approve a new sheet. Nothing is posted here.\n")
    for key in ("title", "price"):
        if key in sheet:
            print(key.title(), sheet[key], sep=" — ")
    if sheet["shortened"]:
        print("Text shortened to fit. Check the ending carefully.")
    print("Copy the text between the lines", "────────", sheet["text"], "────────", sep="\n")
    print("Photos in order", ", ".join(sheet["photos"]) or "None", sep=" — ")
    if "share" in sheet:
        print("\nShare page —", sheet["page"])
    else:
        print("\nAfter approval, open", sheet["page"])
    for i, step in enumerate(form["steps"], 1):
        print(f"{i}. {step}")
    print("Page and fields —", form["source"])
    if "encoded_limit" in form:
        print("Text limit —", form["encoded_limit"], "encoded characters")
    else:
        print("Text limit —", form.get("limit", UNKNOWN))
    print("Steps —", form.get("steps_source", form["source"]))
    print("If a button looks different, check the site's help before continuing.")


def main():
    parser = argparse.ArgumentParser(description="Open a private manual posting sheet.")
    for arg in ("recipe", "place", "draft", "record"):
        parser.add_argument(arg)
    args = parser.parse_args()
    try:
        with open(args.recipe, encoding="utf-8") as file:
            recipe = json.load(file)
        with open(args.draft, encoding="utf-8") as file:
            draft = json.load(file)
        sheet = prepare(recipe, args.place, draft, owner=True)
        display(recipe, sheet)
        if input("\nType APPROVE for this exact place, text and photos, or press Enter to stop. ") != "APPROVE":
            print("Stopped without approval.")
            return
        approve(sheet, args.record, owner=True)
        print("Approval saved. Nothing sent.")
        if sheet.get("share") == "sharekit":
            print("Open this link to share the text with Nextdoor for review.")
            print(SHARE_PAGE + "?source=bashy&body=" + quote(sheet["text"], safe=""))
    except EOFError:
        print("Stopped without approval.")
    except OSError:
        parser.error("Check that the recipe and draft files are readable.")
    except ValueError as error:
        parser.error(str(error))


if __name__ == "__main__":
    main()
