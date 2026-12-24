import copy
import os
import pathlib
import re
import subprocess
import sys
import tempfile
import unittest

from automerge import blocker
from risk import CHECKS, checks, classify, parse

ROOT = pathlib.Path(__file__).resolve().parents[2]
CSS = ("frontend/src/styles/index.css", "M", 1, 2, "@@ -1,2 +1 @@\n-a\n-b\n+  color: red;")
sys.path.insert(0, str(ROOT / "ops"))
from tell import STEP, told  # noqa: E402


def git(where, *args):
    subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@example.invalid", *args], cwd=where, check=True, capture_output=True)


class Risk(unittest.TestCase):
    def level(self, *files):
        return classify([f if len(f) == 5 else (*f, "") for f in files])[0]

    def test_only_small_edits_of_styles_are_low(self):
        self.assertEqual(self.level(CSS), "low")
        self.assertEqual(self.level(CSS, ("frontend/src/pages/today/todayHero.css", "M", 0, 4)), "low")

    def test_anything_else_is_not_low(self):
        css = "frontend/src/a.css"
        for f in [
            # 文案是代码。
            ("frontend/src/copy/ledger.ts", "M", 0, 1),
            (css, "A", 0, 0),
            (css, "D", 0, 3),
            (css, "M", 0, 121),
            (css, "M", None, None),
            (css, "M", 2, 0, "@@ -0,0 +1 @@\n+a"),
            (css, "M", 1, 0, None),
            ("frontend/src/../a.css.ts", "M", 0, 1),
            ("frontend/src/pages/today/TodayPage.tsx", "M", 0, 1),
            ("frontend/package.json", "M", 0, 1),
            ("README.md", "M", 0, 1),
        ]:
            self.assertEqual(self.level(CSS, f), "normal", f)
        self.assertEqual(self.level(), "normal")

    def test_styles_that_can_fetch_are_not_low(self):
        for line in [
            "background: url(https://x.invalid/a)", "background: URL(x)", '@import "x"', "background: u\\72l(x)",
            "background: image-set('x' 1x)", "@font-face { src: local(x) }", '@plugin "x"', "@source inline(x)",
        ]:
            self.assertEqual(self.level(("frontend/src/a.css", "M", 1, 0, "@@ @@\n+" + line)), "normal", line)

    def test_hidden_characters_are_not_low(self):
        for c in "\u2028\u2029\x85\x0b\x0c\r\x1c\u200b\u202e\ufeff\0":
            patch = f"@@ @@\n+a {{ color: /* {c} */ red }}"
            self.assertEqual(self.level(("frontend/src/a.css", "M", 1, 0, patch)), "normal", repr(c))
            patch = f"@@ @@\n+a {{ background: /* {c} */ url(x) }}"
            self.assertEqual(self.level(("frontend/src/a.css", "M", 1, 0, patch)), "normal", repr(c))

    def test_real_diffs(self):
        with tempfile.TemporaryDirectory() as d:
            path = pathlib.Path(d) / "frontend/src/样式.css"
            path.parent.mkdir(parents=True)
            git(d, "init", "-q")
            for i, text in enumerate(["a {}\n", "a { color: red }\n", "a { background: url(x) }\n", "a { /* \r */ color: red }\n"]):
                path.write_bytes(text.encode())
                git(d, "add", "-A")
                git(d, "commit", "-qm", str(i))
            run = lambda a, b: subprocess.run(  # noqa: E731
                [sys.executable, str(ROOT / ".github/scripts/risk.py"), a, b], cwd=d, check=True, capture_output=True,
                text=True, env={k: v for k, v in os.environ.items() if not k.startswith("GITHUB_")},
            ).stdout.split()
            self.assertIn("risk=low", run("HEAD~3", "HEAD~2"))
            self.assertIn("frontend=true", run("HEAD~3", "HEAD~2"))
            self.assertIn("risk=normal", run("HEAD~2", "HEAD~1"))
            self.assertIn("risk=normal", run("HEAD~1", "HEAD"))

    def test_high_wins_over_everything(self):
        for path in [
            "docs/contract/openapi.yaml",
            "docs/contract/feedback-modules.json",
            "docs/contract/feedback-phrases.json",
            "backend/internal/feedback/store.go",
            "backend/internal/web/feedback_queue.go",
            "backend/internal/ledger/expenses/guard.go",
            "backend/internal/identity/app.go",
            "backend/internal/sharing/x.go",
            "backend/internal/album/heif.go",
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
            self.assertEqual(self.level(CSS, (path, "M", 1, 0)), "high", path)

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
            [("frontend/src/copy/a.ts", "M", 3, 2, ""), ("x.png", "A", None, None, "")],
        )


