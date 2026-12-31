#!/usr/bin/env python3
"""Layout contract for the Windows setup form (edge/packaging/setup-wizard.ps1).

No PowerShell and no Windows needed: the control geometry is read from the source
and checked. This is what a screenshot alone cannot do reliably: a button placed
on top of another button still renders, and the hidden one is simply unreachable.
Overlap is a real defect, so it is a test, not a review note.
"""
import pathlib
import re
import sys

SOURCE = pathlib.Path(__file__).resolve().parent.parent / 'edge/packaging/setup-wizard.ps1'
FORM_WIDTH = 700
REQUIRED = ('Secure connect', 'Use server as time')

BUTTON = re.compile(r"^Button '(?P<text>[^']*)'\s+(?P<x>\d+)\s+(?P<y>\d+)\s+(?P<w>\d+)\s*\{")
LABEL = re.compile(r"Label '(?P<text>[^']*)'\s+(?P<y>\d+)\s*$")
FIELD = re.compile(r"=Field\s+(?P<y>\d+)\s*$")
BOX = re.compile(r"\.Location=New-Object System\.Drawing\.Point\((?P<x>\d+),(?P<y>\d+)\);.*?"
                 r"\.Size=New-Object System\.Drawing\.Size\((?P<w>\d+),(?P<h>\d+)\)")
SCROLL = re.compile(r"AutoScrollMinSize=New-Object System\.Drawing\.Size\(0,(?P<h>\d+)\)")


def parse(text):
    """Every control placed with an explicit rectangle, in source order."""
    items = []
    for number, line in enumerate(text.splitlines(), 1):
        match = BUTTON.match(line)
        if match:
            items.append(('button', match['text'], int(match['x']), int(match['y']), int(match['w']), 38, number))
            continue
        match = LABEL.search(line)
        if match and 'function Label' not in line:
            items.append(('label', match['text'], 22, int(match['y']), 635, 30, number))
            continue
        match = FIELD.search(line)
        if match and 'function Field' not in line:
            items.append(('field', 'field', 22, int(match['y']), 635, 28, number))
            continue
        match = BOX.search(line)
        if match:
            items.append(('box', 'box', int(match['x']), int(match['y']), int(match['w']), int(match['h']), number))
    return items


def overlaps(a, b):
    ax, ay, aw, ah = a[2], a[3], a[4], a[5]
    bx, by, bw, bh = b[2], b[3], b[4], b[5]
    return (min(ax + aw, bx + bw) - max(ax, bx) > 0) and (min(ay + ah, by + bh) - max(ay, by) > 0)


def main():
    text = SOURCE.read_text()
    items = parse(text)
    if len(items) < 20:
        raise SystemExit('Only %d controls parsed from the form; the source shape changed.' % len(items))
    scroll = SCROLL.search(text)
    if not scroll:
        raise SystemExit('The form has no AutoScrollMinSize; the lower controls would be unreachable.')
    extent = int(scroll['h'])
    failures = []

    for item in items:
        kind, text_of, x, y, width, height, number = item
        if x < 0 or x + width > FORM_WIDTH:
            failures.append('line %d: %s "%s" is outside the %d px form width (%d..%d)'
                            % (number, kind, text_of, FORM_WIDTH, x, x + width))
        if y + height > extent:
            failures.append('line %d: %s "%s" ends at %d, below the scrollable extent %d'
                            % (number, kind, text_of, y + height, extent))

    for index, first in enumerate(items):
        for second in items[index + 1:]:
            if overlaps(first, second):
                failures.append('line %d and line %d overlap: %s "%s" and %s "%s"'
                                % (first[6], second[6], first[0], first[1], second[0], second[1]))

    seen = {}
    for item in items:
        if item[0] == 'button':
            seen[item[1]] = seen.get(item[1], 0) + 1
    for text_of, count in seen.items():
        if count > 1:
            failures.append('%d buttons are labelled "%s"; a click test cannot address one' % (count, text_of))
    for text_of in REQUIRED:
        if seen.get(text_of) != 1:
            failures.append('the required button "%s" is missing' % text_of)

    if failures:
        print('FAIL Windows setup form layout:', file=sys.stderr)
        for failure in failures:
            print('  ' + failure, file=sys.stderr)
        return 1
    print('PASS Windows setup form layout: %d controls, no overlap, inside %d px and the %d px scroll extent, '
          'each button reachable by its own label.' % (len(items), FORM_WIDTH, extent))
    return 0


if __name__ == '__main__':
    sys.exit(main())
