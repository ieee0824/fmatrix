// Each set bit selects one unsigned byte pair along the common dimension.
// row 0 is the high bit. The two lanes are widened to [0,255] so ARMv6
// signed halfword multiplies give the exact unsigned-byte dot product.
// The accumulator is bounded by 8192 * 255^2, including odd-depth padding.
typedef unsigned short pair_word;
typedef struct {
  u32 pos, value;
} pair_entry;

extern void pair_update(u32 *row, u32 *next, u32 u, u32 v, const pair_entry *list, u32 count);

static inline u32 pair_expand(u32 v) { return (v | (v << 8)) & 0x00ff00ffu; }

static inline u32 pair_acc(u32 sum, u32 left, u32 right) {
  __asm__("smlad %0,%1,%2,%3" : "=r"(sum) : "r"(left), "r"(right), "r"(sum));
  return sum;
}

static inline u32 pair_pop(u32 *mask) {
  u32 pos = __builtin_clz(*mask);
  *mask ^= 0x80000000u >> pos;
  return pos;
}

static void pair_tile(u32 *tile, const u32 *xm, const u32 *ym, const pair_word *x,
                      const pair_word *y, u32 depth, int batch) {
  pair_entry list[32];
  for (u32 i = 0; i < 32 * 32; i++)
    tile[i] = 0;
  for (u32 l = 0; l < depth; l++) {
    u32 h = xm[l], w = ym[l];
    if (!h || !w) {
      if (h)
        x += byte_total(byte_counts(h));
      if (w)
        y += byte_total(byte_counts(w));
      continue;
    }
    // Decode the right list once and reuse each load across two rows.
    u32 count = 0;
    while (w) {
      list[count].pos = pair_pop(&w);
      list[count].value = pair_expand(*y++);
      count++;
    }
    while (h) {
      u32 *row = tile + 32 * pair_pop(&h);
      u32 u = pair_expand(*x++);
      if (h) {
        u32 *next = tile + 32 * pair_pop(&h);
        u32 v = pair_expand(*x++);
        // For very short lists even saving the registers of the assembly
        // loop can cost more than processing the remaining entries here.
        if (batch && count >= 4) {
          pair_update(row, next, u, v, list, count);
          continue;
        }
        for (u32 q = 0; q < count; q++) {
          u32 j = list[q].pos, b = list[q].value;
          row[j] = pair_acc(row[j], u, b);
          next[j] = pair_acc(next[j], v, b);
        }
      } else {
        for (u32 q = 0; q < count; q++) {
          u32 j = list[q].pos;
          row[j] = pair_acc(row[j], u, list[q].value);
        }
      }
    }
  }
}

static int pair_product(float *c, const u32 *data, u32 len, u32 m, u32 k, u32 n, int mirror,
                        int batch) {
  if (len < 4 || (len & 1))
    return 0;
  u32 left = (m + 31) >> 5, right = (n + 31) >> 5, shared = data[0], depth = (k + 1) >> 1;
  if (shared > small(left, right) || small(m, shared * 32) != small(n, shared * 32))
    return 0;
  u32 stripes = left + right - shared;
  if (len < 4 + stripes * depth * 4)
    return 0;
  const u32 *masks = data + 1;
  const pair_word *values = (const pair_word *)(masks + stripes * depth);
  const pair_word *end = (const pair_word *)((const byte *)data + len);
  const pair_word *ptr[512];
  // Build only stripe starts. Reject partial tails, noncanonical zeros,
  // and both shorter and longer streams before updating the output.
  for (u32 g = 0; g < stripes; g++) {
    ptr[g] = values;
    u32 h = small(32, g < left ? m - g * 32 : n - (g - left + shared) * 32);
    u32 valid = ~0u << (32 - h);
    for (u32 l = 0; l < depth; l++) {
      u32 mask = masks[g * depth + l];
      if (mask & ~valid)
        return 0;
      u32 count = byte_total(byte_counts(mask));
      if (count > (u32)(end - values))
        return 0;
      u32 limit = (2 * l + 1 < k) ? 65535 : 255;
      for (u32 q = 0; q < count; q++)
        if (!values[q] || values[q] > limit)
          return 0;
      values += count;
    }
  }
  if (values != end)
    return 0;
  u32 tile[32 * 32] __attribute__((aligned(32)));
  for (u32 i = 0; i < left; i++) {
    u32 rows = small(32, m - i * 32);
    for (u32 j = mirror && i < shared ? i : 0; j < right; j++) {
      u32 g = j < shared ? j : left + j - shared;
      pair_tile(tile, masks + i * depth, masks + g * depth, ptr[i], ptr[g], depth, batch);
      u32 cols = small(32, n - j * 32);
      for (u32 r = 0; r < rows; r++)
        for (u32 q = 0; q < cols; q++)
          c[(i * 32 + r) * n + j * 32 + q] = (float)tile[r * 32 + q];
      // Only the shared square is guaranteed to be symmetric. Reading
      // directly out of this small tile avoids a strided walk over C.
      if (mirror && i < j && j < shared)
        for (u32 q = 0; q < cols; q++)
          for (u32 r = 0; r < rows; r++)
            c[(j * 32 + q) * n + i * 32 + r] = (float)tile[r * 32 + q];
    }
  }
  return 1;
}
