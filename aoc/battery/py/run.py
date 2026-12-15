"""Build every solution in the battery and compare it with its Python twin
over the examples and over freshly generated inputs.

    WV=path/to/weave SEEDS=3 python3 aoc/battery/py/run.py [yYYdDD ...]
"""
import glob, os, subprocess, sys, tempfile, time

HERE = os.path.dirname(os.path.abspath(__file__))
BATTERY = os.path.dirname(HERE)
WV = os.environ["WV"]


def run(cmd, inp):
    t = time.time()
    r = subprocess.run(cmd, input=inp, capture_output=True, text=True, timeout=600)
    return r, time.time() - t


def main(names):
    bad = 0
    sols = sorted(glob.glob(os.path.join(BATTERY, "y*.weave")))
    with tempfile.TemporaryDirectory() as tmp:
        for sol in sols:
            name = os.path.basename(sol)[: -len(".weave")]
            if names and name not in names:
                continue
            exe = os.path.join(tmp, name)
            r, _ = run([WV, "build", "-o", exe, sol], "")
            if r.returncode != 0:
                print(f"{name}: BUILD FAILED\n{r.stderr}")
                bad += 1
                continue
            inputs = [(os.path.basename(p), open(p).read()) for p in sorted(glob.glob(os.path.join(BATTERY, name + ".*.in")))]
            gen = os.path.join(HERE, name + "_gen.py")
            if os.path.exists(gen):
                for seed in range(1, 1 + int(os.environ.get("SEEDS", "3"))):
                    g = subprocess.run([sys.executable, gen, str(seed)], capture_output=True, text=True)
                    inputs.append((f"seed{seed}", g.stdout))
            for label, inp in inputs:
                want, pt = run([sys.executable, os.path.join(HERE, name + "_ref.py")], inp)
                got, wt = run([exe], inp)
                if got.returncode != 0 or got.stdout.strip() != want.stdout.strip():
                    bad += 1
                    print(f"{name}/{label}: MISMATCH (python {pt:.2f}s, weave {wt:.2f}s)")
                    print("  want:", want.stdout.strip()[:300].replace("\n", " | "))
                    print("   got:", got.stdout.strip()[:300].replace("\n", " | "), got.stderr.strip()[:500])
                else:
                    print(f"{name}/{label}: ok   python {pt:6.2f}s  weave {wt:6.2f}s")
    print("FAILURES:", bad)
    return bad


if __name__ == "__main__":
    sys.exit(1 if main(sys.argv[1:]) else 0)
