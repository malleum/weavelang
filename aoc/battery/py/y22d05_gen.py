import random, sys
random.seed(int(sys.argv[1]))
n = 9
st = [[random.choice("ABCDEFGHIJKLMNOPQRSTUVWXYZ") for _ in range(random.randint(2, 8))] for _ in range(n)]
h = max(len(s) for s in st)
rows = []
for r in range(h):
    row = []
    for s in st:
        idx = len(s) - h + r
        row.append(f"[{s[idx]}]" if idx >= 0 else "   ")
    rows.append(" ".join(row))
rows.append(" " + "   ".join(str(i + 1) for i in range(n)) + " ")
sim = [list(s) for s in st]
moves = []
for _ in range(500):
    f = random.choice([i for i in range(n) if sim[i]])
    t = random.choice([i for i in range(n) if i != f])
    k = random.randint(1, len(sim[f]))
    moves.append(f"move {k} from {f+1} to {t+1}")
    sim[t] = sim[f][:k] + sim[t]; sim[f] = sim[f][k:]
print("\n".join(rows) + "\n\n" + "\n".join(moves))
