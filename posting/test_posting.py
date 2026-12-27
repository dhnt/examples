import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from urllib.parse import parse_qs, urlsplit

ROOT = Path(__file__).resolve().parent
DRAFT = dict(title="Desk", text="Solid oak", price="$30",
             link="https://example.org/p/1", photos=["front.jpg", "side.jpg"])


class Posting(unittest.TestCase):
    def run_sheet(self, reply, site="marketplace", place="item", draft=DRAFT, expected=0):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "draft.json"
            path.write_text(json.dumps(draft))
            record = Path(tmp) / "approval.json"
            result = subprocess.run(
                ["bashy", str(ROOT / "posting.bsh"), str(ROOT / "recipes" / (site + ".json")),
                 place, str(path), str(record)], cwd=tmp, input=reply + "\n",
                capture_output=True, text=True)
            self.assertEqual(result.returncode, expected, result.stderr)
            if record.exists():
                self.assertEqual(record.stat().st_mode & 0o077, 0)
                return result.stdout, json.loads(record.read_text())
            return result.stdout + result.stderr, None

    def test_first_time(self):
        out, record = self.run_sheet("APPROVE")
        for word in ["Facebook Marketplace", "Desk", "$30", "Solid oak", "front.jpg",
                     "side.jpg", DRAFT["link"], "https://www.facebook.com/marketplace/",
                     "Create", "home address", "phone", "not checked"]:
            self.assertIn(word, out.split("APPROVE")[0])
        self.assertIn(record["text"], out)
        self.assertEqual(record["photos"], DRAFT["photos"])
        self.assertNotIn("Post for me", out)

    def test_cancel(self):
        out, record = self.run_sheet("", "nextdoor", "event")
        self.assertIsNone(record)
        self.assertNotIn("?source=", out)
        self.assertIn("Solid oak", out)

    def test_share(self):
        out, record = self.run_sheet("APPROVE", "nextdoor", "event",
                                     dict(DRAFT, text="& café 🪑" * 900))
        url = next(line for line in out.splitlines() if "?source=" in line)
        self.assertTrue(url.startswith("https://nextdoor.com/sharekit/?source="))
        self.assertLessEqual(len(url.split("&body=")[1]), 3500)
        body = parse_qs(urlsplit(url).query)["body"][0]
        self.assertEqual(record["text"], body)
        self.assertIn(body, out.split("APPROVE")[0])
        self.assertTrue(body.endswith(DRAFT["link"]))
        self.assertIn("shortened", out)

    def test_private(self):
        for text in ["555-0100", "42 Sample Road", "x@example.org", "PayPal: demo"]:
            out, record = self.run_sheet("APPROVE", draft=dict(DRAFT, text=text), expected=2)
            self.assertIsNone(record)
            self.assertNotIn(text, out)
            self.assertIn("Remove", out)

    def load_recipe(self):
        import posting as api
        self.api = api
        self.recipe = json.loads((ROOT / "recipes/nextdoor.json").read_text())

    def test_reject_private_fields_and_invalid_links(self):
        self.load_recipe()
        for extra in [dict(phone="hidden"), dict(photos=["../photo.jpg"]),
                      dict(link="https://example.org/?key=hidden"),
                      dict(text="See https://example.org/pay?secret=hidden"),
                      dict(text="123 Example Parkway"), dict(title="Call 555.0100")]:
            with self.assertRaises(ValueError):
                self.api.prepare(self.recipe, "item", dict(DRAFT, **extra), owner=True)

    def test_plain_limit(self):
        self.load_recipe()
        form = self.recipe["places"]["item"]
        form["limit"] = len(DRAFT["link"]) + 5
        sheet = self.api.prepare(self.recipe, "item", DRAFT, owner=True)
        self.assertEqual(sheet["text"], "Sol\n\n" + DRAFT["link"])
        form["limit"] = 1
        with self.assertRaises(ValueError):
            self.api.prepare(self.recipe, "item", DRAFT, owner=True)

    def test_owner(self):
        self.load_recipe()
        for role in [None, False, "helper", "buyer", "stranger"]:
            with self.assertRaises(PermissionError):
                self.api.prepare(self.recipe, "item", DRAFT, owner=role)

    def test_binding_and_save_failure(self):
        self.load_recipe()
        def preview(place="item", **changes):
            return self.api.prepare(self.recipe, place, dict(DRAFT, **changes), owner=True)
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "record"
            sheet = preview()
            with self.assertRaises(PermissionError):
                self.api.approve(sheet, path, owner=False)
            self.api.approve(sheet, path, owner=True)
            self.assertTrue(self.api.matches(preview(), path, owner=True))
            for other in [preview(text="Oak"), preview(price="$31"), preview(title="Chair"),
                          preview(photos=["side.jpg"]), preview("event"),
                          preview(link="https://example.org/p/2")]:
                self.assertFalse(self.api.matches(other, path, owner=True))
            with self.assertRaisesRegex(ValueError, "new file"):
                self.api.approve(other, path, owner=True)
            self.assertTrue(self.api.matches(sheet, path, owner=True))

    def test_form_only(self):
        self.load_recipe()
        recipe = dict(self.recipe, site="Notice board", places={"job":dict(
            self.recipe["places"]["item"], name="Jobs", page="https://example.org/jobs")})
        draft = dict(title="Help needed", text="Weekend shift", link="https://example.org/job")
        self.assertIn("Jobs", str(self.api.prepare(recipe, "job", draft, owner=True)))
        for key, value in [("browser", "click"), ("token", "secret"), ("page", "javascript:void(0)"),
                           ("share", "unofficial"), ("source", "")]:
            with self.assertRaises(ValueError):
                self.api.prepare(dict(recipe, places={"job":dict(recipe["places"]["job"],
                                 **{key:value})}), "job", draft, owner=True)
