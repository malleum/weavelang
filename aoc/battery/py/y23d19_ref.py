import sys, re, math
wf_text, parts_text = sys.stdin.read().strip().split("\n\n")
flows = {}
for line in wf_text.splitlines():
    name, body = line[:-1].split("{")
    rules = []
    for r in body.split(","):
        m = re.fullmatch(r"([xmas])([<>])(\d+):(\w+)", r)
        rules.append((m[1], m[2], int(m[3]), m[4]) if m else (None, None, None, r))
    flows[name] = rules
def accepted(p, name="in"):
    while name not in "AR":
        for c, op, n, to in flows[name]:
            if c is None or (op == "<" and p[c] < n) or (op == ">" and p[c] > n):
                name = to
                break
    return name == "A"
total = 0
for line in parts_text.splitlines():
    p = dict(zip("xmas", map(int, re.findall(r"\d+", line))))
    if accepted(p):
        total += sum(p.values())
print(total)
def count(box, name):
    if any(lo > hi for lo, hi in box.values()):
        return 0
    if name == "R": return 0
    if name == "A": return math.prod(hi - lo + 1 for lo, hi in box.values())
    out = 0
    for c, op, n, to in flows[name]:
        if c is None:
            return out + count(box, to)
        lo, hi = box[c]
        yes, no = ((lo, min(hi, n - 1)), (max(lo, n), hi)) if op == "<" else ((max(lo, n + 1), hi), (lo, min(hi, n)))
        out += count({**box, c: yes}, to)
        box = {**box, c: no}
    return out
print(count({c: (1, 4000) for c in "xmas"}, "in"))
