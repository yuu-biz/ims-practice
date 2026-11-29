#!/usr/bin/env python3
"""Tests of the rules that choose the jobs of the CI for a change.

    python3 -m unittest discover -s scripts -p "*_test.py"

Most tests give the rules the paths of a change of one kind, in a small
tree that holds what the rules read, and compare the jobs of
.github/workflows/ci.yml that would then start with those that must.
"""

import os
import re
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

import ci_changes

REPOSITORY = Path(__file__).resolve().parent.parent
WORKFLOW = REPOSITORY / ".github/workflows/ci.yml"
SCRIPT = Path(__file__).resolve().with_name("ci_changes.py")

# The jobs that start on every change, and the one that sums them up.
ALWAYS = {"changes", "docs", "all-passed"}

# A tree with a file of each kind that the rules tell apart.
TREE = {
    "go.mod": "module example.invalid/ims\n",
    "internal/oam/oam.go": "package oam\n",
    "internal/oam/nodes_test.go": "package oam\n",
    "internal/kvstore/kvstore.go": "package kvstore\n",
    "internal/kvstore/valkey_test.go": "package kvstore\n",
    "internal/kvstore/storetest/storetest.go": "package storetest\n",
    "internal/sip/message.go": "package sip\n",
    "internal/sip/message_test.go": "package sip\n",
    "internal/sdp/sdp.go": "package sdp\n",
    "internal/scscf/scscf.go": "package scscf\n",
    "internal/scscf/scscf_test.go": "package scscf\n",
    "internal/amr/amr.go": "package amr\n",
    "internal/amr/testdata/tone.amr": "#!AMR\n",
    "internal/ue/speech.go": "package ue\n\n//go:embed testdata/tone.amr\nvar tone []byte\n",
    "internal/ue/testdata/tone.amr": "#!AMR\n",
    "web/lab/src/ladder.ts": "export {};\n",
    "web/lab/src/main.ts": "export {};\n",
    "web/oam/src/main.ts": "export {};\n",
    "deploy/cloud/aws/network.tf": "",
    "deploy/k8s/base/pcscf.yaml": "",
    "docs/book/units.yaml": "units:\n  - tests:\n      - internal/scscf/scscf_test.go:TestRegistrationWithSIPDigest\n",
    "docs/book/en/observing.md": "[web/lab/src/ladder.ts](../../../web/lab/src/ladder.ts)\n",
    "slides/decks/en/01-overview.md": "# Overview\n",
}


def jobs(text):
    """The jobs of a workflow: each name with its needs and its if."""
    body = text[text.index("\njobs:\n"):]
    found = {}
    for name, job in re.findall(r"^  ([\w-]+):\n(.*?)(?=^  [\w-]+:\n|\Z)", body, re.M | re.S):
        needs = re.search(r"^    needs: (.*)$", job, re.M)
        needs = re.findall(r"[\w-]+", needs.group(1)) if needs else []
        condition = re.search(r"^    if: (.*)$", job, re.M)
        found[name] = (needs, condition.group(1) if condition else None, job)
    return found


ATOMS = [
    (re.compile(r"^needs\.changes\.outputs\.(\w+) == '([^']*)'$"), lambda o, m: o[m[1]] == m[2]),
    (re.compile(r"^needs\.changes\.outputs\.(\w+) != '([^']*)'$"), lambda o, m: o[m[1]] != m[2]),
    (re.compile(r"^contains\(needs\.changes\.outputs\.(\w+), '([^']*)'\)$"), lambda o, m: m[2] in o[m[1]]),
]


def holds(condition, outputs):
    """Whether the if of a job holds for the outputs of the changes job.
    It reads the forms that ci.yml uses, || of && of comparisons, and
    fails on any other, so that a condition it cannot read is never
    taken as true or false in silence."""
    if condition is None or condition == "always()":
        return True
    alternatives = []
    for alternative in condition.split(" || "):
        terms = []
        for atom in alternative.split(" && "):
            for pattern, value in ATOMS:
                m = pattern.match(atom.strip())
                if m:
                    terms.append(value(outputs, m))
                    break
            else:
                raise ValueError(f"a condition that the test cannot read: {atom!r}")
        alternatives.append(all(terms))
    return any(alternatives)


