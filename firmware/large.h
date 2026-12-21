// On-board size sweep. No per-product USB traffic. These workspaces are
// disjoint from the command header, its reply, and the resident monitor.
// A large result can overlap cached inputs, so invalidate those slots.
#define BIG_A ((float *)0x02100000u)
#define BIG_B ((float *)0x07100000u)
#define BIG_C ((float *)0x0b100000u)
#define BOOK ((u32 *)0x06200000u)
#define BOOK_END ((u32 *)0x06f00000u)
typedef union {
  u32 u;
  float f;
} scalar;
static u32 step_rng(u32 *state) {
  u32 x = *state;
  x ^= x << 13;
  x ^= x >> 17;
  x ^= x << 5;
  *state = x;
  return x;
}
static void generate_pair(float *a, float *b, u32 n, u32 seed, u32 vocab, u32 width) {
  float templates[16 * 128];
  for (u32 p = 0; p < n; p += width) {
    u32 d = small(width, n - p);
    for (u32 i = 0; i < d * vocab; i++) {
      u32 u = step_rng(&seed);
      int v = (int)(u & 15) + 1;
      templates[i] = (u & 16) ? (float)v : -(float)v;
    }
    for (u32 i = 0; i < n; i++) {
      u32 v = step_rng(&seed), id = v & (vocab - 1);
      scalar s = {((126 + ((v >> 16) & 3)) << 23) | (v & 0x80000000)};
      for (u32 l = 0; l < d; l++)
        a[i * n + p + l] = templates[id * d + l] * s.f;
    }
  }
  for (u32 i = 0; i < n * n; i++)
    b[i] = (float)((int)(step_rng(&seed) & 15) - 8);
}
// Fit the codebook from A alone. Input values are finite, nonzero
// dyadics in [0.5,64] in magnitude. No generator IDs are reused.
static u32 *encode_left(const float *a, u32 n, u32 width, u32 scaled) {
  u32 *out = BOOK;
  for (u32 p = 0; p < n; p += width) {
    u32 d = small(n - p, width), r = 0;
    if ((u32)(BOOK_END - out) < 2 + n + 128 * d)
      return 0;
    *out++ = d;
    u32 *rank = out++;
    float *rows = (float *)out;
    u32 *codes = (u32 *)0x06f00000u;
    for (u32 i = 0; i < n; i++) {
      const float *x = a + i * n + p;
      u32 id = 0;
      scalar factor = {0x3f800000};
      for (; id < r; id++) {
        const float *y = rows + id * d;
        if (scaled) {
          scalar u = {.f = x[0]}, v = {.f = y[0]};
          if ((u.u ^ v.u) & 0x7fffff)
            continue;
          factor.u =
              ((u.u ^ v.u) & 0x80000000) | ((u.u & 0x7f800000) - (v.u & 0x7f800000) + 0x3f800000);
        }
        u32 j = 0;
        for (; j < d; j++)
          if (factor.f * y[j] != x[j])
            break;
        if (j == d)
          break;
      }
      if (id == r) {
        if (r == 128)
          return 0;
        for (u32 j = 0; j < d; j++)
          rows[r * d + j] = x[j];
        r++;
        factor.u = 0x3f800000;
      }
      codes[i] = factor.u | id;
    }
    *rank = r;
    out += r * d;
    for (u32 i = 0; i < n; i++)
      *out++ = codes[i];
  }
  return out;
}
// Every product and partial sum fits exactly in float32 (multiples of
// 1/2 of magnitude <=4096*64*8). Use two independent signed projections
// and checksum every output bit apart from the sign of zero.
static int projections(const float *a, const float *b, const float *c, u32 n, u32 seed) {
  double *br = (double *)0x06f00000u;
  int *signs = (int *)0x06f10000u;
  for (u32 pass = 0; pass < 2; pass++) {
    for (u32 j = 0; j < n; j++)
      signs[j] = (step_rng(&seed) & 1) ? 1 : -1;
    for (u32 i = 0; i < n; i++) {
      double v = 0;
      for (u32 j = 0; j < n; j++)
        v += b[i * n + j] * signs[j];
      br[i] = v;
    }
    for (u32 i = 0; i < n; i++) {
      double v = 0;
      for (u32 j = 0; j < n; j++)
        v += a[i * n + j] * br[j] - (double)c[i * n + j] * signs[j];
      if (v != 0)
        return 0;
    }
  }
  return 1;
}
// Convert the already fitted dictionary in place. The first group
// header uses the same two words as before, subsequent headers only one.
// Temporary IDs use at most 16 * 4096 * 2 bytes in the projection scratch
// region, which is idle until verification. Include this pass in encoding.
static u32 *pack_row16(u32 *end, u32 n) {
  u32 *p = BOOK, *dst = BOOK;
  halfword *tmp = (halfword *)0x06f00000u;
  while (p < end) {
    u32 *next = p, rows = 0, num = 0;
    while (next < end && num < 16 && rows + next[1] <= 128) {
      rows += next[1];
      next += 2 + next[0] * next[1] + n;
      num++;
    }
    u32 *header = dst++;
    rows = 0;
    for (u32 g = 0; g < num; g++) {
      u32 d = *p++, r = *p++;
      *dst++ = d | (r << 16);
      for (u32 i = 0; i < r * d; i++)
        *dst++ = *p++;
      for (u32 i = 0; i < n; i++) {
        u32 old = *p++;
        tmp[i * num + g] = (halfword)((old >> 16) | (rows + (old & 127)));
      }
      rows += r;
    }
    *header = num;
    if ((n * num) & 1)
      tmp[n * num] = 0;
    for (u32 i = 0; i < n * num; i += 2)
      *dst++ = (u32)tmp[i] | ((u32)tmp[i + 1] << 16);
  }
  return dst;
}

