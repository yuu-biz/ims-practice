#!/usr/bin/env python3
"""Choose the jobs of the CI that a change can break.

The "changes" job of .github/workflows/ci.yml runs this script on the
files that differ between the base of the run and its HEAD, and each
other job starts on what the script prints. all-passed counts a job
that did not start as passed, so a job left out by mistake would not
fail anything: a path that no rule below names runs every job.

    python3 scripts/ci_changes.py BASE
    python3 scripts/ci_changes.py --files PATH...
    python3 scripts/ci_changes.py --explain [BASE]
    python3 scripts/ci_changes.py --explain --files PATH...

The first form reads the paths of "git diff --name-only --no-renames
BASE HEAD"; a BASE that the clone does not hold runs every job. A
rename lists both paths, so that a file moved out of a place still
counts where it was. The output is one NAME=VALUE per line, as
GITHUB_OUTPUT takes them; the reason for each path goes to stderr.

  go_packages   the Go packages that the go job builds, vets and tests
                with -race: "./..." for all, a list of "./dir", or empty
                for none
  slides        "true" when the tests of the slide generator must run.
                The go job runs them with ./...; otherwise the
                slide-tests job runs them alone.
  compose_docs  "true" when a guide changed whose tables the test of
                deploy/compose compares with compose.yaml
  guides        the English guides that changed and whose display
                filters an end-to-end script runs, each name between
                spaces, as " sms mrf "
  scenarios     "true" when every end-to-end job of Compose runs
  web_lab       "true" when the web-lab job and e2e-lab run
  web_oam       "true" when the web-oam job and e2e-oam run
  cloud         "true" when the cloud job runs
  kustomize     "true" when the kustomize job runs

The rules, of which the first that matches a path applies:

  slides/     the tests of the slide generator. Its packages import no
              other package of the repository, and none imports them.
  Go tests    a _test.go file, or a file under a testdata directory: the
              go job for the package of its directory, and nothing that
              builds an image. The go tool compiles a _test.go file only
              into the test of its own package, and a package reads its
              testdata by a path relative to itself. A testdata file
              that a file of the package may embed is code instead.
  documents   .md, docs/, the licence files: the tests of the slide
              generator, which read the book, the decks and the files
              they link to. Some guides also start the test of
              deploy/compose or the end-to-end jobs that run their
              filters.
  web/lab/    the web-lab job, and e2e-lab, the scenario that reads the
              page that the image serves from these files. The Go
              build embeds the placeholder in internal/lab/web, and no
              Go test reads web/.
  web/oam/    the same for the OAM screen: web-oam and e2e-oam.
  video/      the video kit, other than its .md files: the video job.
              The kit imports nothing from the rest of the repository,
              and nothing imports it.
  deploy/cloud/
              the cloud job, and every Go package: the tests of
              deploy/k8s compare the manifests with these files, and
              other tests read files under deploy/ by their paths.
  deploy/k8s/ the kustomize job, and every Go package, for the same
              reason. Kustomize reads nothing outside deploy/k8s, and
              no Compose file or end-to-end script reads deploy/k8s.
              The kind workflow chooses for itself, by its paths.
  anything else, such as cmd/, internal/, go.mod, compose.yaml, the
              Dockerfile, scripts/ or .github/: every job.

Last, a path that the book or a deck names, such as a test that a unit
of docs/book/units.yaml rests on or a file that a chapter quotes, also
runs the tests of the slide generator, which check that what they name
is still there.

The --explain forms are for the one who makes the change. They take
the same decision, and print what it means: the jobs of ci.yml that
start and those that do not, whether the workflows that choose by their
own paths (kind, slides) start, the commands that run here what those
jobs run, the end-to-end scripts, which need Docker, and the captures
whose signals the change can change, with the path that brings each in.
BASE is origin/main when it is left out, and the paths are those that
differ between its merge base with HEAD and the working tree, with the
files that git does not track yet: what the pull request will hold
once they are committed.

The captures are those of the end-to-end jobs. A path of code brings
in the jobs whose scripts read the signals of a node that runs it
(NODES and SCENARIOS below say which); a script or a file of a
deployment that only some jobs read brings in theirs; a package that
only cmd/ims imports, and a path that no rule ties to some scenarios,
bring in every job. A test or a document brings in none, but a guide
whose display filters some jobs run against their captures brings in
those jobs. A job brought in that the CI does not start is printed as
missed by the rules.
"""

import os
import re
import shlex
import subprocess
import sys
from pathlib import Path, PurePosixPath

