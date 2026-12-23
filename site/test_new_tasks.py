import html
import json
import re
import unittest
from collections import Counter
from pathlib import Path

from build import BLOCK

SITE = Path(__file__).resolve().parent
PAGE = (SITE / 'index.html').read_text()
SECTION = PAGE.split('<section id="new-tasks">')[-1].split('</section>')[0]
TEXT = ' '.join(html.unescape(re.sub(r'<[^>]+>', '', SECTION)).split())
FILE = (SITE.parent / 'results/new-tasks.jsonl').read_text()
ROWS = [json.loads(line) for line in FILE.splitlines()]
NAMES = {'human': 'Human CLI V2', 'ai': 'AI CLI V3 with its guide', 'ai-noguide': 'AI CLI V3 without the guide',
         'axi': 'AI CLI V3 changed to AXI, TOON output', 'axi-json': 'AI CLI V3 changed to AXI, JSON output'}


def of(arm, model=None):
    return [r for r in ROWS if r['arm'] == arm and model in (None, r['model'])]


def mean(arm, key):
    return sum(r[key] for r in of(arm)) / len(of(arm))


class NewTasks(unittest.TestCase):
    def test_the_file_holds_every_planned_run_once(self):
        runs = Counter((r['arm'], r['model'], r['task'], r['rep']) for r in ROWS)
        self.assertEqual((len(runs), set(runs.values())), (5 * 2 * 30 * 5, {1}))

    def test_the_table_matches_the_runs(self):
        cells = [[html.unescape(c) for c in re.findall(r'<td[^>]*>(.*?)</td>', row)] for row in re.findall(r'<tr>(<td.*?)</tr>', SECTION)]
        rate = lambda rs: f"{100 * sum(r['ok'] for r in rs) / len(rs):.1f}%"
        self.assertEqual(cells, [[name, f"{sum(r['ok'] for r in of(arm))} of {len(of(arm))}", rate(of(arm)), rate(of(arm, 'haiku')), rate(of(arm, 'sonnet')),
                                  f"{mean(arm, 'context_tokens') / 1000:.1f}K", f"{mean(arm, 'turns'):.1f}"] for arm, name in NAMES.items()])

    def test_the_text_matches_the_runs(self):
        more = lambda a, b, key: abs(round(100 * (mean(a, key) / mean(b, key) - 1)))
        self.assertIn(f"{more('ai', 'human', 'context_tokens')}% more tokens and took {more('ai', 'human', 'turns')}% more turns than the human CLI V2", TEXT)
        self.assertIn(f"it made {more('ai', 'human', 'tool_calls')}% more tool calls", TEXT)
        self.assertIn(f"{more('ai-noguide', 'ai', 'context_tokens')}% fewer tokens", TEXT)
        failed = Counter(r['task'] for r in ROWS if not r['ok'])
        self.assertIn(f'{30 - len(failed)} of the 30 tasks were passed in every run', TEXT)
        self.assertIn(f'one task made {max(failed.values())} of the {sum(failed.values())} failures', TEXT)

    def test_holds_numbers_only(self):
        self.assertIsNone(BLOCK.search(FILE + SECTION))
        self.assertEqual({k for r in ROWS for k, v in r.items() if isinstance(v, str)}, {'arm', 'model', 'task'})
        self.assertTrue(all(re.fullmatch(r'H-\d\d', r['task']) for r in ROWS))


if __name__ == '__main__':
    unittest.main()
