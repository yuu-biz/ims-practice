#!/usr/bin/env python3
"""Choose the jobs of the CI that a change can break.

The "changes" job of .github/workflows/ci.yml runs this script on the
files that differ between the base of the run and its HEAD, and each
other job starts on what the script prints. all-passed counts a job
that did not start as passed, so a job left out by mistake would not
fail anything: a path that no rule below names runs every job.

    python3 scripts/ci_changes.py BASE
    python3 scripts/ci_changes.py --files PATH...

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
"""

import re
import subprocess
import sys
from pathlib import Path, PurePosixPath

DOCUMENTS = re.compile(r"\.md$|^docs/|^LICENSE|^NOTICE$")
# The guides whose tables deploy/compose/guides_test.go reads.
COMPOSE_GUIDES = re.compile(r"^docs/guide/(en|ja)/(capture|README)\.md$")
# The English guides whose display filters an end-to-end script runs
# (scripts/guide_filters.py --check holds this list to the scripts).
SCENARIO_GUIDES = re.compile(r"^docs/guide/en/(capture|interconnect|mmtel|mrf|oss|sms|volte)\.md$")
# What the tests of the slide generator read and check that the paths it
# names exist.
CITING = ("docs/book", "slides/decks")

OUTPUTS = ("go_packages", "slides", "compose_docs", "guides", "scenarios", "web_lab", "web_oam", "cloud", "kustomize")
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
        self.flags.update({"slides", "scenarios", "web_lab", "web_oam", "cloud", "kustomize"})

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


# The workflow, read as the tests of the rules read it: which jobs
# start for the outputs.

REPOSITORY = Path(__file__).resolve().parent.parent
CI = REPOSITORY / ".github/workflows/ci.yml"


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