DOCUMENTS = re.compile(r"\.md$|^docs/|^LICENSE|^NOTICE$")
# The guides whose tables deploy/compose/guides_test.go reads.
COMPOSE_GUIDES = re.compile(r"^docs/guide/(en|ja)/(capture|README)\.md$")
# The English guides whose display filters an end-to-end script runs
# (scripts/guide_filters.py --check holds this list to the scripts).
SCENARIO_GUIDES = re.compile(r"^docs/guide/en/(capture|interconnect|mmtel|mrf|oss|sms|trace|volte)\.md$")
# What the tests of the slide generator read and check that the paths it
# names exist.
CITING = ("docs/book", "slides/decks")
# The kit that renders explainer videos, with its own Node project.
VIDEO_KIT = "video/"

OUTPUTS = ("go_packages", "slides", "compose_docs", "guides", "scenarios", "web_lab", "web_oam", "cloud", "kustomize", "video")
ALL_PACKAGES = "./..."


class Selection:
    """What a set of paths runs, built up one path at a time."""

    def __init__(self):
        self.packages = set()
        self.all_packages = False
        self.flags = set()
        self.guides = []

    def everything(self):
        self.all_packages = True
        self.flags.update({"slides", "scenarios", "web_lab", "web_oam", "cloud", "kustomize", "video"})

    def outputs(self):
        if self.all_packages:
            packages = ALL_PACKAGES
        else:
            packages = " ".join(sorted(self.packages))
        values = {
            "go_packages": packages,
            "guides": " " + "".join(f"{g} " for g in self.guides),
        }
        return {name: values.get(name, "true" if name in self.flags else "false") for name in OUTPUTS}


def test_package(path):
    """The directory of the Go package whose tests a _test.go file or a
    testdata file belongs to, and whether it is testdata; None for any
    other path."""
    parts = PurePosixPath(path).parts
    if "testdata" in parts[:-1]:
        return "/".join(parts[: parts.index("testdata")]), True
    if path.endswith("_test.go"):
        return "/".join(parts[:-1]), False
    return None


def go_files(root, directory):
    return sorted((root / directory).glob("*.go")) if (root / directory).is_dir() else []


def may_embed_testdata(root, directory):
    """Whether a file of the package outside its tests names testdata,
    as a go:embed directive that takes a file from it would."""
    for f in go_files(root, directory):
        if not f.name.endswith("_test.go") and "testdata" in f.read_text(encoding="utf-8", errors="replace"):
            return True
    return False


def cited(root):
    """The text of every file that the tests of the slide generator read
    the names of paths from."""
    texts = []
    for top in CITING:
        for f in sorted((root / top).rglob("*")):
            if f.is_file():
                texts.append(f.read_text(encoding="utf-8", errors="replace"))
    return "\n".join(texts)


def classify(path, root, selection):
    """Add what one path runs to the selection, and say what kind of
    change the path is and why it runs that."""
    if path.startswith("slides/"):
        selection.flags.add("slides")
        return "slides", "the slide generator"
    package = test_package(path)
    if package is not None:
        directory, testdata = package
        if testdata and may_embed_testdata(root, directory):
            selection.everything()
            return "code", f"testdata that a file of {directory} may embed: every job"
        if not go_files(root, directory):
            return "test", f"{directory} holds no Go package any more: nothing to test"
        selection.packages.add("./" + directory)
        return "test", f"a test of ./{directory}: its tests and vet"
    if DOCUMENTS.search(path):
        selection.flags.add("slides")
        reason = "a document: the tests of the slide generator"
        if COMPOSE_GUIDES.search(path):
            selection.flags.add("compose_docs")
            reason += ", and the test of deploy/compose"
        if SCENARIO_GUIDES.search(path):
            stem = PurePosixPath(path).stem
            if stem not in selection.guides:
                selection.guides.append(stem)
            reason += f", and the end-to-end jobs that run the filters of {stem}"
        return "document", reason
    if path.startswith(VIDEO_KIT):
        selection.flags.add("video")
        return "video", "the video kit: the video job"
    if path.startswith("web/lab/"):
        selection.flags.add("web_lab")
        return "web", "the Lab's web UI: web-lab and e2e-lab"
    if path.startswith("web/oam/"):
        selection.flags.add("web_oam")
        return "web", "the OAM screen: web-oam and e2e-oam"
    if path.startswith("deploy/cloud/"):
        selection.flags.add("cloud")
        selection.all_packages = True
        return "cloud", "OpenTofu: the cloud job and every Go package"
    if path.startswith("deploy/k8s/"):
        selection.flags.add("kustomize")
        selection.all_packages = True
        return "kubernetes", "Kubernetes: the kustomize job and every Go package"
    selection.everything()
    return "code", "every job"