class AutoMerge(unittest.TestCase):
    def setUp(self):
        self.pr = {
            "number": 7, "draft": False, "base": {"ref": "main"}, "labels": [], "changed_files": 1,
            "head": {"sha": "new", "repo": {"full_name": "o/r"}}, "user": {"login": "team"},
        }
        self.files = [{"filename": CSS[0], "status": "modified", "additions": CSS[2], "deletions": CSS[3], "patch": CSS[4]}]
        self.reviews = [{"state": "APPROVED", "commit_id": "new", "user": {"login": "rev"}}]
        self.runs = [{
            "id": 1, "path": ".github/workflows/gate.yml", "event": "pull_request", "head_sha": "new",
            "conclusion": "success", "pull_requests": [{"number": 7, "base": {"ref": "main"}}],
        }]

    def why(self, team="team", reviewer="rev"):
        return blocker(self.pr, self.files, self.reviews, self.runs, team, reviewer, "o/r")

    def test_all_conditions_met(self):
        self.assertIsNone(self.why())

    def test_each_missing_condition_blocks(self):
        good = {k: copy.deepcopy(getattr(self, k)) for k in ("pr", "files", "reviews", "runs")}

        def broken(change):
            for k in ("pr", "files", "reviews", "runs"):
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
            "gate failed": lambda: self.runs[0].update(conclusion="failure"),
            "gate running": lambda: self.runs[0].update(conclusion=None),
            "gate rerun failed": lambda: self.runs.append({**good["runs"][0], "id": 2, "conclusion": "failure"}),
            "gate missing": lambda: self.runs.clear(),
            "gate of another workflow": lambda: self.runs[0].update(path=".github/workflows/x.yml"),
            "gate run by hand": lambda: self.runs[0].update(event="workflow_dispatch"),
            "gate of an old commit": lambda: self.runs[0].update(head_sha="old"),
            "gate of another PR": lambda: self.runs[0].update(pull_requests=[{"number": 8, "base": {"ref": "main"}}]),
            "gate against another base": lambda: self.runs[0].update(pull_requests=[{"number": 7, "base": {"ref": "x"}}]),
            "copy": lambda: self.files[0].update(filename="frontend/src/copy/ledger.ts"),
            "fetching style": lambda: self.files[0].update(patch="@@ @@\n+a { background: url(x) }"),
            "no patch": lambda: self.files[0].pop("patch"),
            "not reviewed": lambda: self.reviews.clear(),
            "old commit": lambda: self.reviews[0].update(commit_id="old"),
            "wrong reviewer": lambda: self.reviews[0].update(user={"login": "x"}),
            "deleted reviewer": lambda: self.reviews[0].update(user=None),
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


class Wiring(unittest.TestCase):
    """gate.yml 自己接得对不对：漏接一个，它失败了 gate 也是绿的。"""

    def setUp(self):
        self.text = (ROOT / ".github/workflows/gate.yml").read_text()
        self.jobs = re.findall(r"^  ([a-z]+):$", self.text.split("\njobs:\n")[1], re.M)

    def test_gate_waits_for_every_job(self):
        needs = re.search(r"^  gate:\n(?:    .*\n)*?    needs: \[(.*)\]", self.text, re.M).group(1).split(", ")
        self.assertEqual(sorted(needs + ["gate"]), sorted(self.jobs))
        self.assertRegex(self.text, r"\n  gate:\n    if: always\(\)\n")

    def test_every_check_is_used(self):
        for name in CHECKS:
            self.assertIn(f"if: needs.changes.outputs.{name} == 'true'", self.text)
            self.assertIn(f"{name}: ${{{{ steps.pick.outputs.{name} }}}}", self.text)
        for name in ("frontend", "backend", "ios"):
            self.assertIn(f"uses: ./.github/workflows/{name}.yml", self.text)

    def test_only_pull_requests_into_main(self):
        self.assertIn("  pull_request:\n    branches: [main]\n", self.text)


class Tell(unittest.TestCase):
    def job(self, site, conclusion, step=None):
        steps = [{"name": STEP, "conclusion": step}] if step else []
        return {"name": f"smoke ({site})", "conclusion": conclusion, "steps": steps}

    def test_once_per_outage_and_per_site(self):
        me, other = "production", "staging"
        for runs, want in [
            ([], False),
            ([[self.job(me, "success")]], False),
            ([[self.job(me, "failure", "success")]], True),
            # 没发出去的要再试。
            ([[self.job(me, "failure", "failure")]], False),
            # 另一个站一直坏着，不影响这个站。
            ([[self.job(me, "success"), self.job(other, "failure", "success")]], False),
            # 取消的运行不算，接着往前看。
            ([[self.job(me, "cancelled")], [self.job(me, "failure", "success")]], True),
            # 好过之后又坏了。
            ([[self.job(me, "success")], [self.job(me, "failure", "success")]], False),
        ]:
            self.assertEqual(told(runs, f"smoke ({me})"), want, runs)


if __name__ == "__main__":
    unittest.main()
