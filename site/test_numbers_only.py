import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent / 'numbers_only.py'
ROW = {'run_id': 'ai-haiku-L4-3-r2', 'arm': 'ai', 'model': 'haiku', 'task': 'L4-3', 'rep': 2, 'ok': True, 'timed_out': False,
       'wall_s': 10.5, 'tool_calls': 3, 'context_tokens': 100, 'output_tokens': 5, 'reason': 'first number said 94',
       'prompt': 'a request', 'answer': 'an answer', 'run_dir': '/somewhere/x', 'violations': ['a command']}


def convert(*rows):
    with tempfile.TemporaryDirectory() as d:
        f = Path(d) / 'r.jsonl'
        f.write_text(''.join(json.dumps(r) + '\n' for r in rows))
        p = subprocess.run([sys.executable, str(SCRIPT), str(f)], capture_output=True, text=True)
        return p.returncode, [json.loads(x) for x in p.stdout.splitlines()], p.stderr


class NumbersOnly(unittest.TestCase):
    def test_keeps_the_run_and_its_numbers_and_drops_all_text(self):
        code, [row], _ = convert(ROW)
        self.assertEqual(code, 0)
        self.assertEqual(row, {k: ROW[k] for k in ('arm', 'model', 'task', 'rep', 'ok', 'timed_out', 'wall_s', 'tool_calls',
                                                   'context_tokens', 'output_tokens')})

    def test_text_in_a_number_field_is_refused(self):
        code, rows, err = convert(ROW | {'wall_s': 'some text'})
        self.assertNotEqual(code, 0)
        self.assertIn('wall_s', err)
        self.assertNotIn('some text', err)

    def test_text_in_a_name_field_is_refused(self):
        for key in ('arm', 'model', 'task', 'version'):
            code, _, err = convert(ROW | {key: 'two words'})
            self.assertNotEqual(code, 0, key)
            self.assertIn(key, err)

    def test_harness_errors_are_skipped(self):
        self.assertEqual(convert(ROW | {'harness_error': 'x'})[1], [])


if __name__ == '__main__':
    unittest.main()