def decide(paths, root=Path(".")):
    """The outputs for a list of changed paths, read against the tree at
    root, with the kind of each path and the reason for what it runs. An
    empty list tells nothing about what changed, so it runs every job,
    as a base that the clone does not hold does."""
    selection = Selection()
    if not paths:
        selection.everything()
        return selection.outputs(), []
    text = cited(root)
    decisions = []
    for path in paths:
        kind, reason = classify(path, root, selection)
        if path in text:
            selection.flags.add("slides")
            reason += "; the book or a deck names it: the tests of the slide generator"
        decisions.append((path, kind, reason))
    return selection.outputs(), decisions


def select(paths, root=Path("."), log=None):
    """The outputs for a list of changed paths, as decide gives them."""
    outputs, decisions = decide(paths, root)
    if log:
        if not decisions:
            print("no changed path: every job", file=log)
        for path, _, reason in decisions:
            print(f"{path}: {reason}", file=log)
    return outputs


# The workflows, read as the tests of the rules and the --explain form
# read them: which jobs start for the outputs, and what each one runs.

REPOSITORY = Path(__file__).resolve().parent.parent
WORKFLOWS = REPOSITORY / ".github/workflows"
CI = WORKFLOWS / "ci.yml"
# The workflows other than ci that choose by the paths of their trigger.
PATH_WORKFLOWS = ("kind", "slides")


def jobs(text):
    """The jobs of a workflow: each name with its needs, its if and its
    text."""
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
                raise ValueError(f"a condition that cannot be read: {atom!r}")
        alternatives.append(all(terms))
    return any(alternatives)


def started(outputs, workflow=None):
    """The jobs of ci.yml that start for the outputs: a job starts when
    its if holds and each job it needs started, as on GitHub, where a job
    whose need was skipped is skipped too unless its if says otherwise."""
    all_jobs = jobs((workflow or CI).read_text(encoding="utf-8"))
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


def nothing():
    """The outputs of a change that runs no job of its own."""
    return {name: "" if name == "go_packages" else " " if name == "guides" else "false" for name in OUTPUTS}


def glob_pattern(pattern):
    """A path filter of a workflow as a regular expression: ** crosses
    directories, * and ? do not."""
    out = ""
    i = 0
    while i < len(pattern):
        if pattern.startswith("**/", i):
            out, i = out + "(?:.*/)?", i + 3
        elif pattern.startswith("**", i):
            out, i = out + ".*", i + 2
        elif pattern[i] == "*":
            out, i = out + "[^/]*", i + 1
        elif pattern[i] == "?":
            out, i = out + "[^/]", i + 1
        else:
            out, i = out + re.escape(pattern[i]), i + 1
    return re.compile(out + r"\Z")


def triggered(workflow, paths):
    """Whether a pull request with these paths starts a workflow that
    chooses by the paths of its trigger. A path counts when the last
    filter that matches it does not start with !."""
    text = (WORKFLOWS / f"{workflow}.yml").read_text(encoding="utf-8")
    block = re.search(r"^  pull_request:\n    paths:\n((?:      - .*\n)+)", text, re.M).group(1)
    filters = [line.strip()[2:].strip('"') for line in block.splitlines()]
    for path in paths:
        counted = False
        for f in filters:
            if glob_pattern(f.lstrip("!")).match(path):
                counted = not f.startswith("!")
        if counted:
            return True
    return False


def job_env(body):
    """The variables that a job sets for all its steps, with the values
    that ci.yml writes. A value that GitHub works out (${{ ... }}) is left
    out: the commands here take its place."""
    block = re.search(r"^    env:\n((?:      .*\n)+)", body, re.M)
    env = {}
    for name, value in re.findall(r"^      (\w+): (.*)$", block.group(1), re.M) if block else []:
        value = value.strip().strip('"')
        if "${{" not in value:
            env[name] = value
    return env


def job_services(body):
    """The service containers of a job: each name with its image and the
    ports that it publishes."""
    block = re.search(r"^    services:\n((?:      .*\n)+)", body, re.M)
    services = {}
    for name, service in re.findall(r"^      (\w[\w-]*):\n((?:        .*\n)+)", block.group(1), re.M) if block else []:
        image = re.search(r"^\s+image: (\S+)$", service, re.M).group(1)
        services[name] = (image, re.findall(r"^\s+- (\d+:\d+)$", service, re.M))
    return services


