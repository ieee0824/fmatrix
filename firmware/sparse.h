// Exact unsigned byte inputs. All partial sums are bounded above by
// 8192 * 255 * 255 = 532684800. Output is dense FP32 in both versions.
typedef struct {
  const u32 *row;
  const unsigned short *col;
  const byte *value;
} csr_matrix;

static const byte *read_csr(csr_matrix *x, const byte *data, const byte *limit, u32 h, u32 w) {
  if ((u32)(limit - data) < 4 * (h + 1))
    return 0;
  x->row = (const u32 *)data;
  data += 4 * (h + 1);
  u32 count = x->row[h], len = (3 * count + 3) & ~3u;
  if (x->row[0] || count > h * w || (u32)(limit - data) < len)
    return 0;
  x->col = (const unsigned short *)data;
  x->value = data + count * 2;
  for (u32 i = 0; i < h; i++) {
    u32 start = x->row[i], end = x->row[i + 1];
    if (start > end || end > count)
      return 0;
    for (u32 j = start; j < end; j++)
      if (x->col[j] >= w || !x->value[j] || (j > start && x->col[j - 1] >= x->col[j]))
        return 0;
  }
  return data + len;
}

static int csr_product(float *c, const byte *src, const byte *end, u32 m, u32 k, u32 n) {
  csr_matrix a, b;
  const byte *right = read_csr(&a, src, end, m, k);
  if (!right || read_csr(&b, right, end, k, n) != end)
    return 0;
  u32 sums[8192];
  for (u32 i = 0; i < m; i++) {
    for (u32 j = 0; j < n; j++)
      sums[j] = 0;
    for (u32 r = a.row[i]; r < a.row[i + 1]; r++) {
      u32 l = a.col[r], v = a.value[r];
      for (u32 z = b.row[l]; z < b.row[l + 1]; z++)
        sums[b.col[z]] += v * b.value[z];
    }
    for (u32 j = 0; j < n; j++)
      c[i * n + j] = (float)sums[j];
  }
  return 1;
}

// A and B^T have the same layout: for each group of rows, k lists.
// Each nonzero stores (local index, pixel). The list length is a halfword.
typedef unsigned short sparse_word;
static const sparse_word *read_stripe(const sparse_word *p, const sparse_word *end,
                                      u32 k, u32 width) {
  for (u32 l = 0; l < k; l++) {
    if (p == end)
      return 0;
    u32 count = *p++;
    if (count > width || count > (u32)(end - p))
      return 0;
    for (u32 j = 0; j < count; j++) {
      u32 col = p[j] & 255;
      if (col >= width || p[j] < 256 || (j && (p[j - 1] & 255) >= col))
        return 0;
    }
    p += count;
  }
  return p;
}

static int sparse_tiles(float *c, const u32 *data, u32 len, u32 m, u32 k, u32 n) {
  if (len < 12 || (len & 1))
    return 0;
  u32 d = data[0], split = data[1], shared = data[2];
  u32 words = (len - 12) >> 1;
  if (d < 16 || d > 128 || (d & (d - 1)) || split > words || shared > 512)
    return 0;
  const sparse_word *a[512], *b[512];
  const sparse_word *p = (const sparse_word *)(data + 3), *mid = p + split, *end = p + words;
  u32 left = 0, right = 0;
  for (u32 i = 0; i < m; i += d) {
    a[left++] = p;
    p = read_stripe(p, mid, k, small(d, m - i));
    if (!p)
      return 0;
  }
  if (p != mid || shared > left)
    return 0;
  for (u32 j = 0; j < n; j += d) {
    u32 size = small(d, n - j);
    if (right < shared) {
      if (j >= m || size != small(d, m - j))
        return 0;
      b[right] = a[right];
    } else {
      b[right] = p;
      p = read_stripe(p, end, k, size);
      if (!p)
        return 0;
    }
    right++;
  }
  if (p != end || shared > right)
    return 0;

  // Both sides stream forward in depth order. Inputs sharing their
  // leading stripes do not require any symmetry in the final output.
  u32 tile[d * d] __attribute__((aligned(32)));
  for (u32 i = 0; i < left; i++) {
    for (u32 j = 0; j < right; j++) {
      for (u32 z = 0; z < d * d; z++)
        tile[z] = 0;
      const sparse_word *x = a[i], *y = b[j];
      for (u32 l = 0; l < k; l++) {
        u32 h = *x++, w = *y++;
        if (w)
          for (u32 r = 0; r < h; r++) {
            u32 v = x[r] >> 8;
            u32 *dst = tile + d * (x[r] & 255);
            for (u32 q = 0; q < w; q++) {
              u32 z = y[q];
              dst[z & 255] += v * (z >> 8);
            }
          }
        x += h;
        y += w;
      }
      for (u32 r = 0; r < small(d, m - i * d); r++)
        for (u32 q = 0; q < small(d, n - j * d); q++)
          c[(i * d + r) * n + j * d + q] = (float)tile[r * d + q];
    }
  }
  return 1;
}
