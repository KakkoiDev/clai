import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SITE = Path(__file__).resolve().parent


def build(rows, *more, **source):
    """Run build.py on a copy of the site whose one source holds rows, and more in further files; return (exit code, output, data)."""
    with tempfile.TemporaryDirectory() as d:
        root = Path(d)
        site = root / 'site'
        site.mkdir()
        for f in ('build.py', 'tasks.json', 'prompts.json'):
            (site / f).write_text((SITE / f).read_text())
        files = [f'r{i}.jsonl' for i in range(1 + len(more))]
        for f, rs in zip(files, (rows, *more)):
            (root / f).write_text(''.join(json.dumps(r) + '\n' for r in rs))
        (site / 'sources.json').write_text(json.dumps([{'id': 'b', 'files': files, 'title': 't', 'about': 'a'} | source]))
        p = subprocess.run([sys.executable, str(site / 'build.py')], capture_output=True, text=True)
        out = site / 'data.json'
        return p.returncode, p.stdout + p.stderr, json.loads(out.read_text()) if out.exists() else None


ROW = {'arm': 'agent', 'model': 'haiku', 'task': 'L4-3', 'rep': 1, 'ok': True, 'reason': 'ok', 'wall_s': 10,
       'tool_calls': 3, 'context_tokens': 100, 'output_tokens': 5, 'run_dir': '/tmp/x'}


class Build(unittest.TestCase):
    def test_keeps_numbers_but_no_text_of_a_run(self):
        code, out, data = build([ROW | {'prompt': 'p', 'answer': 'a'}])
        self.assertEqual(code, 0, out)
        row = data['benches'][0]['rows'][0]
        self.assertEqual({k for k, v in row.items() if isinstance(v, str)}, {'task', 'model', 'cli', 'level'})
        self.assertEqual((row['cli'], row['level']), ('ai', 'L4'))
        self.assertIn('Erin is leaving', data['tasks']['L4-3']['prompt'])

    def test_refuses_a_local_path_in_a_kept_field(self):
        code, out, data = build([ROW | {'model': '/Users/someone/x'}])
        self.assertNotEqual(code, 0)
        self.assertIn('refusing to publish', out)
        self.assertIsNone(data)

    def test_refuses_the_private_words_it_is_given(self):
        os.environ['SITE_PRIVATE_WORDS'] = 'acme corp,secretname'
        try:
            code, out, data = build([ROW | {'model': 'SecretName-1'}])
        finally:
            del os.environ['SITE_PRIVATE_WORDS']
        self.assertNotEqual(code, 0)
        self.assertIsNone(data)

    def test_skips_harness_errors(self):
        code, out, data = build([ROW, ROW | {'rep': 2, 'ok': False, 'harness_error': 'RateLimited: 429'}])
        self.assertEqual([r['rep'] for r in data['benches'][0]['rows']], [1])

    def test_a_bench_can_join_several_files(self):
        _, _, data = build([ROW], [ROW | {'arm': 'human'}])
        self.assertEqual([r['cli'] for r in data['benches'][0]['rows']], ['ai', 'human'])

    def test_every_task_says_what_it_tests_and_how_to_pass(self):
        tasks = json.loads((SITE / 'tasks.json').read_text())['tasks']
        self.assertEqual([k for k, t in tasks.items() if not t.get('about') or not t.get('judged')], [])
        _, _, data = build([ROW])
        self.assertIn('new owner', data['tasks']['L4-3']['about'])

    def test_a_bench_can_carry_the_wording_it_used(self):
        _, _, data = build([ROW], prompts={'L4-3': 'old wording'})
        self.assertEqual(data['benches'][0]['prompts'], {'L4-3': 'old wording'})
        self.assertIn('Erin is leaving', data['tasks']['L4-3']['prompt'])


if __name__ == '__main__':
    unittest.main()
