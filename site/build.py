#!/usr/bin/env python3
"""Build site/data.json from the bench result files listed in site/sources.json.

Keeps only the fields the page shows, and refuses to write if any kept value matches a pattern in BLOCK
(local paths, credentials) or a word in $SITE_PRIVATE_WORDS (comma-separated).
"""
import json
import os
import re
import sys
from pathlib import Path

SITE = Path(__file__).resolve().parent
ROOT = SITE.parent
FIELDS = ('task', 'model', 'rep', 'ok', 'timed_out', 'wall_s', 'tool_calls', 'failed_calls', 'turns',
          'context_tokens', 'output_tokens', 'cost_usd')
BLOCK = re.compile(r'/Users/|/home/|/private/|/tmp/|sk-ant-|ghp_|github_pat_|xox[bp]-', re.I)


def arm(row):
    a = row['arm']
    return {'human': 'human', 'agent': 'ai', 'ai': 'ai'}[a]


def level(task):
    if task[:1] == 'L':
        return task.split('-')[0]
    return 'hard' if task[:1] == 'X' else 'easy'


def info(task, tasks):
    key = 'job' + task.split('-')[1] if task[:1] == 'L' else task
    return tasks[key]


def build(sources, tasks, prompts):
    benches = []
    for src in sources:
        rows = []
        for line in ''.join((ROOT / f).read_text() for f in src['files']).splitlines():
            r = json.loads(line)
            if r.get('harness_error'):
                continue
            row = {k: r.get(k) for k in FIELDS}
            row['cli'] = arm(r)
            row['level'] = level(r['task'])
            rows.append(row)
        benches.append({k: src[k] for k in ('id', 'title', 'about')} |
                       {'versions': src.get('versions', {}), 'prompts': src.get('prompts', {}), 'rows': rows})
    out = {'benches': benches, 'levels': tasks['levels'], 'tasks': {}}
    for b in benches:
        for r in b['rows']:
            t = r['task']
            if t not in out['tasks']:
                out['tasks'][t] = {'prompt': prompts[t], **info(t, tasks['tasks'])}
    return out


def check(text):
    m = BLOCK.search(text)
    for word in filter(None, os.environ.get('SITE_PRIVATE_WORDS', '').split(',')):
        m = m or re.search(re.escape(word.strip()), text, re.I)
    if m:
        sys.exit(f'refusing to publish: {m.group(0)!r} at {text[max(0, m.start() - 60):m.end() + 60]!r}')


def main():
    sources = json.loads((SITE / 'sources.json').read_text())
    tasks = json.loads((SITE / 'tasks.json').read_text())
    prompts = json.loads((SITE / 'prompts.json').read_text())
    text = json.dumps(build(sources, tasks, prompts), ensure_ascii=False, separators=(',', ':'))
    check(text)
    (SITE / 'data.json').write_text(text + '\n')
    print(f'wrote site/data.json ({len(text)} bytes)')


if __name__ == '__main__':
    main()