def job_steps(body):
    """The steps of a job: each with its name, what it runs (None for an
    action; more than one line for a script written into ci.yml) and
    whether it runs after a failure too."""
    steps = []
    for chunk in re.split(r"^      - ", body[body.index("    steps:\n"):], flags=re.M)[1:]:
        lines = chunk.split("\n")
        name = re.search(r"(?:^|\n)(?:        )?name: (.*)", chunk)
        run = None
        for i, line in enumerate(lines):
            m = re.match(r"^(?:        )?run: (.*)$", line)
            if m:
                run = m.group(1)
                if run in ("|", ">-", ">"):
                    run = "\n".join(l.strip() for l in lines[i + 1:] if l.startswith("          "))
                break
        always = re.search(r"(?:^|\n)(?:        )?if: always\(\)", chunk) is not None
        steps.append((name.group(1) if name and run is not None else None, run, always))
    return steps


# The end-to-end scenarios and what their captures show.
#
# The nodes of the deployments, each with the packages that it runs as
# its own. A package that one of them imports is code of that node too.
# The file of a node in deploy/compose (deploy/compose/<node>.yaml, or a
# directory deploy/compose/<node>/) is that node's.
NODES = {
    "hss": ("internal/hss", "internal/kvstore/hssstore"),
    "icscf": ("internal/icscf",),
    "scscf": ("internal/scscf", "internal/kvstore/scscfstore"),
    "pcscf": ("internal/pcscf", "internal/kvstore/pcscfstore"),
    # The media relay, the MRFP and the TrGW are the same code in three
    # roles.
    "agw": ("internal/agw", "internal/kvstore/agwstore"),
    "mrfp": ("internal/agw", "internal/kvstore/agwstore"),
    "trgw": ("internal/agw", "internal/kvstore/agwstore"),
    "ipsmgw": ("internal/ipsmgw", "internal/kvstore/ipsmgwstore"),
    "sc": ("internal/sc", "internal/smsc", "internal/kvstore/scstore", "internal/kvstore/smscstore"),
    "mmtel": ("internal/mmtel", "internal/xcap", "internal/kvstore/mmtelstore"),
    "mrfc": ("internal/mrfc", "internal/kvstore/mrfcstore"),
    "epc": ("internal/epc",),
    "ibcf": ("internal/ibcf", "internal/kvstore/ibcfstore"),
    "lab": ("internal/lab",),
    "oam": ("internal/oam", "internal/kvstore/oamstore"),
    "fault": ("internal/fault",),
    "tce": ("internal/tce",),
    "dns": (),
    "ue": ("cmd/ue",),
    "oss": ("cmd/oss",),
}
# Other files of a node, which its image takes.
NODE_FILES = {"deploy/announcements/": "mrfp"}
# The binary of the image of the IMS nodes. A package that only it
# imports, such as its configuration, is code of every node.
IMS = "cmd/ims"
# For each end-to-end script, the nodes whose signals its checks read in
# the capture, from what the script does; a name with a / is a package
# that only the deployment of the script runs. A script that runs or
# sources another (". scripts/e2e-lib.sh", "scripts/e2e-call.sh") reads
# what that one reads too, and a job reads what its scripts read.
SCENARIOS = {
    "diameter": {"hss", "icscf", "scscf", "pcscf", "epc"},
    "registration": {"ue", "dns", "pcscf", "icscf", "scscf", "hss", "ipsmgw"},
    "admission": {"ue", "pcscf", "icscf", "scscf", "hss"},
    "oam": {"oam", "ue", "pcscf", "icscf", "scscf", "hss"},
    "fm": {"oss", "oam", "mrfp", "hss", "icscf", "scscf", "ipsmgw", "mmtel", "sc"},
    "call": {"ue", "dns", "pcscf", "icscf", "scscf", "hss", "mmtel", "agw"},
    "lab": {"lab", "oam", "ue", "pcscf", "icscf", "scscf", "hss", "mmtel", "agw"},
    "sms": {"ue", "pcscf", "icscf", "scscf", "hss", "ipsmgw", "sc"},
    "volte": {"ue", "epc", "pcscf", "icscf", "scscf", "hss", "mmtel", "agw", "lab"},
    "esp": {"ue", "epc", "pcscf", "icscf", "scscf", "hss", "mmtel", "agw"},
    "esp-encryption": {"ue", "epc", "pcscf", "icscf", "scscf", "hss", "mmtel", "agw"},
    "mmtel": {"ue", "pcscf", "icscf", "scscf", "hss", "mmtel", "agw", "mrfc", "mrfp"},
    "mrf": {"ue", "dns", "pcscf", "icscf", "scscf", "hss", "mmtel", "agw", "mrfc", "mrfp", "oam", "lab"},
    "interconnect": {"ue", "dns", "pcscf", "icscf", "scscf", "hss", "mmtel", "agw", "ibcf", "trgw",
                     "ipsmgw", "sc", "mrfc", "mrfp"},
    "fault": {"fault", "icscf"},
    "h248": {"pcscf", "agw", "internal/h248", "internal/h248/mediactl"},
    "observability": {"ue", "pcscf", "icscf", "scscf", "hss", "mmtel", "ipsmgw"},
    "maintenance-sip": {"ue", "pcscf", "icscf", "scscf", "hss", "mmtel", "agw", "mrfc", "mrfp"},
    "maintenance-sms": {"ue", "pcscf", "icscf", "scscf", "hss", "ipsmgw", "sc"},
    "maintenance-hss": {"ue", "hss", "icscf", "scscf", "ipsmgw", "mmtel", "sc"},
    "trace": {"oam", "tce", "lab", "ue", "pcscf", "icscf", "scscf", "mmtel", "ipsmgw"},
}
SCRIPT = re.compile(r"^\s*(?:\.\s+)?(scripts/[\w-]+\.sh)\b", re.M)
DEPLOYMENT = re.compile(r"\bdeploy/(\w+)")


