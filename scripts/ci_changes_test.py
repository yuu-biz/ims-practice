#!/usr/bin/env python3
"""Tests of the rules that choose the jobs of the CI for a change.

    python3 -m unittest discover -s scripts -p "*_test.py"

Most tests give the rules the paths of a change of one kind, in a small
tree that holds what the rules read, and compare the jobs of
.github/workflows/ci.yml that would then start with those that must.
Others hold ci.yml, the rules and the map of the end-to-end scenarios
to one another, so that a job or a scenario added without its rule
fails here, and give --explain a change of each kind in this
repository.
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


# The tests read ci.yml as the rules read it.
jobs = ci_changes.jobs
holds = ci_changes.holds
started = ci_changes.started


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

    def test_the_video_kit(self):
        self.assertEqual(self.jobs("video/src/timeline.ts"), {"video"})
        self.assertEqual(self.jobs("video/package-lock.json"), {"video"})
        self.assertEqual(self.jobs("video/README.md"), {"slide-tests"})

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

    # A job that reads no output, or an output that no job reads, is a
    # job or a rule that was added without the other, and all-passed
    # would not notice: the job would run on every change or on none.
    def test_every_job_reads_an_output_of_the_changes_job(self):
        for name, (_, condition, _) in self.jobs.items():
            if name in ALWAYS:
                continue
            with self.subTest(job=name):
                self.assertRegex(condition, r"needs\.changes\.outputs\.\w+")

    def test_every_output_is_read_by_a_job(self):
        read = set()
        for name, (_, condition, body) in self.jobs.items():
            if name != "changes":
                read.update(re.findall(r"needs\.changes\.outputs\.(\w+)", body))
        self.assertEqual(set(ci_changes.OUTPUTS) - read, set())

    def test_every_job_runs_here_or_with_docker(self):
        scenarios = ci_changes.Scenarios(REPOSITORY)
        alone = set(self.jobs) - ci_changes.BOOKKEEPING
        self.assertEqual(alone - set(ci_changes.LOCAL) - set(scenarios.jobs), set())
        self.assertEqual(set(ci_changes.LOCAL) - set(self.jobs), set())
        self.assertEqual(set(ci_changes.LOCAL) & set(scenarios.jobs), set())

    def test_the_variables_and_services_of_a_job_are_set_up_here(self):
        # A job of LOCAL whose variables or services were left out here
        # would give commands that skip what the job tests.
        for name in ci_changes.LOCAL:
            _, _, body = self.jobs[name]
            env = {n: v for n, v in re.findall(r"^      (\w+): (.*)$", re.search(r"^    env:\n((?:      .*\n)+)", body, re.M).group(1), re.M)
                   if "${{" not in v} if "\n    env:\n" in body else {}
            before, after = ci_changes.set_up(name, body)
            with self.subTest(job=name):
                self.assertEqual(set(env) - set(ci_changes.JOB_ENV), set())
                for variable, value in env.items():
                    value = value.strip('"')
                    if ci_changes.JOB_ENV[variable][0]:
                        self.assertIn(f"{variable}={value}", next(l for l in before if l.startswith("export ")))
                    self.assertIn(f"# {variable}={value}: {ci_changes.JOB_ENV[variable][1]}", before)
                for image in re.findall(r"^        image: (\S+)$", body, re.M):
                    self.assertTrue(any(l.startswith("docker run ") and f" {image}" in l for l in before), image)
                    self.assertTrue(after)

    def test_the_go_job_has_its_valkey_and_xmllint_here(self):
        plan = explained("internal/kvstore/valkey_test.go")
        _, _, go = self.jobs["go"]
        image = re.search(r"^        image: (\S+)$", go, re.M).group(1)
        here = plan["here"]
        start = next(i for i, l in enumerate(here) if l.startswith("docker run "))
        self.assertIn(f"-p 6379:6379 {image}", here[start])
        self.assertIn("export KVSTORE_VALKEY_ADDR=127.0.0.1:6379 PPTX_XMLLINT=xmllint", here)
        test = here.index("CGO_ENABLED=1 GOTOOLCHAIN=auto go test -race -timeout 500s ./internal/kvstore")
        self.assertLess(start, test)
        self.assertTrue(here[test + 1].startswith("docker rm -f "))

    def test_the_end_to_end_jobs_run_no_script_of_their_own(self):
        # A check written into ci.yml between the scenarios would run in
        # the CI alone; it belongs in a script under scripts/.
        for name, (_, _, body) in self.jobs.items():
            steps = [(n, r) for n, r, always in ci_changes.job_steps(body) if r is not None and not always]
            if not any(r.startswith("scripts/e2e-") for _, r in steps):
                continue
            with self.subTest(job=name):
                self.assertEqual([n for n, r in steps if "\n" in r], [])
                for _, r in steps:
                    for script in re.findall(r"^(scripts/\S+\.sh)\b", r):
                        self.assertTrue(os.access(REPOSITORY / script, os.X_OK), script)

    def test_the_commands_of_the_docs_job_run_here(self):
        _, _, docs = self.jobs["docs"]
        commands = ci_changes.docs_commands(docs, "origin/main")
        self.assertEqual(len(commands), len(re.findall(r"run: python ", docs)))
        for command in commands:
            self.assertNotIn("$", command)
        self.assertIn("python3 scripts/check_commit_messages.py origin/main", commands)


class TheScenarios(unittest.TestCase):
    """The map of what the capture of each end-to-end job shows holds to
    the scripts, the nodes and ci.yml."""

    def setUp(self):
        self.scenarios = ci_changes.Scenarios(REPOSITORY)
        self.scripts = sorted(p.relative_to(REPOSITORY).as_posix() for p in (REPOSITORY / "scripts").glob("e2e-*.sh"))

    def sourced(self):
        return {s for f in self.scripts
                for s in re.findall(r"^\. (scripts/e2e-[\w-]+\.sh)$", (REPOSITORY / f).read_text(encoding="utf-8"), re.M)}

    def test_every_scenario_has_its_nodes(self):
        scenarios = {ci_changes.scenario(s) for s in self.scripts if s not in self.sourced()}
        self.assertEqual(scenarios, set(ci_changes.SCENARIOS))

    def test_a_job_runs_every_scenario(self):
        run = {s for job in self.scenarios.jobs.values() for s in job["scripts"]}
        self.assertEqual(set(self.scripts) - run, set())

    def test_the_names_are_nodes_or_packages(self):
        for scenario, names in ci_changes.SCENARIOS.items():
            for name in names:
                with self.subTest(scenario=scenario, name=name):
                    if "/" in name:
                        self.assertIn(name, self.scenarios.graph)
                    else:
                        self.assertIn(name, ci_changes.NODES)
        for node, packages in ci_changes.NODES.items():
            for package in packages:
                with self.subTest(node=node, package=package):
                    self.assertIn(package, self.scenarios.graph)
        for prefix in ci_changes.NODE_FILES:
            self.assertTrue((REPOSITORY / prefix).is_dir(), prefix)

    def test_the_files_of_the_nodes(self):
        for f in sorted((REPOSITORY / "deploy/compose").glob("*.yaml")):
            with self.subTest(file=f.name):
                self.assertIn(f.stem, ci_changes.NODES)

    def test_every_job_that_keeps_a_capture_names_it(self):
        for name, job in self.scenarios.jobs.items():
            with self.subTest(job=name):
                if name == "e2e-fault":
                    self.assertIsNone(job["capture"])
                else:
                    self.assertTrue(job["capture"].endswith("-capture"), job["capture"])

    def test_no_capture_of_a_job_that_does_not_start(self):
        # Every package of the repository, and a file of every deployment
        # and every script: what the captures bring in, the CI starts.
        paths = [f"{p}/x.go" for p in self.scenarios.graph]
        paths += [s for s in self.scripts]
        paths += [f"{d}x.yaml" for job in self.scenarios.jobs.values() for d in job["deployments"]]
        paths += [f"deploy/compose/{n}.yaml" for n in ci_changes.NODES] + list(ci_changes.NODE_FILES)
        for path in paths:
            with self.subTest(path=path):
                touched, _ = self.scenarios.touched(path)
                self.assertEqual(touched - started(ci_changes.select([path], root=REPOSITORY)), set())


def explained(*paths):
    return ci_changes.explain(list(paths), "origin/main", root=REPOSITORY)


class ExplainsAChange(unittest.TestCase):
    """The one decision of a change of each kind, as --explain prints it:
    the jobs of the CI, the commands here and the captures to read."""

    def assertSameDecision(self, plan, *paths):
        self.assertEqual(set(plan["start"]), started(ci_changes.select(list(paths), root=REPOSITORY)))
        self.assertEqual(plan["missed"], [])

    def test_tests_of_one_package(self):
        tests = sorted(p.relative_to(REPOSITORY).as_posix() for p in (REPOSITORY / "internal/oam").glob("*_test.go"))
        test = next(t for t in tests if t not in ci_changes.cited(REPOSITORY))
        plan = explained(test)
        self.assertSameDecision(plan, test)
        self.assertEqual(set(plan["start"]) - ALWAYS, {"go"})
        self.assertIn("CGO_ENABLED=1 GOTOOLCHAIN=auto go test -race -timeout 500s ./internal/oam", plan["here"])
        self.assertNotIn("GOTOOLCHAIN=auto go build ./...", plan["here"])
        self.assertEqual(plan["docker"], [])
        self.assertEqual(plan["captures"], {})
        self.assertEqual(plan["workflows"], {"kind": False, "slides": False})

    def test_the_shared_sip_code(self):
        plan = explained("internal/sip/message.go")
        self.assertSameDecision(plan, "internal/sip/message.go")
        self.assertIn("CGO_ENABLED=1 GOTOOLCHAIN=auto go test -race -timeout 500s ./...", plan["here"])
        self.assertIn("scripts/e2e-sms.sh", plan["docker"])
        # Every node speaks SIP or runs a package that does.
        self.assertEqual(set(plan["captures"]), set(ci_changes.Scenarios(REPOSITORY).jobs))
        self.assertTrue(plan["workflows"]["kind"])

    def test_the_code_of_one_node(self):
        plan = explained("internal/ipsmgw/ipsmgw.go")
        self.assertSameDecision(plan, "internal/ipsmgw/ipsmgw.go")
        captures = {capture for capture, _ in plan["captures"].values()}
        self.assertIn("sms-capture", captures)
        self.assertIn("registration-capture", captures)
        self.assertNotIn("mrf-capture", captures)
        plan = explained("internal/mrfc/mrfc.go")
        captures = {capture for capture, _ in plan["captures"].values()}
        self.assertIn("mrf-capture", captures)
        self.assertNotIn("sms-capture", captures)

    def test_the_book(self):
        plan = explained("docs/book/en/README.md")
        self.assertSameDecision(plan, "docs/book/en/README.md")
        self.assertEqual(set(plan["start"]) - ALWAYS, {"slide-tests"})
        self.assertIn("(cd slides && GOTOOLCHAIN=auto go run ./cmd/slides check)", plan["here"])
        self.assertEqual(plan["docker"], [])
        self.assertEqual(plan["captures"], {})
        self.assertEqual(plan["workflows"], {"kind": False, "slides": True})

    def test_a_guide_whose_filters_scenarios_run(self):
        plan = explained("docs/guide/en/sms.md")
        self.assertSameDecision(plan, "docs/guide/en/sms.md")
        self.assertEqual(set(plan["start"]) - ALWAYS, {"slide-tests", "e2e-sms", "e2e-redundancy-registration-sms"})
        redundancy = "COMPOSE_FILE=compose.yaml:deploy/redundancy/redundancy.yaml COMPOSE_PATH_SEPARATOR=: "
        self.assertEqual(plan["docker"], [
            "scripts/e2e-sms.sh",
            redundancy + "scripts/e2e-registration.sh",
            # The check that the S-CSCF keeps its registrations in the
            # store, without which a role on its own memory would pass.
            redundancy + "scripts/redundancy-scscf-store.sh",
            redundancy + "scripts/redundancy-built-once.sh",
            redundancy + "docker compose --profile ue down -v --remove-orphans",
            redundancy + "scripts/e2e-sms.sh",
        ])
        self.assertEqual(plan["ci_only"], [])
        self.assertEqual({capture for capture, _ in plan["captures"].values()},
                         {"sms-capture", "redundancy-registration-sms-capture"})

    def test_a_path_that_no_rule_names(self):
        plan = explained("tools/new/thing.txt")
        self.assertSameDecision(plan, "tools/new/thing.txt")
        self.assertEqual(set(plan["start"]) - ALWAYS, EVERY_JOB)
        self.assertEqual(set(plan["captures"]), set(ci_changes.Scenarios(REPOSITORY).jobs))

    def test_a_deployment_that_one_scenario_reads(self):
        plan = explained("deploy/h248/h248.yaml")
        self.assertEqual(set(plan["captures"]), {"e2e-h248"})

    def test_a_package_that_no_node_runs(self):
        graph = ci_changes.import_graph(REPOSITORY)
        run = set().union(*(ci_changes.closure(graph, [b]) for b in ("cmd/ims", "cmd/ue", "cmd/oss")))
        alone = sorted(p for p in graph if p.startswith("internal/") and p not in run)
        self.assertTrue(alone)
        self.assertEqual(explained(f"{alone[0]}/x.go")["captures"], {})


    def test_a_capture_of_a_job_that_does_not_start(self):
        # A job of a scenario whose if leaves out a change of code that
        # its capture shows.
        text = WORKFLOW.read_text(encoding="utf-8")
        condition = "    if: needs.changes.outputs.scenarios == 'true' || contains(needs.changes.outputs.guides, ' sms ') || contains(needs.changes.outputs.guides, ' capture ')\n"
        start = text.index("  e2e-sms:\n")
        self.assertIn(condition, text[start:])
        text = text[:start] + text[start:].replace(condition, "    if: needs.changes.outputs.scenarios != 'true'\n", 1)
        with tempfile.TemporaryDirectory() as tmp:
            workflow = Path(tmp) / "ci.yml"
            workflow.write_text(text, encoding="utf-8")
            plan = ci_changes.explain(["internal/ipsmgw/ipsmgw.go"], "origin/main", root=REPOSITORY, workflow=workflow)
        self.assertEqual([job for job, _ in plan["missed"]], ["e2e-sms"])


class TheWorkflowsOfTheirOwnPaths(unittest.TestCase):
    def test_filters(self):
        self.assertTrue(ci_changes.glob_pattern("deploy/k8s/**").match("deploy/k8s/base/a.yaml"))
        self.assertTrue(ci_changes.glob_pattern("!**/*.md".lstrip("!")).match("README.md"))
        self.assertTrue(ci_changes.glob_pattern("**/*_test.go").match("internal/sip/a_test.go"))
        self.assertFalse(ci_changes.glob_pattern("internal/*").match("internal/sip/a.go"))

    def test_kind(self):
        self.assertTrue(ci_changes.triggered("kind", ["internal/sip/message.go"]))
        self.assertFalse(ci_changes.triggered("kind", ["internal/sip/message_test.go"]))
        self.assertFalse(ci_changes.triggered("kind", ["internal/sip/README.md"]))
        self.assertTrue(ci_changes.triggered("kind", ["internal/sip/README.md", "deploy/k8s/base/pcscf.yaml"]))

    def test_slides(self):
        self.assertTrue(ci_changes.triggered("slides", ["docs/book/en/README.md"]))
        self.assertFalse(ci_changes.triggered("slides", ["internal/sip/message.go"]))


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

    def test_explain_reads_the_working_tree(self):
        self.write("internal/oam/nodes_test.go", "package oam\n\n// changed\n")
        self.write("internal/oam/new_test.go", "package oam\n")
        out = subprocess.run([sys.executable, str(SCRIPT), "--explain", self.base],
                             cwd=self.repo, check=True, capture_output=True, text=True).stdout
        self.assertIn("internal/oam/new_test.go: a test of ./internal/oam", out)
        self.assertIn("internal/oam/nodes_test.go: a test of ./internal/oam", out)
        self.assertIn("go test -race -timeout 500s ./internal/oam", out)

    def test_every_output_once(self):
        out, _ = self.run_script(self.base)
        self.assertEqual(list(out), list(ci_changes.OUTPUTS))


if __name__ == "__main__":
    unittest.main()
