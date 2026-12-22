import html
import json
import re
import unittest
from pathlib import Path

from build import BLOCK

SITE = Path(__file__).resolve().parent
PAGE = (SITE / 'article.html').read_text()
TEXT = ' '.join(html.unescape(re.sub(r'<[^>]+>', '', PAGE)).split())
BENCHES = {b['id']: b['rows'] for b in json.loads((SITE / 'data.json').read_text())['benches']}
CLIS = {'Human 1': BENCHES['final1'], 'AI 1': BENCHES['final1'], 'AI 2': BENCHES['final2']}


def runs(version, model=None):
    cli = version.split()[0].lower()
    return [r for r in CLIS[version] if r['cli'] == cli and model in (None, r['model'])]


def rate(rs):
    return f"{100 * sum(r['ok'] for r in rs) / len(rs):.1f}%"


def mean_tokens(version):
    rs = runs(version)
    return sum(r['context_tokens'] for r in rs) / len(rs)


def cells():
    return [[html.unescape(re.sub(r'<[^>]+>', '', c)) for c in re.findall(r'<td>(.*?)</td>', row)]
            for row in re.findall(r'<tr>(<td>.*?)</tr>', PAGE)]


class Article(unittest.TestCase):
    def test_results_table_matches_the_published_runs(self):
        for model in ('haiku', 'sonnet'):
            for version in ('Human 1', 'AI 1'):
                rs = runs(version, model)
                want = f"{sum(r['ok'] for r in rs)} of {len(rs)} ({rate(rs)})"
                self.assertIn([model.capitalize(), version.split()[0], want], [c[:3] for c in cells()])

    def test_versions_table_matches_the_published_runs(self):
        for version in CLIS:
            [row] = [c for c in cells() if c[0].startswith(version)]
            self.assertEqual(row[2:], [rate(runs(version)), f'{mean_tokens(version) / 1000:.1f}K'])

    def test_extra_tokens_match_the_published_runs(self):
        first, second = (100 * (mean_tokens(v) / mean_tokens('Human 1') - 1) for v in ('AI 1', 'AI 2'))
        self.assertIn(f'about {first:.0f}% more tokens', TEXT)
        self.assertIn(f'used about {second:.0f}% more tokens than the human CLI instead of {first:.0f}%', TEXT)

    def test_holds_nothing_private(self):
        self.assertIsNone(BLOCK.search(PAGE))
        self.assertIsNone(re.search(r'notion|slack|localhost|127\.0\.0\.1|discussion|[\w.]+@[\w-]+\.\w', PAGE, re.I))
        hosts = set(re.findall(r'(?:href|src)="https?://([^/"]+)', PAGE))
        self.assertLessEqual(hosts, {'github.com', 'clig.dev', 'www.langchain.com'})

    def test_links_inside_the_site_exist(self):
        home = (SITE / 'index.html').read_text()
        self.assertIn('href="article.html"', home)
        for name, anchor in re.findall(r'href="([\w.]+\.(?:html|css))(?:#([\w-]+))?"', PAGE):
            self.assertTrue((SITE / name).exists(), name)
            if anchor:
                self.assertIn(f'id="{anchor}"', (SITE / name).read_text())


if __name__ == '__main__':
    unittest.main()