def scenario(script):
    """The name of the scenario of scripts/e2e-<name>.sh, or None for
    another script."""
    stem = PurePosixPath(script).stem
    return stem[len("e2e-"):] if stem.startswith("e2e-") else None


def scripts_of(root, first):
    """The end-to-end scripts that a script runs or sources, itself
    included."""
    found, todo = [], [first]
    while todo:
        script = todo.pop(0)
        if script in found:
            continue
        found.append(script)
        path = root / script
        if path.is_file():
            todo.extend(SCRIPT.findall(path.read_text(encoding="utf-8")))
    return found


def import_graph(root):
    """The packages of the module that each package imports, outside its
    tests."""
    go_mod = root / "go.mod"
    if not go_mod.is_file():
        return {}
    module = re.search(r"^module (\S+)", go_mod.read_text(encoding="utf-8"), re.M).group(1)
    imported = re.compile(r'"' + re.escape(module) + r'/([^"]+)"')
    graph = {}
    for directory, subdirectories, files in os.walk(root):
        subdirectories[:] = [d for d in subdirectories if d not in ("testdata", "node_modules", ".git")]
        package = Path(directory).relative_to(root).as_posix()
        for f in files:
            if f.endswith(".go") and not f.endswith("_test.go"):
                text = (Path(directory) / f).read_text(encoding="utf-8", errors="replace")
                graph.setdefault(package, set()).update(imported.findall(text))
    return graph


def closure(graph, roots):
    """The packages that the roots are and import."""
    found, todo = set(), list(roots)
    while todo:
        package = todo.pop()
        if package not in found:
            found.add(package)
            todo.extend(graph.get(package, ()))
    return found


