"""Offline regression tests for the Go version updater."""

import os
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import go_update as go

BASE = "a" * 40
HEAD = "b" * 40
TREE = "c" * 40


def branch():
    return {
        "id": "repo",
        "main": {"target": {"oid": BASE}},
        "ref": {
            "target": {
                "oid": HEAD,
                "tree": {"oid": TREE},
                "parents": {"totalCount": 1, "nodes": [{"oid": BASE}]},
                "author": {"user": {"databaseId": go.APP_ID}},
                "signature": {"isValid": True, "wasSignedByGitHub": True, "state": "VALID"},
            }
        },
        "pullRequests": {
            "nodes": [
                {
                    "number": 50,
                    "id": "pr",
                    "baseRefName": "main",
                    "headRefOid": HEAD,
                    "isCrossRepository": False,
                    "isDraft": False,
                    "isInMergeQueue": False,
                    "reviewDecision": "REVIEW_REQUIRED",
                    "autoMergeRequest": None,
                    "commits": {"totalCount": 1},
                    "author": {"databaseId": go.APP_ID},
                }
            ]
        },
    }


def main_rules():
    checks = [{"context": name, "integration_id": go.CHECK_APP} for name in go.CHECKS]
    return [
        {"type": "pull_request", "parameters": {"required_approving_review_count": 1}},
        {"type": "merge_queue"},
        {"type": "required_status_checks", "parameters": {"required_status_checks": checks}},
    ]


