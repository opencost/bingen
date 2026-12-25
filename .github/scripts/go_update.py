"""Publish Go updates from main and verify an exact patch before approval."""

import json
import os
import re
import subprocess
import sys
import tempfile
import time
from pathlib import Path

REPO = "opencost/bingen"
BRANCH = "chore/update-go-version"
APP = "oc-dependabot-merge-app"
APP_ID = 369582988  # Bot account ID, independent of the App installation.
ACTIONS_ID = 41898282
CHECK_APP = 15368  # GitHub Actions
FILES = ("go.mod", "go.sum", ".golangci-lint-version")
CHECKS = {
    "backend",
    "Verify generated codecs are committed",
    "Analyze (go)",
    "format-check",
    "lint",
    "Scan for vulnerabilities",
}


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def output(**values):
    with open(os.environ["GITHUB_OUTPUT"], "a") as f:
        for name, value in values.items():
            print(f"{name}={value}", file=f)


def git(*args, **kwargs):
    return subprocess.check_output(["git", *args], **kwargs)


def api(path, *, method="GET", data=None, queue=False):
    """Keep tokens out of command arguments. Only the App can enqueue."""
    endpoint = "graphql" if path == "graphql" else f"repos/{REPO}/{path}"
    cmd = ["gh", "api", "--method", method, endpoint]
    if data is not None:
        cmd.extend(["--input", "-"])
    env = os.environ.copy()
    token = env.pop("QUEUE_TOKEN", None)
    if queue:
        require(token, "Missing queue token")
        env["GH_TOKEN"] = token
    return json.loads(
        subprocess.check_output(
            cmd,
            input=json.dumps(data).encode() if data is not None else None,
            env=env,
            timeout=30,
        )
    )


def graphql(query, *, queue=False, **variables):
    result = api("graphql", method="POST", queue=queue, data={"query": query, "variables": variables})
    require(not result.get("errors"), "GitHub GraphQL request failed")
    return result["data"]


def version(value):
    require(re.fullmatch(r"(?:0|[1-9][0-9]*)(?:\.(?:0|[1-9][0-9]*)){1,2}", value), "Invalid Go version")
    return tuple(map(int, value.split(".")))


def current_version():
    lines = re.findall(rb"^go ([0-9.]+)$", git("show", "HEAD:go.mod"), re.MULTILINE)
    require(len(lines) == 1, "Expected one Go directive in go.mod")
    return lines[0].decode()


def find_release(releases):
    stable = [r["version"] for r in releases if r["stable"] is True]
    require(
        stable and all(v.startswith("go") and len(version(v[2:])) == 3 for v in stable),
        "Invalid stable Go release list",
    )
    latest = max((v[2:] for v in stable), key=version)
    current = current_version()
    print(f"Current Go {current}, latest stable {latest}")
    if version(latest) > version(current):
        output(version=latest)


def patch_tree(target):
    """Build the only tree we can approve, including file modes and all other files."""
    old = current_version()
    before, after = version(old), version(target)
    if len(before) != 3 or before[:2] != after[:2] or after <= before:
        return None
    original = git("show", "HEAD:go.mod")
    updated = original.replace(f"\ngo {old}\n".encode(), f"\ngo {target}\n".encode(), 1)
    require(updated != original, "Could not replace the Go directive")
    return update_tree({"go.mod": updated})


def update_tree(files):
    # Calculate the tree without writing to the checkout, index or object store.
    objects = git("rev-parse", "--path-format=absolute", "--git-path", "objects")
    with tempfile.TemporaryDirectory() as temp:
        env = dict(
            os.environ,
            GIT_INDEX_FILE=f"{temp}/index",
            GIT_OBJECT_DIRECTORY=temp,
            GIT_ALTERNATE_OBJECT_DIRECTORIES=objects.decode().strip(),
        )
        git("read-tree", "HEAD", env=env)
        for name, content in files.items():
            blob = git("hash-object", "-w", "--stdin", input=content, env=env).decode().strip()
            git("update-index", "--cacheinfo", "100644", blob, name, env=env)
        return git("write-tree", env=env).decode().strip()


# Read branch and PR together. Never check out the PR or run scripts from it.
STATE = """
query($branch: String!, $ref: String!) {
  repository(owner: "opencost", name: "bingen") {
    id
    main: ref(qualifiedName: "refs/heads/main") { target { oid } }
    ref(qualifiedName: $ref) {
      target { ... on Commit {
        oid tree { oid } parents(first: 1) { totalCount nodes { oid } }
        author { user { databaseId } }
        signature { isValid wasSignedByGitHub state }
      } }
    }
    pullRequests(first: 2, states: OPEN, headRefName: $branch) {
      nodes {
        id number baseRefName headRefOid isCrossRepository isDraft reviewDecision
        commits { totalCount } author { ... on Bot { databaseId } }
        isInMergeQueue autoMergeRequest { enabledAt }
      }
    }
  }
}
"""