class Scenarios:
    """The end-to-end jobs of ci.yml, and the jobs whose capture a change
    of a path can change."""

    def __init__(self, root, workflow=None):
        self.root = root
        self.graph = import_graph(root)
        self.code = {node: closure(self.graph, packages) for node, packages in NODES.items()}
        self.ims = closure(self.graph, [IMS])
        self.jobs = {}
        for name, (_, _, body) in jobs((workflow or CI).read_text(encoding="utf-8")).items():
            steps = [(n, r) for n, r, always in job_steps(body) if r is not None and not always]
            if not any(re.fullmatch(r"scripts/e2e-[\w-]+\.sh", r) for _, r in steps):
                continue
            # What the job runs, in order, but for what it does after a
            # failure too: the upload of the capture and the clean-up.
            run = [r for _, r in steps if "\n" not in r]
            env = job_env(body)
            compose = env["COMPOSE_FILE"].split(env.get("COMPOSE_PATH_SEPARATOR", ":")) if "COMPOSE_FILE" in env else []
            scripts = []
            for script in (s for r in run for s in re.findall(r"^(scripts/[\w-]+\.sh)\b", r)):
                scripts += [s for s in scripts_of(root, script) if s not in scripts]
            names = set().union(*(SCENARIOS.get(scenario(s), set()) for s in scripts))
            text = " ".join(compose + [(root / s).read_text(encoding="utf-8") for s in scripts if (root / s).is_file()])
            deployments = sorted({f"deploy/{d}/" for d in DEPLOYMENT.findall(text)} - {"deploy/compose/"})
            upload = re.search(r"uses: actions/upload-artifact@\S+\n\s+with:\n\s+name: (\S+)\n(.*?)(?=\n      - |\Z)", body, re.S)
            capture = upload.group(1) if upload and "captures/" in upload.group(2) else None
            self.jobs[name] = {
                "run": run, "env": env, "compose": compose, "scripts": scripts, "names": names,
                "deployments": deployments, "capture": capture,
                "ci_only": [n or r.split("\n")[0] for n, r in steps if "\n" in r],
            }

    def every(self):
        return set(self.jobs)

    def package(self, path):
        """The Go package that a path of code belongs to: the directory of
        a .go file, or for another file under cmd/ or internal/, the
        nearest directory above it that holds Go code, which may embed
        it."""
        parts = PurePosixPath(path).parts
        if path.endswith(".go"):
            return "/".join(parts[:-1])
        if parts[0] not in ("cmd", "internal"):
            return None
        for n in range(len(parts) - 1, 0, -1):
            directory = "/".join(parts[:n])
            if directory in self.graph:
                return directory
        return None

    def touched(self, path):
        """The end-to-end jobs whose capture a change of a path of code
        can change, and why."""
        parts = PurePosixPath(path).parts
        node = next((n for prefix, n in NODE_FILES.items() if path.startswith(prefix)), None)
        if len(parts) >= 3 and parts[:2] == ("deploy", "compose") and PurePosixPath(parts[2]).stem in NODES:
            node = PurePosixPath(parts[2]).stem
        if node:
            return self.of({node}), f"a file of the node {node}"
        reading = {j for j, s in self.jobs.items() if path in s["scripts"] or any(path.startswith(d) for d in s["deployments"])}
        if reading == self.every():
            return reading, "every scenario runs it"
        if reading:
            return reading, "the scenarios whose deployment or script it is"
        package = self.package(path)
        if package is None:
            return self.every(), "no rule ties it to some scenarios: every one"
        nodes = {n for n, code in self.code.items() if package in code}
        own = {j for j, s in self.jobs.items()
               if package in closure(self.graph, [n for n in s["names"] if "/" in n])}
        if nodes or own:
            return self.of(nodes) | own, "code of " + ", ".join(sorted(nodes) + (["its deployment"] if own else []))
        if package in self.ims:
            return self.every(), f"code that {IMS} runs in every node"
        return set(), "no node of the deployments runs it"

    def of(self, nodes):
        return {j for j, s in self.jobs.items() if s["names"] & nodes}


# What each job of ci.yml runs, as commands to run here. A job missing
# from here and running no end-to-end script fails the tests of the
# rules.
GO = "GOTOOLCHAIN=auto go"
GO_TEST = f"CGO_ENABLED=1 {GO} test -race -timeout 500s"


def docs_commands(job, base):
    """The checks of the docs job, as ci.yml runs them, with the base of
    the change for the check of the commit messages."""
    commands = []
    for line in re.findall(r"^\s+(?:- )?run: python (.*)$", job, re.M):
        commands.append("python3 " + line.replace(' "$HEAD"', "").replace('"$BASE"', base))
    return commands


def go_commands(packages):
    commands = ["gofmt -l ."]
    if packages == ALL_PACKAGES:
        commands.append(f"{GO} build ./...")
    return commands + [f"{GO} vet {packages}", f"{GO_TEST} {packages}"]


def cloud_commands(job):
    directories = re.search(r"^\s+dir: \[(.*)\]$", job, re.M).group(1).split(", ")
    steps = re.findall(r"^\s+- run: (tofu .*)$", job, re.M)
    return [step.replace('"${{ matrix.dir }}"', d) for d in directories for step in steps]


