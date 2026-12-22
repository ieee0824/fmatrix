// FMatrix application ABI 1. No heap, libc, OS or static writable state.
typedef unsigned char byte;
typedef unsigned u32;
#define NOW (*(volatile u32 *)0x20003004)
enum { MR = 16, KR = 64, NR = 8, APP_VERSION = 42 };
static void clear(float *p, u32 count) {
  for (u32 i = 0; i < count; i++)
    p[i] = 0;
}
static void naive(float *c, const float *a, const float *b, u32 m, u32 k, u32 n) {
  for (u32 i = 0; i < m; i++)
    for (u32 j = 0; j < n; j++) {
      float s = 0;
      for (u32 l = 0; l < k; l++)
        s += a[i * k + l] * b[l * n + j];
      c[i * n + j] = s;
    }
}
static void ikj(float *c, const float *a, const float *b, u32 m, u32 k, u32 n) {
  clear(c, m * n);
  for (u32 i = 0; i < m; i++)
    for (u32 l = 0; l < k; l++) {
      float v = a[i * k + l];
      for (u32 j = 0; j < n; j++)
        c[i * n + j] += v * b[l * n + j];
    }
}
static inline u32 small(u32 x, u32 y) { return x < y ? x : y; }
static void tile(float *c, const float *a, const float *b, u32 h, u32 d, u32 w, u32 n) {
  u32 i = 0;
  if (w == 8)
    for (; i + 1 < h; i += 2)
      for (u32 j = 0; j < 8; j += 4) {
        float *x = c + i * n + j, *y = x + n;
        float x0 = x[0], x1 = x[1], x2 = x[2], x3 = x[3], y0 = y[0], y1 = y[1], y2 = y[2],
              y3 = y[3];
        for (u32 l = 0; l < d; l++) {
          const float *v = b + l * 8 + j;
          float r = a[i * d + l], s = a[i * d + d + l];
          x0 += r * v[0];
          y0 += s * v[0];
          x1 += r * v[1];
          y1 += s * v[1];
          x2 += r * v[2];
          y2 += s * v[2];
          x3 += r * v[3];
          y3 += s * v[3];
        }
        x[0] = x0;
        x[1] = x1;
        x[2] = x2;
        x[3] = x3;
        y[0] = y0;
        y[1] = y1;
        y[2] = y2;
        y[3] = y3;
      }
  for (; i < h; i++)
    for (u32 l = 0; l < d; l++)
      for (u32 j = 0; j < w; j++)
        c[i * n + j] += a[i * d + l] * b[l * w + j];
}
extern void outer(float *, const float *, const float *, u32, u32, u32);
// Do not penalize a dense control just because the final panel has
// 3..7 columns. Stage the safe bounds into a zero-padded VFP tile.
// This slow edge is kept out of the full-width kernel's stack frame.
__attribute__((noinline)) static void padded_edge(float *c, const float *a, const float *b, u32 h,
                                                  u32 d, u32 w, u32 n) {
  float rhs[KR * NR], dst[MR * NR];
  for (u32 l = 0; l < d; l++) {
    for (u32 j = 0; j < NR; j++)
      rhs[l * NR + j] = j < w ? b[l * w + j] : 0;
  }
  u32 even = h & ~1u;
  for (u32 row = 0; row < even; row += MR) {
    u32 step = small(even - row, MR);
    for (u32 i = 0; i < step; i++) {
      for (u32 j = 0; j < NR; j++)
        dst[i * NR + j] = j < w ? c[(row + i) * n + j] : 0;
    }
    outer(dst, a + row * d, rhs, step, d, NR);
    for (u32 i = 0; i < step; i++)
      for (u32 j = 0; j < w; j++)
        c[(row + i) * n + j] = dst[i * NR + j];
  }
  if (even < h)
    tile(c + even * n, a + even * d, b, 1, d, w, n);
}
static void fast_tile(float *c, const float *a, const float *b, u32 h, u32 d, u32 w, u32 n) {
  if (w >= 3 && w < 8 && h >= 4 && d >= 8 && d <= KR) {
    padded_edge(c, a, b, h, d, w, n);
    return;
  }
  if (w == 8 && h >= 2) {
    u32 even = h & ~1u;
    outer(c, a, b, even, d, n);
    if (even == h)
      return;
    c += even * n;
    a += even * d;
    h = 1;
  }
  tile(c, a, b, h, d, w, n);
}
static void panel(float *c, const float *a, const float *b, u32 m, u32 k, u32 n, int fast) {
  float left[MR * KR], right[KR * NR];
  clear(c, m * n);
  for (u32 p = 0; p < k; p += KR) {
    u32 d = small(KR, k - p);
    for (u32 i = 0; i < m; i += MR) {
      u32 h = small(MR, m - i);
      for (u32 r = 0; r < h; r++)
        for (u32 l = 0; l < d; l++)
          left[r * d + l] = a[(i + r) * k + p + l];
      for (u32 j = 0; j < n; j += NR) {
        u32 w = small(NR, n - j);
        for (u32 l = 0; l < d; l++)
          for (u32 q = 0; q < w; q++)
            right[l * w + q] = b[(p + l) * n + j + q];
        if (fast)
          fast_tile(c + i * n + j, left, right, h, d, w, n);
        else
          tile(c + i * n + j, left, right, h, d, w, n);
      }
    }
  }
}
// A group contains a width, template count, templates, and one packed
// row descriptor per output row. The low 16 bits select a template,
// the high 16 bits are the upper half of an exact power of two.
static int dictionary(float *c, const u32 *src, const u32 *end, const float *b, u32 m, u32 k,
                      u32 n) {
  clear(c, m * n);
  float t[128 * NR], right[KR * NR];
  for (u32 p = 0; p < k;) {
    if (end - src < 2)
      return 0;
    u32 d = *src++, r = *src++;
    if (!d || d > k - p || !r || r > 128 || (u32)(end - src) < r * d + m)
      return 0;
    const float *a = (const float *)src;
    const u32 *ids = src + r * d;
    for (u32 j = 0; j < n; j += NR) {
      u32 w = small(NR, n - j);
      clear(t, r * w);
      for (u32 l = 0; l < d; l += KR) {
        u32 depth = small(KR, d - l);
        for (u32 z = 0; z < depth; z++)
          for (u32 q = 0; q < w; q++)
            right[z * w + q] = b[(p + l + z) * n + j + q];
        if (d == depth)
          fast_tile(t, a, right, r, d, w, w);
        else {
          float left[MR * KR];
          for (u32 i = 0; i < r; i += MR) {
            u32 h = small(MR, r - i);
            for (u32 z = 0; z < h; z++)
              for (u32 q = 0; q < depth; q++)
                left[z * depth + q] = a[(i + z) * d + l + q];
            fast_tile(t + i * w, left, right, h, depth, w, w);
          }
        }
      }
      for (u32 i = 0; i < m; i++) {
        u32 id = ids[i] & 65535;
        if (id >= r)
          return 0;
        union {
          u32 u;
          float f;
        } s = {ids[i] & 0xffff0000u};
        float *dst = c + i * n + j;
        const float *srcrow = t + id * w;
        if (w == 8) {
          // Scale one product row, accumulating subsequent groups in place.
          if (p == 0) {
            __asm__ volatile(
                "vldmia %1,{s0-s7}\n"
                "vmul.f32 s0,s0,%2\nvmul.f32 s1,s1,%2\nvmul.f32 s2,s2,%2\nvmul.f32 s3,s3,%2\n"
                "vmul.f32 s4,s4,%2\nvmul.f32 s5,s5,%2\nvmul.f32 s6,s6,%2\nvmul.f32 s7,s7,%2\n"
                "vstmia %0,{s0-s7}" ::"r"(dst),
                "r"(srcrow), "t"(s.f)
                : "memory", "s0", "s1", "s2", "s3", "s4", "s5", "s6", "s7");
          } else {
            __asm__ volatile(
                "vldmia %1,{s0-s7}\nvldmia %0,{s8-s15}\n"
                "vmla.f32 s8,s0,%2\nvmla.f32 s9,s1,%2\nvmla.f32 s10,s2,%2\nvmla.f32 s11,s3,%2\n"
                "vmla.f32 s12,s4,%2\nvmla.f32 s13,s5,%2\nvmla.f32 s14,s6,%2\nvmla.f32 s15,s7,%2\n"
                "vstmia %0,{s8-s15}" ::"r"(dst),
                "r"(srcrow), "t"(s.f)
                : "memory", "s0", "s1", "s2", "s3", "s4", "s5", "s6", "s7", "s8", "s9", "s10",
                  "s11", "s12", "s13", "s14", "s15");
          }
        } else
          for (u32 q = 0; q < w; q++)
            dst[q] += s.f * srcrow[q];
      }
    }
    p += d;
    src = ids + m;
  }
  return src == end;
}
#include "byte.h"
#include "affine.h"
#include "sparse.h"
#include "signs.h"
#include "paired.h"
#include "compact.h"
#include "expand24.h"
#include "profile.h"
#include "projection.h"
#include "wm.h"
#include "fused.h"
#include "wide.h"
#include "quad.h"
#include "panel4.h"
#include "batch.h"
#include "slab.h"
#include "blocked.h"

