import sys, re
from collections import deque
players, worth = map(int, re.findall(r"\d+", sys.stdin.read()))
def high(top):
    d, s = deque([0]), [0] * players
    for m in range(1, top + 1):
        if m % 23 == 0:
            d.rotate(7); s[m % players] += m + d.pop(); d.rotate(-1)
        else:
            d.rotate(-1); d.append(m)
    return max(s)
print(high(worth)); print(high(100 * worth))
