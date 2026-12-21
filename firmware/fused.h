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

static void stripe(float *c, const float *a, const float *b, u32 m, u32 k, u32 n) {
  float left[MR * KR], right[4 * KR * NR];
  clear(c, m * n);
  for (u32 p = 0; p < k; p += KR) {
    u32 d = small(k - p, KR);
    for (u32 col = 0; col < n; col += 4 * NR) {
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
extern void gather8(float *, const gather_source *, u32, u32, u32, u32);

// Batch adjacent groups until their tables fill 4 KiB. Every C row tile
// stays in VFP registers across the whole batch, including unrelated IDs.
// Each group retains its own independent sign and scale. The wire format
// and group order match dictionary(), so the two can be checked directly.
static int fused(float *c, const u32 *src, const u32 *end, const float *b, u32 m, u32 k, u32 n) {
  float tables[128 * NR], right[KR * NR], left[MR * KR];
  source_group groups[16];
  gather_source refs[16];
  for (u32 p = 0; p < k;) {
    u32 start = p, num = 0, rows = 0;
    while (p < k && num < 16) {
      if (end - src < 2)
        return 0;
      u32 d = src[0], r = src[1];
      if (!d || d > k - p || !r || r > 128 || (u32)(end - src) < 2 + r * d + m)
        return 0;
      if (rows + r > 128)
        break;
      const u32 *ids = src + 2 + r * d;
      for (u32 i = 0; i < m; i++)
        if ((ids[i] & 65535) >= r)
          return 0;
      groups[num] = (source_group){d, r, (const float *)(src + 2), b + p * n};
      refs[num] = (gather_source){ids, tables + rows * NR};
      rows += r;
      num++;
      src = ids + m;
      p += d;
    }
    for (u32 j = 0; j < n; j += NR) {
      u32 w = small(NR, n - j);
      clear(tables, rows * NR);
      for (u32 g = 0; g < num; g++) {
        source_group x = groups[g];
        float *t = refs[g].values;
        for (u32 z = 0; z < x.d; z += KR) {
          u32 d = small(KR, x.d - z);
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
      if (w == NR)
        gather8(c + j, refs, m, num, n, start);
      else
        for (u32 i = 0; i < m; i++) {
          for (u32 q = 0; q < w; q++) {
            float v = start ? c[i * n + j + q] : 0;
            for (u32 g = 0; g < num; g++) {
              u32 id = refs[g].ids[i];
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
  return src == end;
}
