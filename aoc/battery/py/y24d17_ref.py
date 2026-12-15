import re, sys
nums = list(map(int, re.findall(r"\d+", sys.stdin.read())))
A, B, C, prog = nums[0], nums[1], nums[2], nums[3:]
def run(a, b, c):
    ip, out = 0, []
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
print(",".join(map(str, run(A, B, C))))
cands = [0]
for i in range(len(prog) - 1, -1, -1):
    cands = [a * 8 + d for a in cands for d in range(8) if run(a * 8 + d, 0, 0) == prog[i:]]
print(min(cands) if cands else 0)
