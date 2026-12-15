import random, sys
random.seed(int(sys.argv[1]))
n = 100
for _ in range(n):
    print("".join(random.choices("O.#", weights=[3, 6, 1])[0] for _ in range(n)))
