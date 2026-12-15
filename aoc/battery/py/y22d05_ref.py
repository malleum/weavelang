import sys
pic, moves = sys.stdin.read().split("\n\n")
lines = pic.split("\n")
n = len(lines[-1].split())
st = [[] for _ in range(n)]
for line in lines[:-1]:
    for i in range(n):
        c = line[1 + 4 * i] if 1 + 4 * i < len(line) else " "
        if c != " ":
            st[i].append(c)
def go(keep):
    s = [list(x) for x in st]
    for m in moves.strip().split("\n"):
        k, f, t = map(int, m.split()[1::2])
        lifted = s[f - 1][:k]
        s[f - 1] = s[f - 1][k:]
        s[t - 1] = (lifted if keep else lifted[::-1]) + s[t - 1]
    return "".join(x[0] for x in s if x)
print(go(False)); print(go(True))
