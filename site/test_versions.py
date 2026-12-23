import html
import json
import re
import unittest
from pathlib import Path

SITE = Path(__file__).resolve().parent
PAGE = (SITE / 'index.html').read_text()
BENCHES = json.loads((SITE / 'data.json').read_text())['benches']


def section(name):
    return PAGE.split(f'<section id="{name}">')[-1].split('</section>')[0]


def text(part):
    return ' '.join(html.unescape(re.sub(r'<[^>]+>', ' ', part)).split())


class Versions(unittest.TestCase):
    def test_every_bench_names_the_version_of_both_clis(self):
        for b in BENCHES:
            with self.subTest(b['id']):
                self.assertEqual(set(b.get('versions', {})), {'human', 'ai'})
                self.assertTrue(all(re.fullmatch(r'V\d|draft \d', v) for v in b['versions'].values()))
                for name, cli in (('human CLI', 'human'), ('AI CLI', 'ai')):
                    self.assertIn(f"{name} {b['versions'][cli]}", b['title'])

    def test_the_article_benches_show_v1(self):
        by_id = {b['id']: b['versions'] for b in BENCHES}
        self.assertEqual((by_id['final1'], by_id['final2']), ({'human': 'V1', 'ai': 'V1'}, {'human': 'V1', 'ai': 'V2'}))

    def test_the_page_says_that_the_article_uses_the_best_version(self):
        said = text(section('versions'))
        self.assertIn('The article uses V1, the best version of the AI CLI so far.', said)
        self.assertIn('I keep experimenting with V2, V3 and later versions to find the best technology possible.', said)
        rate = lambda name: '{:.1f}%'.format(100 * sum(r['ok'] for r in rows(name)) / len(rows(name)))
        self.assertIn(f"V1 passed {rate('final1')} of its runs, V2 {rate('final2')}", said)

    def test_every_version_shown_is_explained(self):
        said = text(section('versions'))
        for b in BENCHES:
            for name, cli in (('Human CLI', 'human'), ('AI CLI', 'ai')):
                v = b['versions'][cli]
                self.assertIn(f'{name} {v}' if v[0] == 'V' else 'Drafts 1 to 5', said)

    def test_the_newest_round_names_the_version_of_every_cli(self):
        names = [html.unescape(x) for x in re.findall(r'<tr><td>(.*?)</td>', section('new-tasks'))]
        self.assertEqual(len(names), 5)
        for name in names:
            self.assertRegex(name, r'(Human|AI) CLI V\d')

    def test_the_tables_show_the_version_of_the_chosen_bench(self):
        self.assertIn('versions[c]', (SITE / 'app.js').read_text())
        self.assertNotRegex(section('tasks-by-cli'), r'>(Human|AI) CLI<')


def rows(bench):
    return [r for b in BENCHES if b['id'] == bench for r in b['rows'] if r['cli'] == 'ai']


if __name__ == '__main__':
    unittest.main()
