import sys, heapq
d = list(map(int, sys.stdin.read().strip()))
blocks = []
for i, n in enumerate(d):
    blocks += [i // 2 if i % 2 == 0 else -1] * n
i, j, p1 = 0, len(blocks) - 1, 0
while i <= j:
    if blocks[i] != -1:
        p1 += i * blocks[i]; i += 1
    elif blocks[j] == -1:
        j -= 1
    else:
        p1 += i * blocks[j]; i += 1; j -= 1
print(p1)
files, heaps, pos = [], [[] for _ in range(10)], 0
for i, n in enumerate(d):
    if i % 2 == 0:
        files.append((i // 2, pos, n))
    elif n:
        heapq.heappush(heaps[n], pos)
    pos += n
p2 = 0
for fid, fpos, size in reversed(files):
    best = None
    for s in range(size, 10):
        if heaps[s] and heaps[s][0] < fpos and (best is None or heaps[s][0] < best[0]):
            best = (heaps[s][0], s)
    if best:
        gpos, s = best
        heapq.heappop(heaps[s])
        if s > size:
            heapq.heappush(heaps[s - size], gpos + size)
        fpos = gpos
    p2 += fid * sum(range(fpos, fpos + size))
print(p2)
