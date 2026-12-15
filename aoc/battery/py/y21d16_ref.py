import sys, math
h = sys.stdin.read().strip()
bits = "".join(f"{int(c, 16):04b}" for c in h)
vs = 0
def parse(i):
    global vs
    v = int(bits[i:i+3], 2); t = int(bits[i+3:i+6], 2); i += 6; vs += v
    if t == 4:
        val = 0
        while True:
            g = bits[i:i+5]; i += 5
            val = val * 16 + int(g[1:], 2)
            if g[0] == "0": break
        return val, i
    subs = []
    if bits[i] == "0":
        L = int(bits[i+1:i+16], 2); i += 16; end = i + L
        while i < end:
            x, i = parse(i); subs.append(x)
    else:
        n = int(bits[i+1:i+12], 2); i += 12
        for _ in range(n):
            x, i = parse(i); subs.append(x)
    f = [sum, math.prod, min, max, None, lambda s: int(s[0] > s[1]), lambda s: int(s[0] < s[1]), lambda s: int(s[0] == s[1])][t]
    return f(subs), i
val, _ = parse(0)
print(vs); print(val)
