import json
import re
import unittest
from pathlib import Path

SITE = Path(__file__).resolve().parent
BENCHES = json.loads((SITE / 'data.json').read_text())['benches']


def passed(rows, cli):
    rs = [r for r in rows if r['cli'] == cli]
    return sum(r['ok'] for r in rs), len(rs)


def tokens(rows, cli):
    rs = [r['context_tokens'] for r in rows if r['cli'] == cli]
    return sum(rs) / len(rs)


class Final(unittest.TestCase):
    def test_the_page_opens_on_the_best_ai_cli(self):
        self.assertEqual([b['id'] for b in BENCHES[:2]], ['final1', 'final2'])
        self.assertIn('What not to do', BENCHES[1]['title'])

    def test_the_text_of_both_final_benches_matches_their_runs(self):
        for b in BENCHES[:2]:
            for cli, name in (('ai', 'AI CLI'), ('human', 'human CLI')):
                n, total = passed(b['rows'], cli)
                self.assertIn(f'{name} {n:,} of {total:,} ({100 * n / total:.1f}%)', b['about'])
            more = round(100 * (tokens(b['rows'], 'ai') / tokens(b['rows'], 'human') - 1))
            self.assertEqual(re.findall(r'(\d+)% more tokens', b['about']), [str(more)])


if __name__ == '__main__':
    unittest.main()