// Large trials use all of the preceding kernels.
#include "large.h"
#include "resident.h"
#include "stream.h"
// Request words: algorithm, m,k,n,repetitions,omit-output, then B and A.
// Response: elapsed microseconds, repetitions, checksum of C, app version, C.
__attribute__((section(".entry"))) u32 run(const byte *input, u32 len, byte *output, u32 cap) {
  if (len >= 4 && len <= 4096 &&
      ((*(const u32 *)input >= 18 && *(const u32 *)input <= 20) || *(const u32 *)input == 28 ||
       *(const u32 *)input == BULK_LEFT))
    return bulk((const u32 *)input, len, (u32 *)output);
  bulk_close();
  if (len >= 4 && *(const u32 *)input == BULK_PLACEMENT)
    return placement((const u32 *)input, len, output, cap);
  if (len == 24 && *(const u32 *)input == 8)
    return large_product((const u32 *)input, (u32 *)output, cap);
  if (len >= 4 && (*(const u32 *)input == 16 || *(const u32 *)input == 17)) {
    u32 result = resident(&input, &len, output);
    if (result != 1)
      return result;
  }
  return compute(input, len, output, cap, 0);
}
static u32 compute(const byte *input, u32 len, byte *output, u32 cap, int streamed) {
  if (len < 24)
    return 0;
  const u32 *x = (const u32 *)input;
  if (x[0] == WM_OP)
    return wm_compute(x, len, (u32 *)output, cap);
  u32 mode = x[0], m = x[1], k = x[2], n = x[3], reps = x[4];
  if (!m || !k || !n || m > 8192 || k > 8192 || n > 8192 || !reps || reps > 10000 || mode == 8 ||
      (mode > 15 && (mode < 21 || mode == 28 || (mode > PATCH_LAST && mode < MV8) ||
                     (mode > MV_LAST && mode < BATCH_FIRST) ||
                     (mode >= BATCH_END && mode < SLAB_FIRST) ||
                     (mode >= SLAB_END && mode < BLOCK_FIRST) ||
                     (mode >= BLOCK_END && mode < SUM_FIRST) || mode >= SUM_END)))
    return 0;
  if (mode >= SLAB_FIRST && !slab_shape(m, k, n, len - 24))
    return 0;
  if (mode >= BATCH_FIRST && mode < BATCH_END && !batch_shape(mode, m, k, n, len - 24))
    return 0;
  if (mode >= MV8 && mode <= MV_LAST && !mv_shape(mode, m, k, n, len - 24))
    return 0;
  int quad_dense = mode == 35 || mode == 36 || (mode >= 39 && mode <= 44);
  if (quad_dense && len != 24 + 4 * (m * k + k * n))
    return 0;
  if ((mode == 7 || mode == 21) && len != 24 + (((m + 1) & ~1u) + ((n + 1) & ~1u)) * ((k + 3) & ~3u))
    return 0;
  if (16 + 4 * m * n > cap)
    return 0;
  if ((mode < 4 || mode == 5 || mode == 24 || (mode >= 9 && mode <= 13 && mode != 12)) &&
      ((len & 3) || len < 24 + 4 * k * n ||
       (mode != 3 && mode != 9 && mode != 11 && mode != 24 && len != 24 + 4 * (m * k + k * n))))
    return 0;
  if ((unsigned long long)m * n * k * reps > (streamed ? (1ULL << 36) : 2000000000ULL))
    return 0;
  const float *b = (const float *)(x + 6),
              *a =
                  (mode == 4 || mode == 6 || mode == 7 || mode == 12 || (mode >= 14 && mode != 24)) ? b : b + k * n;
  float *c = (float *)(output + 16);
  int measure = x[5] == 2;
  profile perf;
  if (measure && (cap < 40 || !profile_start(&perf)))
    return 0;
  u32 t = NOW;
  for (u32 i = 0; i < reps; i++) {
    if (mode >= BLOCK_FIRST && mode < BLOCK_END)
      block_product(c, a, m, k, n, mode);
    if ((mode >= SLAB_FIRST && mode < SLAB_END) || mode >= SUM_FIRST)
      slab_product(c, a, m, k, n, mode);
    if (mode >= BATCH_FIRST && mode < BATCH_END)
      batch_product(c, a, m, k, n, mode);
    if (mode >= MV8 && mode <= MV_LAST && !mv_product(c, input + 24, (const float *)(input + len - 4*k), m, k, mode))
      goto invalid;
    if (mode >= 53 && mode <= PATCH_LAST && !patch16(c, input + 24, input + len, m, k, n, mode))
      goto invalid;
    if ((mode == 50 || mode == 51) &&
        !panel4_product(c, input + 24, input + len, m, k, n, mode == 51))
      goto invalid;
    if (mode >= 35 && mode <= 49 &&
        !quad_product(c, input + 24, input + len, m, k, n, quad_dense ? b + k * n : 0, b,
                      mode, 0))
      goto invalid;
    if ((mode == 33 || mode == 34 || mode == 52) &&
        !pair_product(c, x + 6, len - 24, m, k, n, mode != 34, mode == 52))
      goto invalid;
    if (mode == 31 && !csr_product(c, input + 24, input + len, m, k, n))
      goto invalid;
    if (mode == 32 && !sparse_tiles(c, x + 6, len - 24, m, k, n))
      goto invalid;
    if ((mode == 29 || mode == 30) &&
        !affine_bytes(c, input + 24, len - 24, m, k, n, mode == 30))
      goto invalid;
    if ((mode == 26 || mode == 27) &&
        !signs_product(c, x + 6, len - 24, m, k, n, mode == 27))
      goto invalid;
    if ((mode == 15 || mode == 22) && !scaled_bytes(c, input + 24, len - 24, m, k, n, mode == 22))
      goto invalid;
    if (mode == 24 && !fuse_panels(c, (const u32 *)a, (const u32 *)(input + len), b, m, k, n, 0, 0, 1, 0))
      goto invalid;
    if ((mode == 14 || mode == 25) && !combined(c, input + 24, input + len, m, k, n, mode == 25))
      goto invalid;
    if ((mode == 12 || mode == 13 || mode == 23) &&
        !wide_product(c, input + 24, input + len, m, k, n, mode == 13 ? a : 0, b, mode == 23, 0))
      goto invalid;
    if (mode == 11 && !patched(c, (const u32 *)a, (const u32 *)(input + len), b, m, k, n))
      goto invalid;
    if (mode == 9 && !fused(c, (const u32 *)a, (const u32 *)(input + len), b, m, k, n))
      goto invalid;
    if (mode == 10)
      stripe(c, a, b, m, k, n, 0);
    if (mode == 21)
      byte_slab(c, input + 24, m, k, n, 0);
    if (mode == 7)
      byte_product(c, input + 24, m, k, n, 0);
    if (mode == 0)
      naive(c, a, b, m, k, n);
    if (mode == 1)
      ikj(c, a, b, m, k, n);
    if (mode == 2 || mode == 5)
      panel(c, a, b, m, k, n, mode == 5);
    if ((mode == 4 || mode == 6) && !compact(c, input + 24, input + len, m, k, n, mode == 6))
      goto invalid;
    if (mode == 3 && !dictionary(c, (const u32 *)a, (const u32 *)(input + len), b, m, k, n))
      goto invalid;
    __asm__ volatile("" ::: "memory");
  }
  u32 *res = (u32 *)output;
  res[0] = NOW - t;
  if (measure)
    profile_stop(&perf);
  res[1] = reps;
  res[2] = 0;
  res[3] = APP_VERSION;
  for (u32 i = 0; i < m * n; i++)
    res[2] = res[2] * 31 + res[4 + i];
  if (measure) {
    res[4] = perf.cycles;
    res[5] = perf.access;
    res[6] = perf.miss;
    res[7] = perf.flags;
    res[8] = perf.midr;
    res[9] = perf.cachetype;
    return 40;
  }
  return x[5] ? 16 : 16 + 4 * m * n;
invalid:
  if (measure)
    profile_stop(&perf);
  return 0;
}
