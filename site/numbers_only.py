#!/usr/bin/env python3
"""Print the runs of result files with nothing but their numbers. usage: numbers_only.py RESULTS.jsonl... > results/NAME.jsonl

Commands, answers, requests and checker notes are dropped: they can hold data of the machine the bench ran on.
"""
import json
import re
import sys

NAMES = ('arm', 'version', 'model', 'task')
NUMBERS = ('rep', 'ok', 'checker_ok', 'timed_out', 'wall_s', 'duration_s', 'turns', 'tool_calls', 'cli_calls', 'tsk_calls', 'failed_calls',
           'help_calls', 'unknown_calls', 'skill_calls', 'input_tokens', 'cache_read', 'cache_write', 'context_tokens', 'output_tokens', 'cost_usd')


def numbers(row):
    out = {}
    for k in NAMES:
        if k in row:
            if not re.fullmatch(r'[A-Za-z0-9-]{1,12}', str(row[k])):
                sys.exit(f'{k} is not a short name')
            out[k] = row[k]
    for k in NUMBERS:
        if k in row:
            if row[k] is not None and not isinstance(row[k], (bool, int, float)):
                sys.exit(f'{k} is not a number')
            out[k] = row[k]
    return out


if __name__ == '__main__':
    for path in sys.argv[1:]:
        for line in open(path):
            r = json.loads(line)
            if not r.get('harness_error'):
                print(json.dumps(numbers(r), separators=(',', ':')))
