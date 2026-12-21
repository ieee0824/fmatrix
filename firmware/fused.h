// For a full 8-column right panel, load one cache line per row. Pack a
// stripe once per depth slab rather than re-packing on every visit to A.
static void pack_right(float *dst, const float *b, u32 d, u32 w, u32 n) {
  if (w == 8) {
    for (u32 l = 0; l < d; l++) {
      __asm__ volatile("vldmia %0,{s0-s7}\nvstmia %1,{s0-s7}" ::"r"(b + l * n), "r"(dst + l * 8)
                       : "memory", "s0", "s1", "s2", "s3", "s4", "s5", "s6", "s7");
    }
    return;
  }
  for (u32 l = 0; l < d; l++)
    for (u32 q = 0; q < w; q++)
      dst[l * w + q] = b[l * n + q];
}

static void stripe(float *c, const float *a, const float *b, u32 m, u32 k, u32 n,
                   totals *stats) {
  float left[MR * KR], right[4 * KR * NR];
  clear(c, m * n);
  for (u32 p = 0; p < k; p += KR) {
    u32 d = small(k - p, KR);
    for (u32 col = 0; col < n; col += 4 * NR) {
      if (stats && !(col & 255))
        profile_slice(stats, 1);
      u32 width = small(4 * NR, n - col);
      for (u32 j = 0; j < width; j += NR)
        pack_right(right + d * j, b + p * n + col + j, d, small(width - j, NR), n);
      for (u32 i = 0; i < m; i += MR) {
        u32 h = small(m - i, MR);
        const float *x = a + i * k + p;
        if (d != k) {
          for (u32 r = 0; r < h; r++)
            for (u32 l = 0; l < d; l++)
              left[r * d + l] = x[r * k + l];
          x = left;
        }
        for (u32 j = 0; j < width; j += NR)
          fast_tile(c + i * n + col + j, x, right + d * j, h, d, small(width - j, NR), n);
      }
    }
  }
}

typedef struct {
  const u32 *ids;
  float *values;
} gather_source;
typedef struct {
  u32 d, r;
  const float *a, *b;
} source_group;
#include "row16.h"
extern void gather8(float *, const gather_source *, u32, u32, u32, u32);

// Batch adjacent groups until their tables fill 4 KiB. Every C row tile
// stays in VFP registers across the whole batch, including unrelated IDs.
// Each group retains its own independent sign and scale. The wire format
// and group order match dictionary(), so the two can be checked directly.
static int fuse_panels(float *c, const u32 *src, const u32 *end, const float *b, u32 m, u32 k,
                       u32 n, const byte *packed, const byte *limit, int row16, totals *stats) {
  float tables[128 * NR], right[KR * NR], left[MR * KR];
  source_group groups[16];
  gather_source refs[16];
  for (u32 p = 0; p < k;) {
    u32 start = p, num = 0, rows = 0;
    u32 count = 16;
    const halfword *refs16 = 0;
    if (row16) {
      if (src == end || !(count = *src++) || count > 16)
        return 0;
    }
    while (p < k && num < count) {
      if (end - src < (row16 ? 1 : 2))
        return 0;
      u32 d = row16 ? src[0] & 65535 : src[0];
      u32 r = row16 ? src[0] >> 16 : src[1];
      if (!d || d > k - p || !r || r > 128)
        return 0;
      if (rows + r > 128)
        break;
      src += row16 ? 1 : 2;
      if ((u32)(end - src) < r * d + (row16 ? 0 : m))
        return 0;
      const u32 *ids = src + r * d;
      if (!row16)
        for (u32 i = 0; i < m; i++)
          if ((ids[i] & 65535) >= r)
            return 0;
      groups[num] = (source_group){d, r, (const float *)src, b ? b + p * n : 0};
      refs[num] = (gather_source){ids, tables + rows * NR};
      rows += r;
      num++;
      src = ids + (row16 ? 0 : m);
      p += d;
    }
    if (row16) {
      u32 words = (m * num + 1) >> 1;
      if (num != count || (u32)(end - src) < words)
        return 0;
      refs16 = (const halfword *)src;
      if (!valid_codes(refs16, groups, m, num))
        return 0;
      src += words;
    }
    for (u32 j = 0; j < n; j += NR) {
      if (stats && !(j & 255))
        profile_slice(stats, 1);
      u32 w = small(NR, n - j);
      clear(tables, rows * NR);
      for (u32 g = 0; g < num; g++) {
        source_group x = groups[g];
        float *t = refs[g].values;
        for (u32 z = 0; z < x.d; z += KR) {
          u32 d = small(KR, x.d - z);
          if (packed) {
            packed = expand(right, d * w, packed, limit);
            if (!packed)
              return 0;
          } else
            pack_right(right, x.b + z * n + j, d, w, n);
          if (d == x.d) {
            fast_tile(t, x.a, right, x.r, d, w, w);
          } else {
            for (u32 i = 0; i < x.r; i += MR) {
              u32 h = small(MR, x.r - i);
              for (u32 r = 0; r < h; r++)
                for (u32 q = 0; q < d; q++)
                  left[r * d + q] = x.a[(i + r) * x.d + z + q];
              fast_tile(t + i * w, left, right, h, d, w, w);
            }
          }
        }
      }
      if (w == NR && row16)
        gather16(c + j, tables, refs16, m, num, n, start);
      else if (w == NR)
        gather8(c + j, refs, m, num, n, start);
      else
        for (u32 i = 0; i < m; i++) {
          for (u32 q = 0; q < w; q++) {
            float v = start ? c[i * n + j + q] : 0;
            u32 base = 0;
            for (u32 g = 0; g < num; g++) {
              u32 id;
              if (row16) {
                u32 v = refs16[i * num + g];
                id = ((v & 0xff80u) << 16) | ((v & 127) - base);
                base += groups[g].r;
              } else
                id = refs[g].ids[i];
              union {
                u32 u;
                float f;
              } s = {id & 0xffff0000};
              v += s.f * refs[g].values[(id & 65535) * w + q];
            }
            c[i * n + j + q] = v;
          }
        }
    }
  }
  return src == end && packed == limit;
}

