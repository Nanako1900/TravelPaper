"""Check both feedback registries on every PR, including client-only moves."""
from collections import Counter
import json
from pathlib import Path
import re
import unittest

ROOT = Path(__file__).resolve().parents[2]
CONTRACT = ROOT / "docs/contract"
CODE = r"[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*"


def swift_name(code):
    first, *rest = re.split(r"[._]", code)
    return first + "".join(word.capitalize() for word in rest)


def client_codes(root, extension, pattern):
    names = set()
    for path in (ROOT / root).rglob(extension):
        if ".test." in path.name or ".spec." in path.name:
            continue
        contents = path.read_text(encoding="utf-8")
        names.update(re.findall(pattern, contents))
    return names


class FeedbackContract(unittest.TestCase):
    def registry(self, name, keys):
        rows = json.loads((CONTRACT / f"feedback-{name}.json").read_text(encoding="utf-8"))
        self.assertTrue(rows)
        self.assertEqual(len(rows), len({row["code"] for row in rows}))
        for row in rows:
            self.assertEqual(set(row), set(keys), row)
            self.assertRegex(row["code"], "^" + CODE + "$")
        return rows

    def test_phrases(self):
        for row in self.registry("phrases", ["code", "text", "status"]):
            self.assertIn(row["status"], ("asking", "declined"))
            self.assertTrue(0 < len(row["text"].strip()) <= 300)

    def test_modules(self):
        modules = self.registry("modules", ["code", "name", "page", "ios", "web", "state"])
        codes = {row["code"] for row in modules}
        swift = {swift_name(code): code for code in codes}
        self.assertEqual(len(swift), len(codes))
        for page, count in Counter(row["page"] for row in modules if row["state"] != "retired").items():
            self.assertTrue(2 <= count <= 6, page)
        for row in modules:
            self.assertTrue(row["name"].strip(), row)
            self.assertEqual(row["page"], row["code"].split(".")[0])
            self.assertIn(row["state"], ("planned", "active", "retired"))
            self.assertTrue(row["web"] or row["ios"], row)
            for client, prefix in (("web", "frontend/src"), ("ios", "ios/TravelPaper")):
                self.assertIsInstance(row[client], list)
                for name in row[client]:
                    path = (ROOT / name).resolve()
                    self.assertTrue(path.is_file() and path.is_relative_to(ROOT / prefix), name)
                    self.assertEqual(path.relative_to(ROOT).as_posix(), name)
        web = client_codes("frontend/src", "*.tsx", r"""data-feedback\s*=\s*\{?\s*['"]([^'"]*)['"]""")
        ios = client_codes("ios/TravelPaper", "*.swift", r"\.feedbackModule\(\s*\.(\w+)")
        self.assertFalse(web - codes, web - codes)
        self.assertFalse(ios - swift.keys(), ios - swift.keys())
        used = web | {swift[name] for name in ios}
        for row in modules:
            if row["state"] != "retired":
                self.assertEqual(row["state"] == "active", row["code"] in used, row["code"])