LOCAL = {
    "docs": lambda outputs, job, base: docs_commands(job, base),
    "go": lambda outputs, job, base: go_commands(outputs["go_packages"]),
    "slide-tests": lambda outputs, job, base: ["gofmt -l slides", f"{GO} vet ./slides/...", f"{GO_TEST} ./slides/..."],
    "compose-docs": lambda outputs, job, base: [f"{GO} test -timeout 500s ./deploy/compose/..."],
    "web-lab": lambda outputs, job, base: ["(cd web/lab && npm ci && npm test && npm run build)"],
    "web-oam": lambda outputs, job, base: ["(cd web/oam && npm ci && npm test && npm run build)"],
    "video": lambda outputs, job, base: [f"(cd {VIDEO_KIT} && npm ci && npx tsc -p . && npm test)"],
    "cloud": lambda outputs, job, base: cloud_commands(job),
    "kustomize": lambda outputs, job, base: re.findall(r"^\s+- run: (deploy/k8s/\S+.*)$", job, re.M),
}
# The jobs that run nothing of their own.
BOOKKEEPING = {"changes", "all-passed"}
# Each variable that a job of LOCAL sets with a value of its own: whether
# the commands here need it too, and what it does for them. A variable
# that only the step installing a tool reads is printed, not exported.
JOB_ENV = {
    "KVSTORE_VALKEY_ADDR": (True, "without it, the tests of the stores against a Valkey server are skipped; "
                                  "with it, they fail when no server answers there"),
    "PPTX_XMLLINT": (True, "without it, the slide tests skip the check of the pptx against the schemas of "
                           "ECMA-376; with it, they fail when that command (libxml2-utils) is missing"),
    "TF_IN_AUTOMATION": (True, "tofu leaves out the hints meant for a person at a terminal"),
    "KUBERNETES_VERSION": (True, "the version of the schemas that check-overlays.sh checks against"),
    "TOFU_VERSION": (False, "the version of OpenTofu that the job installs"),
    "TOFU_SHA256": (False, "the checksum of that OpenTofu"),
    "KUBECTL_VERSION": (False, "the version of kubectl that the job installs"),
    "KUBECTL_SHA256": (False, "the checksum of that kubectl"),
    "KUBECONFORM_VERSION": (False, "the version of kubeconform that the job installs"),
    "KUBECONFORM_SHA256": (False, "the checksum of that kubeconform"),
}


def assignments(env):
    return " ".join(f"{name}={shlex.quote(value)}" for name, value in env.items())


def set_up(name, job):
    """What a job of LOCAL starts and sets before its commands, as
    commands here, with what each variable is for, and what stops the
    services again after them."""
    before, after = [], []
    for service, (image, ports) in job_services(job).items():
        container = f"ims-practice-ci-{name}-{service}"
        published = "".join(f" -p {p}" for p in ports)
        before.append(f"docker run -d --rm --name {container}{published} {image}"
                      f"  # the service {service} of the job; without Docker, the tests that need it are skipped")
        after.append(f"docker rm -f {container}")
    env = job_env(job)
    exported = {n: v for n, v in env.items() if JOB_ENV.get(n, (True,))[0]}
    if exported:
        before.append(f"export {assignments(exported)}")
    for variable, value in env.items():
        before.append(f"# {variable}={value}: {JOB_ENV.get(variable, (True, 'not described'))[1]}")
    return before, after


def explain(paths, base, root=Path("."), workflow=None):
    """The one decision for a change, for both the CI and here: what each
    path runs, the jobs of ci.yml that start and those that do not, the
    other workflows, the commands to run here and with Docker, and the
    captures to read."""
    workflow = workflow or CI
    outputs, decisions = decide(paths, root)
    all_jobs = jobs(workflow.read_text(encoding="utf-8"))
    run = started(outputs, workflow)
    scenarios = Scenarios(root, workflow)
    plan = {
        "decisions": decisions,
        "outputs": outputs,
        "start": [j for j in all_jobs if j in run],
        "skip": [j for j in all_jobs if j not in run],
        "workflows": {w: triggered(w, paths) if paths else True for w in PATH_WORKFLOWS},
        "here": [], "docker": [], "ci_only": [], "captures": {}, "missed": [],
    }
    for name in plan["start"]:
        if name in LOCAL:
            before, after = set_up(name, all_jobs[name][2])
            plan["here"] += before + LOCAL[name](outputs, all_jobs[name][2], base) + after
        elif name in scenarios.jobs:
            s = scenarios.jobs[name]
            env = assignments(s["env"]) + " " if s["env"] else ""
            plan["docker"] += [env + command for command in s["run"]]
            plan["ci_only"] += [f"{name}: {step}" for step in s["ci_only"]]
    if outputs["slides"] == "true":
        plan["here"].append(f"(cd slides && {GO} run ./cmd/slides check)")

    def read(job, why):
        plan["captures"].setdefault(job, []).append(why)
        if job not in run:
            plan["missed"].append((job, why))

    if not decisions:
        for job in scenarios.every():
            read(job, "no changed path")
    for path, kind, _ in decisions:
        if kind == "code":
            touched, why = scenarios.touched(path)
            for job in touched:
                read(job, f"{path} ({why})")
        elif kind == "document" and SCENARIO_GUIDES.search(path):
            guide = nothing() | {"guides": f" {PurePosixPath(path).stem} "}
            for job in started(guide, workflow) & set(scenarios.jobs):
                read(job, f"{path} (its display filters)")
    plan["captures"] = {
        job: (scenarios.jobs[job]["capture"], plan["captures"][job])
        for job in all_jobs if job in plan["captures"]
    }
    return plan


