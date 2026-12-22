import copy
import pathlib
import unittest

from automerge import blocker
from risk import checks, classify, parse

ROOT = pathlib.Path(__file__).resolve().parents[2]
COPY = ("frontend/src/copy/ledger.ts", "M", 3, 2)


class Risk(unittest.TestCase):
    def level(self, *files):
        return classify(list(files))[0]

    def test_only_small_edits_of_copy_and_styles_are_low(self):
        self.assertEqual(self.level(COPY, ("frontend/src/styles/index.css", "M", 10, 0)), "low")
        self.assertEqual(self.level(("frontend/src/index.css", "M", 1, 1)), "low")

    def test_anything_else_is_not_low(self):
        for f in [
            ("frontend/src/copy/ledger.ts", "A", 3, 0),
            ("frontend/src/copy/ledger.ts", "D", 0, 3),
            ("frontend/src/copy/ledger.ts", "M", 100, 21),
            ("frontend/src/copy/ledger.ts", "M", None, None),
            ("frontend/src/copy/copy.test.ts", "M", 1, 1),
            ("frontend/src/copy/deep/x.ts", "M", 1, 1),
            ("frontend/src/copy/../lib/money.ts", "M", 1, 1),
            ("frontend/src/pages/today/TodayPage.tsx", "M", 1, 1),
            ("frontend/package.json", "M", 1, 1),
            ("README.md", "M", 1, 1),
        ]:
            self.assertEqual(self.level(COPY, f), "normal", f)
        self.assertEqual(self.level(), "normal")

    def test_high_wins_over_everything(self):
        for path in [
            "docs/contract/openapi.yaml",
            "backend/internal/ledger/expenses/guard.go",
            "backend/internal/identity/app.go",
            "backend/internal/store/migrations/0020_x.up.sql",
            "backend/migrations/0020_x.up.sql",
            "frontend/src/features/ledger/engine/balances.ts",
            "ios/TravelPaper/Store/Outbox.swift",
            ".github/workflows/gate.yml",
            ".github/scripts/risk.py",
            "docker-compose.coolify.yml",
            "ops/backup/backup.sh",
            "AGENTS.md",
            "docs/process.md",
        ]:
            self.assertEqual(self.level(COPY, (path, "M", 1, 0)), "high", path)

    def test_checks(self):
        on = lambda *p: {k for k, v in checks(p).items() if v}  # noqa: E731
        self.assertEqual(on("docs/design/x.md", "README.md"), set())
        self.assertEqual(on("frontend/src/a.ts"), {"frontend", "backend"})
        self.assertEqual(on("ios/project.yml"), {"ios"})
        self.assertEqual(on("docs/contract/api.md"), {"backend"})
        self.assertEqual(on("ops/backup/backup.sh"), {"ops"})
        self.assertEqual(on("docker-compose.coolify.yml"), {"backend", "ops"})

    def test_everything_the_image_is_built_from_builds_it(self):
        inputs = ["backend/Dockerfile", "backend/Dockerfile.dockerignore", "docker-compose.coolify.yml"]
        for line in (ROOT / "backend/Dockerfile").read_text().splitlines():
            args = line.split()
            if len(args) >= 3 and args[0] == "COPY" and not args[1].startswith("--from="):
                inputs += args[1:-1]
        self.assertGreater(len(inputs), 3)
        for path in inputs:
            # 目录在 Dockerfile 里可能不带斜杠。
            inside = path if (ROOT / path).is_file() else path.rstrip("/") + "/x"
            self.assertTrue(checks([inside])["backend"], path)

    def test_quoted_names_still_run_their_checks(self):
        files = parse('1\t0\t"ios/a\\tb.swift"\n', 'M\t"ios/a\\tb.swift"\n')
        self.assertTrue(checks([f[0] for f in files])["ios"])
        self.assertEqual(classify(parse('1\t0\t"frontend/src/copy/a\\tb.ts"\n', 'M\t"frontend/src/copy/a\\tb.ts"\n'))[0], "normal")

    def test_parse(self):
        self.assertEqual(
            parse("3\t2\tfrontend/src/copy/a.ts\n-\t-\tx.png\n", "M\tfrontend/src/copy/a.ts\nA\tx.png\n"),
            [("frontend/src/copy/a.ts", "M", 3, 2), ("x.png", "A", None, None)],
        )


class AutoMerge(unittest.TestCase):
    def setUp(self):
        self.pr = {
            "draft": False, "base": {"ref": "main"}, "labels": [], "changed_files": 1,
            "head": {"sha": "new", "repo": {"full_name": "o/r"}}, "user": {"login": "team"},
        }
        self.files = [{"filename": COPY[0], "status": "modified", "additions": 1, "deletions": 1}]
        self.reviews = [{"state": "APPROVED", "commit_id": "new", "user": {"login": "rev"}}]
        self.gates = [{"id": 1, "name": "gate", "conclusion": "success", "app": {"slug": "github-actions"}}]

    def why(self, team="team", reviewer="rev"):
        return blocker(self.pr, self.files, self.reviews, self.gates, team, reviewer, "o/r")

    def test_all_conditions_met(self):
        self.assertIsNone(self.why())

    def test_each_missing_condition_blocks(self):
        good = {k: copy.deepcopy(getattr(self, k)) for k in ("pr", "files", "reviews", "gates")}

        def broken(change):
            for k in ("pr", "files", "reviews", "gates"):
                setattr(self, k, copy.deepcopy(good[k]))
            change()
            return self.why()

        review = lambda **kw: self.reviews.append({**good["reviews"][0], **kw})  # noqa: E731
        cases = {
            "draft": lambda: self.pr.update(draft=True),
            "other base": lambda: self.pr["base"].update(ref="x"),
            "fork": lambda: self.pr["head"].update(repo={"full_name": "evil/r"}),
            "deleted fork": lambda: self.pr["head"].update(repo=None),
            "other author": lambda: self.pr.update(user={"login": "someone"}),
            "hold": lambda: self.pr.update(labels=[{"name": "hold"}]),
            "code": lambda: self.files[0].update(filename="frontend/src/a.ts"),
            "renamed": lambda: self.files[0].update(status="renamed"),
            "partial list": lambda: self.pr.update(changed_files=2),
            "gate failed": lambda: self.gates[0].update(conclusion="failure"),
            "gate rerun failed": lambda: self.gates.append({**good["gates"][0], "id": 2, "conclusion": "failure"}),
            "gate missing": lambda: self.gates.clear(),
            "forged gate": lambda: self.gates[0].update(app={"slug": "other"}),
            "not reviewed": lambda: self.reviews.clear(),
            "old commit": lambda: self.reviews[0].update(commit_id="old"),
            "wrong reviewer": lambda: self.reviews[0].update(user={"login": "x"}),
            "dismissed": lambda: review(state="DISMISSED"),
            "changes requested later": lambda: review(state="CHANGES_REQUESTED"),
            "changes requested by another": lambda: review(state="CHANGES_REQUESTED", user={"login": "owner"}),
        }
        for name, change in cases.items():
            self.assertIsNotNone(broken(change), name)

    def test_unset_or_shared_accounts_never_merge(self):
        self.assertIsNotNone(self.why(team=""))
        self.assertIsNotNone(self.why(reviewer=""))
        self.assertIsNotNone(self.why(team="team", reviewer="team"))


if __name__ == "__main__":
    unittest.main()
