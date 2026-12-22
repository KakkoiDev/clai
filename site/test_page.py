import unittest
from pathlib import Path

PAGE = ' '.join((Path(__file__).parent / 'index.html').read_text().split())


class PageTest(unittest.TestCase):
    def test_names_the_guide_each_cli_follows(self):
        intro = PAGE.split('class="lede"')[1].split('</p>')[0]
        self.assertIn('href="https://clig.dev"', intro)
        self.assertIn('href="https://www.langchain.com/blog/building-a-cli-for-coding-agents"', intro)


if __name__ == '__main__':
    unittest.main()