# The paths shown for each capture; the others are counted.
SHOWN = 3


def render(plan, out):
    def section(title, lines):
        print(f"\n{title}", file=out)
        for line in lines or ["(none)"]:
            print(f"  {line}", file=out)

    section("What each changed path runs:",
            [f"{p}: {r}" for p, _, r in plan["decisions"]] or ["no changed path: every job"])
    section(f"Jobs of ci that start ({len(plan['start'])}):", [" ".join(plan["start"])])
    section(f"Jobs of ci that do not start, and count as passed ({len(plan['skip'])}):", [" ".join(plan["skip"])] if plan["skip"] else [])
    section("Workflows that choose by their paths:",
            [f"{w}: {'starts' if on else 'does not start'}" for w, on in plan["workflows"].items()])
    section("Run here (what the jobs that start run):", plan["here"])
    section("Run with Docker; without it, read the result of the job in the CI:", plan["docker"])
    if plan["ci_only"]:
        section("Steps written into ci.yml, which only the CI runs:", plan["ci_only"])
    lines = []
    for job, (capture, why) in plan["captures"].items():
        lines.append(f"{capture or '(no capture)'} of {job}:")
        lines += [f"  {w}" for w in why[:SHOWN]]
        if len(why) > SHOWN:
            lines.append(f"  and {len(why) - SHOWN} other paths")
    section("Captures whose signals the change can change (gh run download <run> -n <capture>):", lines)
    if plan["missed"]:
        section("Captures of jobs that the CI does not start, which the rules miss:",
                [f"{job}: {why}" for job, why in plan["missed"]])


def changed_here(base):
    """The paths that differ between the merge base of base and HEAD and
    the working tree, files that git does not track yet included, or None
    when the clone does not hold base."""
    held = subprocess.run(["git", "cat-file", "-e", f"{base}^{{commit}}"], capture_output=True)
    if held.returncode != 0:
        return None

    def git(*args):
        return subprocess.run(["git", *args], check=True, capture_output=True, text=True).stdout

    merge_base = git("merge-base", base, "HEAD").strip()
    paths = git("diff", "--name-only", "--no-renames", merge_base).split("\n")
    paths += git("ls-files", "--others", "--exclude-standard").split("\n")
    return sorted({p for p in paths if p})


def changed(base):
    """The paths that differ between base and HEAD, or None when the
    clone does not hold base."""
    if not base:
        return None
    held = subprocess.run(["git", "cat-file", "-e", f"{base}^{{commit}}"], capture_output=True)
    if held.returncode != 0:
        return None
    out = subprocess.run(
        ["git", "diff", "--name-only", "--no-renames", base, "HEAD"],
        check=True, capture_output=True, text=True,
    ).stdout
    return [line for line in out.split("\n") if line]


def main(argv):
    if argv[:1] == ["--explain"]:
        if argv[1:2] == ["--files"]:
            base, paths = "origin/main", argv[2:]
        elif len(argv) <= 2 and not any(a.startswith("-") for a in argv[1:]):
            base = argv[1] if len(argv) == 2 else "origin/main"
            paths = changed_here(base)
            if paths is None:
                print(f"the clone does not hold the base {base!r}: every job", file=sys.stderr)
                paths = []
        else:
            print(__doc__, file=sys.stderr)
            return 2
        plan = explain(paths, base)
        render(plan, sys.stdout)
        return 1 if plan["missed"] else 0
    if len(argv) >= 1 and argv[0] == "--files":
        paths = argv[1:]
    elif len(argv) == 1 and not argv[0].startswith("-"):
        paths = changed(argv[0])
        if paths is None:
            print(f"the clone does not hold the base {argv[0]!r}: every job", file=sys.stderr)
            paths = []
    else:
        print(__doc__, file=sys.stderr)
        return 2
    for name, value in select(paths, log=sys.stderr).items():
        print(f"{name}={value}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