def state():
    repo = graphql(STATE, branch=BRANCH, ref=f"refs/heads/{BRANCH}")["repository"]
    require(
        repo["main"]["target"]["oid"] == os.environ["GITHUB_SHA"],
        "main moved, rerun from the latest revision",
    )
    prs = repo["pullRequests"]["nodes"]
    head = repo["ref"]["target"] if repo["ref"] else None
    require(len(prs) <= 1 and (not prs or head), "Ambiguous Go update branch")
    if prs:
        pr = prs[0]
        require(
            pr["baseRefName"] == "main"
            and not pr["isCrossRepository"]
            and pr["headRefOid"] == head["oid"]
            and pr["commits"]["totalCount"] == 1
            and not pr["isDraft"]
            and not pr["isInMergeQueue"]
            and not pr["autoMergeRequest"]
            and pr["reviewDecision"] != "CHANGES_REQUESTED",
            "Existing PR needs manual review or is already queued",
        )
    return repo["id"], head, prs[0] if prs else None


def signed_by(head, bot):
    signature = head["signature"]
    return (
        signature
        and signature["isValid"]
        and signature["wasSignedByGitHub"]
        and signature["state"] == "VALID"
        and head["author"]
        and head["author"]["user"]
        and head["author"]["user"]["databaseId"] == bot
        and head["parents"]["totalCount"] == 1
    )


def publish_commit(repo_id, old, base, files, tree, title):
    entries = [
        {"path": name, "mode": "100644", "type": "blob", "content": content.decode()}
        for name, content in files.items()
    ]
    remote = api(
        "git/trees",
        method="POST",
        data={
            "base_tree": git("rev-parse", "HEAD^{tree}").decode().strip(),
            "tree": entries,
        },
    )
    require(remote["sha"] == tree, "Published tree differs from the generated update")
    # Omit author and committer so GitHub signs for the calling App.
    commit = api("git/commits", method="POST", data={"tree": tree, "parents": [base], "message": title})
    require(commit["verification"]["verified"], "GitHub did not sign the update")
    sha = commit["sha"]
    # A concurrent push must fail the refresh, even when rebasing the branch.
    graphql(
        """
      mutation($input: UpdateRefsInput!) {
        updateRefs(input: $input) { clientMutationId }
      }
    """,
        input={
            "repositoryId": repo_id,
            "refUpdates": [
                {
                    "name": f"refs/heads/{BRANCH}",
                    "beforeOid": old["oid"] if old else "0" * 40,
                    "afterOid": sha,
                    "force": bool(old),
                }
            ],
        },
    )
    return sha


def publish(target):
    slug = os.environ.get("APP_SLUG")
    require(slug or os.environ.get("AUTO_MERGE") != "true", "Go auto-merge requires the App")
    require(not slug or slug == APP, "Unexpected GitHub App")
    require(
        len(version(target)) == 3 and version(target) > version(current_version()),
        "Expected a newer stable Go release",
    )
    bot = APP_ID if slug else ACTIONS_ID
    repo_id, old, pr = state()
    base = os.environ["GITHUB_SHA"]
    if old and pr:
        if not signed_by(old, bot):
            print("::warning::Preserving existing Go branch for manual review.")
            return
        require(pr["author"]["databaseId"] == bot, "Unexpected PR author")
        # A refresh could carry an earlier approval over to different changes.
        if pr["reviewDecision"] == "APPROVED":
            print("::warning::Preserving the approved Go PR. Check its queue history before retrying.")
            return
    elif old:
        # A squash merge can leave the previous branch behind.
        # Only reuse it if that exact head was already merged into main.
        previous = api(f"commits/{old['oid']}/pulls")
        require(
            any(
                p["merged_at"]
                and p["head"]["sha"] == old["oid"]
                and p["head"]["repo"]["full_name"] == REPO
                and p["head"]["ref"] == BRANCH
                and p["base"]["ref"] == "main"
                for p in previous
            ),
            "Go branch has no matching merged PR",
        )

    expected = patch_tree(target)
    files = {name: Path(name).read_bytes() for name in FILES}
    tree = update_tree(files)
    require(tree != git("rev-parse", "HEAD^{tree}").decode().strip(), "Empty Go update")
    title = f"chore: update Go version to go{target}"
    if old and pr and tree == old["tree"]["oid"] and old["parents"]["nodes"][0]["oid"] == base:
        sha = old["oid"]
    else:
        sha = publish_commit(repo_id, old, base, files, tree, title)

    lint = files[".golangci-lint-version"].decode().strip()
    old_lint = git("show", "HEAD:.golangci-lint-version").decode().strip()
    body = f"Update the minimum Go version from {current_version()} to {target}."
    if old_lint != lint:
        body += f"\n\nUpdate golangci-lint from {old_lint} to {lint}."
    details = {"title": title, "body": body}
    if pr:
        number = pr["number"]
        if sha != old["oid"]:
            api(f"pulls/{number}", method="PATCH", data=details)
    else:
        result = api("pulls", method="POST", data={**details, "base": "main", "head": BRANCH})
        number = result["number"]
        api(
            f"issues/{number}/labels",
            method="POST",
            data={"labels": ["automated", "dependencies", "go-version-update"]},
        )
    print(f"Go update PR #{number} at {sha}")
    if slug and expected == tree:
        print("Only the Go patch version changed.")
        output(pr=number, head=sha)
    else:
        print("Manual review required for this update.")


