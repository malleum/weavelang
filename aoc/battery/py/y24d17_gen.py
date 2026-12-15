import random, sys
random.seed(int(sys.argv[1]))

def run(prog, a):
    b = c = ip = 0
    out = []
    while ip < len(prog):
        op, x = prog[ip], prog[ip + 1]
        k = [0, 1, 2, 3, a, b, c, 7][x]
        ip += 2
        if op == 0: a >>= k
        elif op == 1: b ^= x
        elif op == 2: b = k % 8
        elif op == 3 and a != 0: ip = x
        elif op == 4: b ^= c
        elif op == 5: out.append(k % 8)
        elif op == 6: b = a >> k
        elif op == 7: c = a >> k
    return out

# The shape every real input has: B from the low bits of A, a shift of A by
# B into C, two xors, an output, and A shifted down by three. Real inputs
# always have an answer to part two, so draw until this one does.
while True:
    x, y = random.randint(1, 7), random.randint(1, 7)
    mid = [[1, y], [4, random.randint(0, 7)]]
    random.shuffle(mid)
    tail = [[0, 3], [5, 5]]
    random.shuffle(tail)
    prog = [2, 4, 1, x, 7, 5] + mid[0] + mid[1] + tail[0] + tail[1] + [3, 0]
    cands = [0]
    for i in range(len(prog) - 1, -1, -1):
        cands = [a * 8 + d for a in cands for d in range(8) if run(prog, a * 8 + d) == prog[i:]]
    if cands:
        break
print(f"Register A: {random.randint(1, 8**15)}\nRegister B: 0\nRegister C: 0\n\nProgram: " + ",".join(map(str, prog)))