class GoUpdateTests(unittest.TestCase):
    def setUp(self):
        self.enterContext(
            patch.dict(os.environ, GITHUB_SHA=BASE, QUEUE_TOKEN="queue", AUTO_MERGE="true", APP_SLUG=go.APP)
        )
        self.api = self.enterContext(patch.object(go, "api"))
        self.sleep = self.enterContext(patch.object(go.time, "sleep"))

    @patch.object(go, "output")
    @patch.object(go, "current_version", return_value="1.27.3")
    def test_stable_releases(self, _, output):
        def stable(v):
            return {"version": v, "stable": True}

        go.find_release([stable("go1.27.3"), stable("go1.26.12")])
        go.find_release([stable("go1.27.2")])
        output.assert_not_called()
        go.find_release([stable("go1.27.9"), stable("go1.27.10"), {"version": "go1.28rc1", "stable": False}])
        output.assert_called_once_with(version="1.27.10")
        for value in ("go1.27", "go1.27.4rc1", "go1.27.4\nx=y", "go1.27.04", "null"):
            with self.subTest(value=value), self.assertRaises(RuntimeError):
                go.find_release([stable(value)])

    @patch.object(go, "git", return_value=b"module example\n\ngo 1.27.3\n")
    @patch.object(go, "update_tree", return_value=TREE)
    def test_only_one_patch_directive(self, tree, _):
        for value in ("1.27.2", "1.27.3", "1.28.0", "2.0.0"):
            self.assertIsNone(go.patch_tree(value))
        self.assertEqual(go.patch_tree("1.27.5"), TREE)
        tree.assert_called_once_with({"go.mod": b"module example\n\ngo 1.27.5\n"})

    @patch.object(go, "patch_tree", return_value=TREE)
    def test_verify_trusted_revision(self, _):
        self.api.return_value = {"data": {"repository": branch()}}
        self.assertEqual(go.verify_patch(50, HEAD, "1.27.5"), "pr")
        for key, value in [
            ("isCrossRepository", True),
            ("isDraft", True),
            ("isInMergeQueue", True),
            ("baseRefName", "develop"),
            ("headRefOid", BASE),
            ("number", 51),
            ("autoMergeRequest", {"enabledAt": "now"}),
            ("author", {"databaseId": 1}),
            ("commits", {"totalCount": 2}),
            ("reviewDecision", "CHANGES_REQUESTED"),
            ("reviewDecision", "APPROVED"),
        ]:
            with self.subTest(key=key), self.assertRaises(RuntimeError):
                repo = branch()
                repo["pullRequests"]["nodes"][0][key] = value
                self.api.return_value = {"data": {"repository": repo}}
                go.verify_patch(50, HEAD, "1.27.5")
        for key, value in [
            ("signature", None),
            ("signature", {"isValid": False}),
            ("signature", {"isValid": True, "wasSignedByGitHub": False}),
            ("signature", {"isValid": True, "wasSignedByGitHub": True, "state": "INVALID"}),
            ("author", {"user": {"databaseId": 1}}),
            ("oid", BASE),
            ("parents", {"totalCount": 1, "nodes": [{"oid": HEAD}]}),
            ("tree", {"oid": "unexpected"}),
        ]:
            with self.subTest(key=key), self.assertRaises(RuntimeError):
                repo = branch()
                repo["ref"]["target"][key] = value
                self.api.return_value = {"data": {"repository": repo}}
                go.verify_patch(50, HEAD, "1.27.5")

    def test_unsigned_existing_branch_is_preserved(self):
        repo = branch()
        repo["ref"]["target"]["signature"] = None
        self.api.return_value = {"data": {"repository": repo}}
        with patch.object(go, "current_version", return_value="1.27.3"):
            go.publish("1.27.5")
        self.api.assert_called_once()
        self.assertEqual(self.api.call_args.kwargs["data"]["query"], go.STATE)

    def test_approved_pr_is_not_refreshed_to_a_new_patch(self):
        repo = branch()
        repo["pullRequests"]["nodes"][0]["reviewDecision"] = "APPROVED"
        self.api.return_value = {"data": {"repository": repo}}
        with patch.object(go, "current_version", return_value="1.27.3"), patch.object(go, "output") as output:
            go.publish("1.27.6")
        self.api.assert_called_once()
        self.assertEqual(self.api.call_args.kwargs["data"]["query"], go.STATE)
        output.assert_not_called()

    def test_publish_and_queue(self):
        # Read the real base tree using a private index. All GitHub I/O is mocked.
        old = go.current_version()
        major, minor, patch_number = go.version(old)
        target = f"{major}.{minor}.{patch_number + 1}"
        before = go.git("show", "HEAD:go.mod")
        after = before.replace(f"go {old}\n".encode(), f"go {target}\n".encode())
        tree = go.patch_tree(target)
        self.assertEqual(go.update_tree({"go.mod": after}), tree)
        for path, content in [
            ("go.sum", b"changed"),
            (".golangci-lint-version", b"v3.0.0\n"),
            ("go.mod", after + b"replace example.org => ../example\n"),
        ]:
            files = {"go.mod": after}
            files[path] = content
            self.assertNotEqual(go.update_tree(files), tree)

        repo = branch()
        repo["ref"]["target"]["tree"]["oid"] = tree
        empty = dict(repo, ref=None, pullRequests={"nodes": []})
        published = {"data": {"repository": repo}}
        rules = main_rules()
        rules[0]["parameters"]["dismiss_stale_reviews_on_push"] = False
        self.api.side_effect = [
            {"data": {"repository": empty}},
            {"sha": tree},
            {"sha": HEAD, "verification": {"verified": True}},
            {"data": {"updateRefs": {"clientMutationId": None}}},
            {"number": 50},
            [],
            rules,
            published,
            rules,
            published,
            {"state": "APPROVED", "commit_id": HEAD},
            {"data": {"enqueuePullRequest": {"mergeQueueEntry": {"id": "entry"}}}},
            {"data": {"node": {"merged": True, "headRefOid": HEAD}}},
        ]
        with tempfile.TemporaryDirectory() as temp:
            output = Path(temp) / "outputs"
            contents = {name: go.git("show", f"HEAD:{name}") for name in go.FILES}
            contents["go.mod"] = after
            with (
                patch.dict(os.environ, GITHUB_OUTPUT=str(output)),
                patch.object(Path, "read_bytes", lambda path: contents[str(path)]),
            ):
                go.publish(target)
            self.assertEqual(output.read_text(), f"pr=50\nhead={HEAD}\n")
        with (
            patch("builtins.print") as log,
            patch.object(go, "passed", side_effect=[False, True, True]),
        ):
            go.wait_for_checks(50, HEAD, target)
            go.queue_patch(50, HEAD, target)
        warnings = [call.args[0] for call in log.call_args_list if call.args[0].startswith("::warning::")]
        self.assertEqual(len(warnings), 1)
        self.assertIn("stale approvals", warnings[0])
        review, enqueue, _ = self.api.call_args_list[-3:]
        self.assertEqual(review.kwargs["data"]["commit_id"], HEAD)
        self.assertEqual(enqueue.kwargs["data"]["variables"]["input"]["expectedHeadOid"], HEAD)

    def test_refresh_is_conditional_on_previous_revision(self):
        self.api.side_effect = [
            {"sha": TREE},
            {"sha": HEAD, "verification": {"verified": True}},
            {"errors": [{"message": "concurrent change"}]},
        ]
        prior = {"oid": "d" * 40}
        with self.assertRaisesRegex(RuntimeError, "GraphQL"):
            go.publish_commit("repo", prior, BASE, {"go.mod": b"content"}, TREE, "Go update")
        update = self.api.call_args.kwargs["data"]["variables"]["input"]["refUpdates"][0]
        self.assertEqual(update["beforeOid"], prior["oid"])
        self.assertEqual(update["afterOid"], HEAD)

    def test_switch_off_or_missing_key_prevents_approval(self):
        with patch.dict(os.environ, QUEUE_TOKEN=""), self.assertRaises(RuntimeError):
            go.queue_patch(50, HEAD, "1.27.5")
        with (
            patch.dict(
                os.environ,
                GITHUB_REPOSITORY=go.REPO,
                GITHUB_REF="refs/heads/main",
                GITHUB_SHA=go.git("rev-parse", "HEAD").decode().strip(),
                AUTO_MERGE="false",
            ),
            self.assertRaisesRegex(RuntimeError, "disabled"),
        ):
            go.main("queue")
        self.api.assert_not_called()

    def test_stale_dismissal_is_advisory(self):
        for value in (True, False, None):
            with self.subTest(value=value), patch("builtins.print") as log:
                rules = main_rules()
                if value is not None:
                    rules[0]["parameters"]["dismiss_stale_reviews_on_push"] = value
                self.api.return_value = rules
                self.assertEqual(go.required_checks(), go.CHECKS)
                if value:
                    log.assert_not_called()
                else:
                    log.assert_called_once()
                    self.assertTrue(log.call_args.args[0].startswith("::warning::"))

    def test_protections(self):
        rules = main_rules()
        settings = rules[0]["parameters"]
        checks = rules[2]["parameters"]["required_status_checks"]
        self.api.return_value = rules
        for rule in rules:
            self.api.return_value = [r for r in rules if r != rule]
            with self.assertRaises(RuntimeError):
                go.required_checks()
        self.api.return_value = rules
        for dismiss in (True, False):
            with (
                patch.dict(
                    settings, required_approving_review_count=0, dismiss_stale_reviews_on_push=dismiss
                ),
                self.assertRaisesRegex(RuntimeError, "at least one approval"),
            ):
                go.required_checks()
        with patch.dict(checks[0], integration_id=1), self.assertRaisesRegex(RuntimeError, "provider"):
            go.required_checks()
        checks.pop()
        with self.assertRaises(RuntimeError):
            go.required_checks()

    def test_only_success_on_exact_head_counts(self):
        run = {
            "name": "lint",
            "head_sha": HEAD,
            "status": "completed",
            "conclusion": "success",
            "app": {"id": go.CHECK_APP},
        }
        self.api.return_value = {"check_runs": [run], "total_count": 1}
        self.assertTrue(go.passed(HEAD, {"lint"}))
        self.assertFalse(go.passed(HEAD, {"lint", "backend"}))
        with patch.dict(run, status="queued"):
            self.assertFalse(go.passed(HEAD, {"lint"}))
        for value in ("failure", "skipped", "neutral", "action_required", "cancelled", "timed_out"):
            with patch.dict(run, conclusion=value), self.assertRaises(RuntimeError):
                go.passed(HEAD, {"lint"})
        with patch.dict(run, app={"id": 1}), self.assertRaises(RuntimeError):
            go.passed(HEAD, {"lint"})
        with self.assertRaises(RuntimeError):
            go.passed(BASE, {"lint"})

    @patch.object(go, "required_checks", return_value=go.CHECKS)
    @patch.object(go, "verify_patch", return_value="pr")
    @patch.object(go, "passed", return_value=False)
    def test_missing_checks_time_out_without_review(self, *_):
        with self.assertRaisesRegex(RuntimeError, "pending"):
            go.wait_for_checks(50, HEAD, "1.27.5")
        self.api.assert_not_called()

    @patch.object(go, "required_checks", return_value=go.CHECKS)
    @patch.object(go, "verify_patch", return_value="pr")
    @patch.object(go, "passed", return_value=True)
    def test_approval_and_queue_use_same_sha(self, *_):
        self.api.side_effect = [
            {"state": "APPROVED", "commit_id": HEAD},
            {"data": {"enqueuePullRequest": {"mergeQueueEntry": {"id": "entry"}}}},
            {"data": {"node": {"merged": False, "headRefOid": HEAD, "mergeQueueEntry": None}}},
        ]
        with self.assertRaisesRegex(RuntimeError, "left the merge queue"):
            go.queue_patch(50, HEAD, "1.27.5")
        review, enqueue, _ = self.api.call_args_list
        self.assertEqual(review.kwargs["data"], {"event": "APPROVE", "commit_id": HEAD})
        self.assertTrue(enqueue.kwargs["queue"])
        self.assertEqual(
            enqueue.kwargs["data"]["variables"]["input"], {"pullRequestId": "pr", "expectedHeadOid": HEAD}
        )