def started(outputs, workflow=None):
    """The jobs of ci.yml that start for the outputs: a job starts when
    its if holds and each job it needs started, as on GitHub, where a job
    whose need was skipped is skipped too unless its if says otherwise."""
    all_jobs = jobs((workflow or WORKFLOW).read_text(encoding="utf-8"))
    runs = {}

    def run(name):
        if name not in runs:
            needs, condition, _ = all_jobs[name]
            if condition == "always()":
                runs[name] = True
            else:
                runs[name] = all(run(n) for n in needs) and holds(condition, outputs)
        return runs[name]

    return {name for name in all_jobs if run(name)}


class Tree(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        for name, text in TREE.items():
            path = self.root / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(text, encoding="utf-8")

    def select(self, *paths):
        return ci_changes.select(list(paths), root=self.root)

    def jobs(self, *paths):
        return started(self.select(*paths)) - ALWAYS


EVERY_JOB = started({name: "true" for name in ci_changes.OUTPUTS} | {"go_packages": "./...", "guides": " "}) - ALWAYS


class ChoosesTheJobsOfAChange(Tree):
    def test_tests_of_one_package(self):
        out = self.select("internal/oam/nodes_test.go")
        self.assertEqual(out["go_packages"], "./internal/oam")
        self.assertEqual(self.jobs("internal/oam/nodes_test.go"), {"go"})

    def test_tests_of_two_packages(self):
        out = self.select("internal/oam/nodes_test.go", "internal/sip/message_test.go")
        self.assertEqual(out["go_packages"], "./internal/oam ./internal/sip")

    def test_a_test_that_the_book_rests_on(self):
        self.assertEqual(self.jobs("internal/scscf/scscf_test.go"), {"go", "slide-tests"})
        self.assertEqual(self.select("internal/scscf/scscf_test.go")["go_packages"], "./internal/scscf")

    def test_a_test_of_a_package_that_reads_valkey(self):
        self.assertEqual(self.select("internal/kvstore/valkey_test.go")["go_packages"], "./internal/kvstore")
        self.assertEqual(self.jobs("internal/kvstore/valkey_test.go"), {"go"})
        # The go job, whichever packages it tests, has the server.
        _, _, go = jobs(WORKFLOW.read_text(encoding="utf-8"))["go"]
        self.assertIn("image: valkey/valkey:", go)
        self.assertIn("KVSTORE_VALKEY_ADDR: 127.0.0.1:6379", go)

    def test_a_package_that_only_tests_import_is_code(self):
        # Its importers are other packages, which the rules do not follow.
        self.assertEqual(self.jobs("internal/kvstore/storetest/storetest.go"), EVERY_JOB)

    def test_testdata(self):
        self.assertEqual(self.select("internal/amr/testdata/tone.amr")["go_packages"], "./internal/amr")
        self.assertEqual(self.jobs("internal/amr/testdata/tone.amr"), {"go"})

    def test_testdata_that_the_package_may_embed(self):
        self.assertEqual(self.jobs("internal/ue/testdata/tone.amr"), EVERY_JOB)

    def test_the_tests_of_a_package_that_is_gone(self):
        out = self.select("internal/gone/gone_test.go")
        self.assertEqual(out["go_packages"], "")
        self.assertEqual(self.jobs("internal/gone/gone_test.go"), set())

    def test_the_lab_ui(self):
        self.assertEqual(self.jobs("web/lab/src/main.ts"), {"web-lab", "e2e-lab"})

    def test_a_file_of_the_lab_ui_that_the_book_quotes(self):
        self.assertEqual(self.jobs("web/lab/src/ladder.ts"), {"web-lab", "e2e-lab", "slide-tests"})

    def test_the_oam_screen(self):
        self.assertEqual(self.jobs("web/oam/src/main.ts"), {"web-oam", "e2e-oam"})

    def test_opentofu(self):
        self.assertEqual(self.select("deploy/cloud/aws/network.tf")["go_packages"], "./...")
        self.assertEqual(self.jobs("deploy/cloud/aws/network.tf"), {"cloud", "go"})

    def test_kubernetes(self):
        self.assertEqual(self.jobs("deploy/k8s/base/pcscf.yaml"), {"kustomize", "go"})

    def test_a_test_of_kubernetes(self):
        self.assertEqual(self.jobs("deploy/k8s/overlays_test.go"), set())
        (self.root / "deploy/k8s/copies.go").write_text("package k8s\n", encoding="utf-8")
        self.assertEqual(self.jobs("deploy/k8s/overlays_test.go"), {"go"})

    def test_the_shared_sip_and_sdp_code(self):
        self.assertEqual(self.jobs("internal/sip/message.go"), EVERY_JOB)
        self.assertEqual(self.jobs("internal/sdp/sdp.go"), EVERY_JOB)

    def test_the_tests_of_sip(self):
        self.assertEqual(self.jobs("internal/sip/message_test.go"), {"go"})

    def test_the_modules(self):
        self.assertEqual(self.jobs("go.mod"), EVERY_JOB)
        self.assertEqual(self.jobs("go.sum"), EVERY_JOB)

    def test_a_path_that_no_rule_names(self):
        self.assertEqual(self.jobs("tools/new/thing.txt"), EVERY_JOB)
        self.assertEqual(self.jobs(".gitattributes"), EVERY_JOB)

    def test_a_scenario_and_the_ci(self):
        self.assertEqual(self.jobs("scripts/e2e-lib.sh"), EVERY_JOB)
        self.assertEqual(self.jobs("compose.yaml"), EVERY_JOB)
        self.assertEqual(self.jobs(".github/workflows/ci.yml"), EVERY_JOB)

    def test_documents(self):
        self.assertEqual(self.jobs("docs/glossary.md"), {"slide-tests"})
        self.assertEqual(self.jobs("README.md", "LICENSE"), {"slide-tests"})

    def test_slides(self):
        self.assertEqual(self.jobs("slides/decks/en/01-overview.md"), {"slide-tests"})

    def test_a_guide_that_the_test_of_compose_reads(self):
        self.assertEqual(self.jobs("docs/guide/ja/README.md"), {"slide-tests", "compose-docs"})

    def test_a_guide_whose_filters_scenarios_run(self):
        self.assertEqual(self.select("docs/guide/en/sms.md")["guides"], " sms ")
        self.assertEqual(self.jobs("docs/guide/en/sms.md"), {"slide-tests", "e2e-sms", "e2e-redundancy-registration-sms"})
        # The redundant deployment runs the MRF in the other job.
        self.assertEqual(self.jobs("docs/guide/en/mrf.md"), {"slide-tests", "e2e-mrf", "e2e-redundancy-call-mrf"})

    def test_tests_and_documents(self):
        self.assertEqual(self.jobs("internal/oam/nodes_test.go", "docs/guide/en/capture.md"),
                         {"go", "slide-tests", "compose-docs", "e2e-sms", "e2e-redundancy-registration-sms"})

    def test_code_and_anything_else(self):
        self.assertEqual(self.jobs("internal/oam/oam.go", "internal/oam/nodes_test.go", "web/lab/src/main.ts"), EVERY_JOB)

    def test_nothing(self):
        self.assertEqual(self.jobs(), EVERY_JOB)

    def test_every_job_is_every_job_but_the_ones_alone(self):
        # The jobs that run a part of the go job's tests on their own are
        # left out when the go job tests every package.
        self.assertEqual(EVERY_JOB, set(jobs(WORKFLOW.read_text(encoding="utf-8"))) - ALWAYS - {"slide-tests", "compose-docs"})


class TheWorkflow(unittest.TestCase):
    """ci.yml and the script agree on the outputs, and every job starts on
    them."""

    def setUp(self):
        self.text = WORKFLOW.read_text(encoding="utf-8")
        self.jobs = jobs(self.text)

    def test_the_outputs_of_the_changes_job(self):
        _, _, changes = self.jobs["changes"]
        declared = re.findall(r"^      (\w+): \$\{\{ steps\.diff\.outputs\.(\w+) \}\}$", changes, re.M)
        self.assertEqual([a for a, _ in declared], [b for _, b in declared])
        self.assertEqual(sorted(a for a, _ in declared), sorted(ci_changes.OUTPUTS))
        self.assertIn("python3 scripts/ci_changes.py", changes)

    def test_every_job_starts_on_the_changes_job(self):
        for name, (needs, condition, _) in self.jobs.items():
            if name in ALWAYS:
                continue
            with self.subTest(job=name):
                self.assertIn("changes", needs)
                self.assertIsNotNone(condition)
                for output in re.findall(r"needs\.changes\.outputs\.(\w+)", condition):
                    self.assertIn(output, ci_changes.OUTPUTS)
                holds(condition, {name: "" for name in ci_changes.OUTPUTS})

    def test_all_passed_needs_every_job(self):
        needs, condition, _ = self.jobs["all-passed"]
        self.assertEqual(condition, "always()")
        self.assertEqual(set(needs), set(self.jobs) - {"all-passed"})


class TheRepository(unittest.TestCase):
    """The rules on the files of this repository."""

    def test_tests_of_the_oam_alone(self):
        tests = sorted(p.relative_to(REPOSITORY).as_posix() for p in (REPOSITORY / "internal/oam").glob("*_test.go"))
        cited = ci_changes.cited(REPOSITORY)
        tests = [t for t in tests if t not in cited]
        self.assertTrue(tests)
        out = ci_changes.select(tests, root=REPOSITORY)
        self.assertEqual(out["go_packages"], "./internal/oam")
        self.assertEqual(started(out) - ALWAYS, {"go"})

    def test_a_test_that_a_unit_of_the_book_names(self):
        units = (REPOSITORY / "docs/book/units.yaml").read_text(encoding="utf-8")
        test = re.search(r"^      - ([\w/.-]+_test\.go):\w+$", units, re.M).group(1)
        out = ci_changes.select([test], root=REPOSITORY)
        self.assertEqual(out["slides"], "true")
        self.assertIn("slide-tests", started(out))


class ReadsTheDiff(unittest.TestCase):
    """The script as the changes job runs it, on a repository of its own."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.repo = tmp.name
        self.git("init", "-q", "-b", "main")
        for name in ("internal/oam/oam.go", "internal/oam/nodes_test.go"):
            self.write(name, "package oam\n")
        self.git("add", ".")
        self.git("commit", "-q", "-m", "start")
        self.base = self.git("rev-parse", "HEAD").strip()

    def git(self, *args):
        env = dict(os.environ, GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1")
        return subprocess.run(
            ["git", "-c", "user.name=test", "-c", "user.email=test@example.invalid", *args],
            cwd=self.repo, env=env, check=True, capture_output=True, text=True,
        ).stdout

    def write(self, name, text):
        path = Path(self.repo) / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")

    def run_script(self, base):
        out = subprocess.run([sys.executable, str(SCRIPT), base], cwd=self.repo, check=True, capture_output=True, text=True)
        return dict(line.split("=", 1) for line in out.stdout.splitlines()), out.stderr

    def test_a_change_of_tests(self):
        self.write("internal/oam/nodes_test.go", "package oam\n\n// changed\n")
        self.git("commit", "-q", "-am", "change a test")
        out, log = self.run_script(self.base)
        self.assertEqual(out["go_packages"], "./internal/oam")
        self.assertEqual(out["scenarios"], "false")
        self.assertIn("internal/oam/nodes_test.go: a test of ./internal/oam", log)

    def test_a_rename_counts_where_the_file_was(self):
        self.git("mv", "internal/oam/oam.go", "internal/oam/oam_test.go")
        self.git("commit", "-q", "-m", "move code into a test")
        out, _ = self.run_script(self.base)
        self.assertEqual(out["scenarios"], "true")

    def test_a_base_that_the_clone_does_not_hold(self):
        out, log = self.run_script("0" * 40)
        self.assertEqual(out["go_packages"], "./...")
        self.assertEqual(out["scenarios"], "true")
        self.assertIn("does not hold the base", log)

    def test_every_output_once(self):
        out, _ = self.run_script(self.base)
        self.assertEqual(list(out), list(ci_changes.OUTPUTS))


if __name__ == "__main__":
    unittest.main()
