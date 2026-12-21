import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SITE = Path(__file__).resolve().parent


def build(rows):
    """Run build.py on a copy of the site whose one source holds rows; return (exit code, output, data)."""
    with tempfile.TemporaryDirectory() as d:
        root = Path(d)
        site = root / 'site'
        site.mkdir()
        for f in ('build.py', 'tasks.json', 'prompts.json'):
            (site / f).write_text((SITE / f).read_text())
        (root / 'r.jsonl').write_text(''.join(json.dumps(r) + '\n' for r in rows))
        (site / 'sources.json').write_text(json.dumps([{'id': 'b', 'file': 'r.jsonl', 'title': 't', 'about': 'a'}]))
        p = subprocess.run([sys.executable, str(site / 'build.py')], capture_output=True, text=True)
        out = site / 'data.json'
        return p.returncode, p.stdout + p.stderr, json.loads(out.read_text()) if out.exists() else None


ROW = {'arm': 'agent', 'model': 'haiku', 'task': 'L4-3', 'rep': 1, 'ok': True, 'reason': 'ok', 'wall_s': 10,
       'tool_calls': 3, 'context_tokens': 100, 'output_tokens': 5, 'run_dir': '/tmp/x'}


class Build(unittest.TestCase):
    def test_keeps_only_shown_fields(self):
        code, out, data = build([ROW])
        self.assertEqual(code, 0, out)
        row = data['benches'][0]['rows'][0]
        self.assertNotIn('run_dir', row)
        self.assertEqual((row['cli'], row['level']), ('ai', 'L4'))
        self.assertIn('Kenta is leaving', data['tasks']['L4-3']['prompt'])

    def test_refuses_a_local_path_in_a_kept_field(self):
        code, out, data = build([ROW | {'reason': 'wrote /Users/someone/x'}])
        self.assertNotEqual(code, 0)
        self.assertIn('refusing to publish', out)
        self.assertIsNone(data)

    def test_skips_harness_errors(self):
        code, out, data = build([ROW, ROW | {'rep': 2, 'ok': False, 'harness_error': 'RateLimited: 429'}])
        self.assertEqual([r['rep'] for r in data['benches'][0]['rows']], [1])


if __name__ == '__main__':
    unittest.main()
