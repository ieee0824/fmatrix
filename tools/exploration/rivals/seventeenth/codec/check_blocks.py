"""Exact mask counts for partitions of 128 into full nonempty lookup alphabets."""


def partitions(cols=128, budget=255, d=7):
    """Order by decreasing widths. A zero count is legal at any width."""
    if d == 1:
        if cols <= budget:
            yield (cols,)
        return
    w = (1 << d)-1
    for n in range(min(cols//d, budget//w)+1):
        for prefix in partitions(cols-n*d, budget-n*w, d-1):
            yield (*prefix, n)


def capacity(counts):
    a = [1, 0, 0, 0]
    for d, count in enumerate(counts, 1):
        for _ in range(count):
            for j in (3, 2, 1):
                a[j] += a[j-1]*((1 << d)-1)
    return sum(a), a[1]


def check():
    by_width = ((6486, 54), (0, 0), (0, 0), (130932, 1188),
                (901488, 9072), (3709692, 47628), (7605672, 216648))
    for d, (base, step) in enumerate(by_width, 1):
        w = (1 << d)-1
        for s in range(128, 256):
            actual = 5*(3*s+3-2*w)*w*w-(1428-252*s)*d-(213*s-997)*w
            if actual != base+(s-128)*step:
                raise AssertionError((d, s))
    all_cases = []
    for counts in partitions():
        f, s = capacity(counts)
        cost = sum(n*(base+(s-128)*step) for n, (base, step) in zip(counts, by_width))
        if 30*f+cost != 5*s**3-198*s*s+33283*s-182754:
            raise AssertionError(counts)
        all_cases.append((2*f, counts, s))
    for budget, n, optimum, widths in ((254, 16235, 5161266, (1, 26, 25)),
                                       (255, 16654, 5218864, (4, 23, 26))):
        cases = sorted(item for item in all_cases if item[2] <= budget)
        best = cases[-1]
        if len(cases) != n or best != (optimum, widths+(0,)*4, budget) or cases[-2][0] >= optimum:
            raise AssertionError((len(cases), cases[-2:]))
        print("budget", budget, "partitions", n, "optimum", optimum, "width counts", *widths)


if __name__ == "__main__":
    check()
