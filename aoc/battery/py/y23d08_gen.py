import random, sys, string
random.seed(int(sys.argv[1]))
n = random.choice([263, 281, 293, 307])
instr = "".join(random.choice("LR") for _ in range(n))
used = set()
def name(last=None):
    while True:
        s = "".join(random.choice("BCDFGHJKMNPQSTVWXY") for _ in range(4)) + (last or random.choice("BCDFGHJKMNPQSTVWXY"))
        if s not in used:
            used.add(s)
            return s
lines = []
# Each ghost walks a ring of k*n nodes ending in a Z. The direction taken at a
# ring node is the instruction that comes up there; the other leads off to a
# decoy that loops on itself.
for g in range(6):
    k = random.choice([43, 47, 53, 59, 61, 67, 71, 73, 79])
    start = "AAA" if g == 0 else name("A")
    ring = [name() for _ in range(k * n - 1)] + ["ZZZ" if g == 0 else name("Z")]
    decoy = name()
    lines.append(f"{decoy} = ({decoy}, {decoy})")
    def link(node, step, nxt):
        right = instr[step % n] == "R"
        lines.append(f"{node} = ({decoy}, {nxt})" if right else f"{node} = ({nxt}, {decoy})")
    link(start, 0, ring[0])
    for j in range(len(ring)):
        link(ring[j], j + 1, ring[(j + 1) % len(ring)])
random.shuffle(lines)
print(instr + "\n\n" + "\n".join(lines))
