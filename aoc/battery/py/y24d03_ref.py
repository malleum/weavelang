import re, sys
s = sys.stdin.read()
p1 = sum(int(a) * int(b) for a, b in re.findall(r"mul\((\d{1,3}),(\d{1,3})\)", s))
on, p2 = True, 0
for m in re.finditer(r"mul\((\d{1,3}),(\d{1,3})\)|do\(\)|don't\(\)", s):
    t = m.group(0)
    if t == "do()":
        on = True
    elif t == "don't()":
        on = False
    elif on:
        p2 += int(m.group(1)) * int(m.group(2))
print(p1)
print(p2)