static u32 large_product(const u32 *x, u32 *out, u32 cap) {
  u32 n = x[1], kind = x[2] & 0x7fffffff, seed = x[3], vocab = x[4], width = x[5];
  int measure = x[2] >> 31, divide64 = n >= 1024;
  if (cap < (measure ? 76u : 32u) || n < 4 || n > 4096 || kind > 16 || !seed || !vocab ||
      vocab > 16 || (vocab & (vocab - 1)) ||
      !width || width > 128)
    return 0;
  float *a = BIG_A, *b = BIG_B, *c = BIG_C;
  u32 before = NOW;
  generate_pair(a, b, n, seed, vocab, width);
  u32 gen = NOW - before;
  u32 *end = 0, pack = 0;
  totals sum_pmu;
  sum_pmu.ticks = sum_pmu.access = sum_pmu.miss = 0;
  sum_pmu.flags = sum_pmu.parts = 0;
  totals *stats = measure && divide64 ? &sum_pmu : 0;
  if (measure && !profile_begin(&sum_pmu.current, divide64))
    return 0;
  if (kind && kind != 4 && kind != 6 && kind < 9) {
    before = NOW;
    end = encode_left(a, n, width, kind == 2 || kind == 3 || kind == 7);
    if (end && kind >= 7)
      end = pack_row16(end, n);
    pack = NOW - before;
    if (!end)
      goto invalid;
  }
  before = NOW;
  if (kind >= 9) {
    // Large IDs 9..10 select raw modes 35..36, IDs 11..16 select 39..44.
    u32 mode = kind <= 10 ? kind + 26 : kind + 28;
    if (!quad_product(c, 0, 0, n, n, n, a, b, mode, stats))
      goto invalid;
  } else if (kind >= 7) {
    if (!fuse_panels(c, BOOK, end, b, n, n, n, 0, 0, 1, stats))
      goto invalid;
  } else if (kind == 6) {
    if (!wide_product(c, 0, 0, n, n, n, a, b, 0, stats))
      goto invalid;
  } else if (kind == 4)
    stripe(c, a, b, n, n, n, stats);
  else if (kind == 3 || kind == 5) {
    if (!fuse_panels(c, BOOK, end, b, n, n, n, 0, 0, 0, stats))
      goto invalid;
  } else if (kind) {
    if (!dictionary(c, BOOK, end, b, n, n, n))
      goto invalid;
  } else
    panel(c, a, b, n, n, n, 1);
  u32 elapsed = NOW - before;
  if (measure)
    profile_slice(&sum_pmu, 0);
  if (!projections(a, b, c, n, seed ^ 0xf76831bd))
    return 0;
  u32 sum = 0;
  for (u32 i = 0; i < n * n; i++) {
    scalar v = {.f = c[i]};
    sum = sum * 16777619u ^ (v.f == 0 ? 0 : v.u);
  }
  for (u32 i = 0; i < 8; i++)
    ((volatile u32 *)(0xc000000 + i * 0x800000))[1] = 0;
  out[0] = elapsed;
  out[1] = pack;
  out[2] = sum;
  out[3] = APP_VERSION;
  out[4] = end ? (u32)(end - BOOK) * 4 : 4 * n * n;
  out[5] = gen;
  out[6] = n;
  out[7] = kind;
  if (measure) {
    out[8] = (u32)sum_pmu.ticks;
    out[9] = divide64 ? 64 : 1;
    out[10] = (u32)sum_pmu.access;
    out[11] = (u32)sum_pmu.miss;
    out[12] = sum_pmu.flags;
    out[13] = sum_pmu.current.midr;
    out[14] = sum_pmu.current.cachetype;
    out[15] = (u32)(sum_pmu.ticks >> 32);
    out[16] = (u32)(sum_pmu.access >> 32);
    out[17] = (u32)(sum_pmu.miss >> 32);
    out[18] = sum_pmu.parts;
    return 76;
  }
  return 32;
invalid:
  if (measure)
    profile_slice(&sum_pmu, 0);
  return 0;
}