static int fused(float *c, const u32 *src, const u32 *end, const float *b, u32 m, u32 k, u32 n) {
  return fuse_panels(c, src, end, b, m, k, n, 0, 0, 0, 0);
}

// The Go encoder orders B as batch, output column panel, group, depth.
// The same 128-row budget fixes batch boundaries on both sides.
static int combined(float *c, const byte *src, const byte *end, u32 m, u32 k, u32 n, int row16) {
  if (end - src < 4)
    return 0;
  u32 size = *(const u32 *)src;
  src += 4;
  if ((size & 3) || size >= (u32)(end - src))
    return 0;
  return fuse_panels(c, (const u32 *)src, (const u32 *)(src + size), 0, m, k, n, src + size, end, row16, 0);
}

// Sparse corrections are (row << 16 | column, delta bits). The dense
// 8-column fragment of B is read directly. No original A is reconstructed.
static int patched(float *c, const u32 *src, const u32 *end, const float *b, u32 m, u32 k, u32 n) {
  if (src == end)
    return 0;
  u32 bytes = *src++;
  if ((bytes & 3) || bytes / 4 > (u32)(end - src))
    return 0;
  const u32 *corr = src + bytes / 4;
  if (((end - corr) & 1) || !fused(c, src, corr, b, m, k, n))
    return 0;
  for (; corr < end; corr += 2) {
    u32 i = corr[0] >> 16, l = corr[0] & 65535;
    if (i >= m || l >= k)
      return 0;
    union {
      u32 u;
      float f;
    } s = {corr[1]};
    u32 j = 0;
    for (; j + 8 <= n; j += 8) {
      __asm__ volatile(
          "vldmia %1,{s0-s7}\nvldmia %0,{s8-s15}\n"
          "vmla.f32 s8,s0,%2\nvmla.f32 s9,s1,%2\nvmla.f32 s10,s2,%2\nvmla.f32 s11,s3,%2\n"
          "vmla.f32 s12,s4,%2\nvmla.f32 s13,s5,%2\nvmla.f32 s14,s6,%2\nvmla.f32 s15,s7,%2\n"
          "vstmia %0,{s8-s15}" ::"r"(c + i * n + j),
          "r"(b + l * n + j), "t"(s.f)
          : "memory", "s0", "s1", "s2", "s3", "s4", "s5", "s6", "s7", "s8", "s9", "s10", "s11",
            "s12", "s13", "s14", "s15");
    }
    for (; j < n; j++)
      c[i * n + j] += s.f * b[l * n + j];
  }
  return 1;
}
