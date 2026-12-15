import sys
cups = list(map(int, sys.stdin.read().strip()))
def play(cups, total, moves):
    nxt = [0] * (total + 1)
    order = cups + list(range(len(cups) + 1, total + 1))
    for a, b in zip(order, order[1:] + order[:1]): nxt[a] = b
    cur = order[0]
    for _ in range(moves):
        a = nxt[cur]; b = nxt[a]; c = nxt[b]
        nxt[cur] = nxt[c]
        d = cur - 1 or total
        while d in (a, b, c): d = d - 1 or total
        nxt[c] = nxt[d]; nxt[d] = a
        cur = nxt[cur]
    return nxt
n = play(cups, len(cups), 100)
out, x = [], n[1]
while x != 1: out.append(str(x)); x = n[x]
print("".join(out))
n = play(cups, 1_000_000, 10_000_000)
print(n[1] * n[n[1]])