def verify_patch(number, sha, target):
    _, head, pr = state()
    require(
        pr
        and pr["number"] == number
        and pr["author"]["databaseId"] == APP_ID
        and pr["reviewDecision"] == "REVIEW_REQUIRED"
        and head["oid"] == sha
        and signed_by(head, APP_ID)
        and head["parents"]["nodes"][0]["oid"] == os.environ["GITHUB_SHA"]
        and head["tree"]["oid"] == patch_tree(target),
        "PR identity, signature, base or patch changed",
    )
    return pr["id"]


def required_checks(*, warn_stale=True):
    rules = api("rules/branches/main?per_page=100")
    require(any(r["type"] == "merge_queue" for r in rules), "Missing merge queue")
    reviews = [r["parameters"] for r in rules if r["type"] == "pull_request"]
    require(
        any(rule["required_approving_review_count"] >= 1 for rule in reviews),
        "Require at least one approval on main",
    )
    contexts = [
        c
        for r in rules
        if r["type"] == "required_status_checks"
        for c in r["parameters"]["required_status_checks"]
    ]
    require(all(c["integration_id"] == CHECK_APP for c in contexts), "Unknown required check provider")
    checks = {c["context"] for c in contexts}
    require(CHECKS <= checks, "Required GitHub Actions checks changed")
    if warn_stale and not any(rule.get("dismiss_stale_reviews_on_push") for rule in reviews):
        print(
            "::warning::Consider enabling dismissal of stale approvals on main. "
            "An approval may otherwise remain valid after the PR changes."
        )
    return checks


def passed(sha, checks):
    result = api(f"commits/{sha}/check-runs?app_id={CHECK_APP}&filter=latest&per_page=100")
    runs = result["check_runs"]
    require(len(runs) == result["total_count"], "Incomplete check results")
    complete = set()
    for run in runs:
        name = run["name"]
        if name in checks:
            require(
                run["head_sha"] == sha and run["app"]["id"] == CHECK_APP,
                "Check belongs to another revision or App",
            )
            if run["status"] != "completed":
                return False
            require(run["conclusion"] == "success", f"Required check failed: {name}")
            complete.add(name)
    return complete == checks


def wait_for_checks(number, sha, target):
    # Report the recommendation once, when we recheck the rules before approval.
    checks = required_checks(warn_stale=False)
    verify_patch(number, sha, target)
    for _ in range(45):
        if passed(sha, checks):
            return
        time.sleep(20)
    raise RuntimeError("Required checks missing or still pending after 15 minutes")


def queue_patch(number, sha, target):
    require(os.environ.get("QUEUE_TOKEN"), "Missing merge queue token")
    require(passed(sha, required_checks()), "Checks no longer green")
    node = verify_patch(number, sha, target)
    review = api(f"pulls/{number}/reviews", method="POST", data={"event": "APPROVE", "commit_id": sha})
    require(
        review["state"] == "APPROVED" and review["commit_id"] == sha,
        "GitHub did not confirm approval of this commit",
    )
    # The queue also checks the head atomically. A push between review and
    # enqueue must never enqueue the replacement commit.
    result = graphql(
        """
      mutation($input: EnqueuePullRequestInput!) {
        enqueuePullRequest(input: $input) { mergeQueueEntry { id } }
      }
    """,
        queue=True,
        input={"pullRequestId": node, "expectedHeadOid": sha},
    )
    entry = result["enqueuePullRequest"]["mergeQueueEntry"]["id"]
    print(f"Queued #{number} at {sha}")
    for _ in range(30):
        time.sleep(20)
        pr = graphql(
            """
          query($id: ID!) {
            node(id: $id) { ... on PullRequest { merged headRefOid mergeQueueEntry { id } } }
          }
        """,
            id=node,
        )["node"]
        require(pr["headRefOid"] == sha, "PR changed in the queue")
        if pr["merged"]:
            print(f"Merged #{number}")
            return
        require(
            pr["mergeQueueEntry"] and pr["mergeQueueEntry"]["id"] == entry,
            "PR left the merge queue. Inspect the timeline before retrying.",
        )
    raise RuntimeError(f"PR #{number} is still in the queue. Check the final result on GitHub.")


def main(command):
    require(
        os.environ["GITHUB_REPOSITORY"] == REPO
        and os.environ["GITHUB_REF"] == "refs/heads/main"
        and git("rev-parse", "HEAD").decode().strip() == os.environ["GITHUB_SHA"],
        "Run only from the trusted bingen main revision",
    )
    if command == "version":
        find_release(json.load(sys.stdin))
    elif command == "publish":
        publish(os.environ["VERSION"])
    else:
        require(os.environ.get("AUTO_MERGE") == "true", "Go auto-merge is disabled")
        action = {"check": wait_for_checks, "queue": queue_patch}[command]
        action(int(os.environ["PR_NUMBER"]), os.environ["HEAD_SHA"], os.environ["VERSION"])


if __name__ == "__main__":
    try:
        main(sys.argv[1])
    except RuntimeError as error:
        sys.exit(str(error))
