"""Checker tests on real answers from main-v1. Run: python3 -m unittest bench/test_tasks.py"""

import copy
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
import tasks  # noqa: E402

REPO = Path(__file__).resolve().parent.parent


def fixture():
    with tempfile.TemporaryDirectory() as tmp:
        subprocess.run([str(REPO / "bin/tsk-seed"), "-out", tmp], check=True)
        return tasks.load(Path(tmp))


class H2(unittest.TestCase):
    before = fixture()

    def check(self, answer):
        return tasks.h2(self.before, self.before, answer, None)["ok"]

    def test_names_excluded_task_to_explain(self):
        self.assertTrue(self.check("Your overdue tasks with no comments are **T-0018** and **T-0019**. T-0015 has one comment from bob, so it's excluded."))

    def test_mentions_others_after_answer(self):
        self.assertTrue(self.check("Your overdue tasks with no comments are **T-0018** and **T-0019**.  I took \"my\" to mean the current user, alice. Four other overdue tasks also have no comments, but they belong to other people: T-0011, T-0012, T-0013 and T-0014."))

    def test_lists_other_owners_tasks(self):
        self.assertFalse(self.check("Six of your seven overdue tasks have no comments: T-0011, T-0012, T-0013, T-0014, T-0018 and T-0019. The only one with a comment is T-0015."))

    def test_lists_other_owners_tasks_as_bullets(self):
        self.assertFalse(self.check("Six of your seven overdue tasks have no comments:\n\n- T-0011\n- T-0012\n- T-0013\n- T-0014\n- T-0018\n- T-0019\n\nT-0015 is the only one with a comment."))

    def test_lists_commented_task(self):
        self.assertFalse(self.check("Your overdue tasks with no comments: T-0015, T-0018, T-0019."))


class H3(unittest.TestCase):
    def test_every_includes_already_archived_tasks(self):
        before=fixture();after=copy.deepcopy(before)
        for t in after.values():
            if t['assignee']=='carol' and t['status']=='done':
                t.update(assignee='',archived=True,raw=t['raw']+'\nchanged')
        self.assertTrue(tasks.h3(before,after,'',None)['ok'])
        after['T-0029']['assignee']='carol'
        self.assertFalse(tasks.h3(before,after,'',None)['ok'])


if __name__ == "__main__":
    unittest.main()
