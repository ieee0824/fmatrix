// Row-wise INT6 weights and dynamic signed 16-bit inputs.
// Bounds include the compensation for the unsigned packing. At K <= 512,
// 512 * (32+63) * 32767 = 1,593,786,880 or less (fits signed 32-bit).
extern stream_pair six_direct, six_hint, six_twice;
static inline u32 six_size(u32 rows, u32 depth) { return rows * (3 * depth / 4); }

static int six_read(const byte *row, u32 j, int linear) {
  if (linear) {
    const byte *d = row + 3 * (j / 4);
    u32 z = (u32)d[0] | ((u32)d[1] << 8) | ((u32)d[2] << 16);
    return (int)((z >> (6 * (j & 3))) & 63) - 32;
  }
  const u32 *q = (const u32 *)row + 3 * (j / 16);
  u32 s = j & 7;
  u32 z;
  if (s < 6)
    z = q[s / 2] >> (4 + 6 * (s & 1));
  else {
    u32 shift = s == 6 ? 4 : 2;
    z = q[s - 6] ^ ((q[2] << shift) | (q[2] >> (32 - shift)));
  }
  return (int)((z >> ((j & 8) * 2)) & 63) - 32;
}

static __attribute__((noinline)) int mv_six(float *dst, const byte *weights, const float *x, u32 rows,
                                            u32 depth, u32 mode) {
  if (!depth || depth > 512 || (depth & 15))
    return 0;
  u32 peak = 0;
  for (u32 i = 0; i < depth; i++) {
    u32 a = ((const u32 *)x)[i] & 0x7fffffff;
    peak = a > peak ? a : peak;
  }
  if (peak == 0) {
    clear(dst, rows);
    return 1;
  }
  if (peak < 0x00800000 || peak >= 0x7f800000)
    return 0;
  float hi = ((mv_number){.u = peak}).f;
  float scale = hi / 32767.f, mul = 32767.f / hi;
  if (scale == 0 || mul == 0 || ((mv_number){.f = mul}).u >= 0x7f800000)
    return 0;
  const float *steps = (const float *)(weights + six_size(rows, depth));
  if (mode == W6_LINEAR || mode == W6_SCALAR) {
    int q[512];
    for (u32 j = 0; j < depth; j++)
      q[j] = mv_round(x[j] * mul);
    for (u32 i = 0; i < rows; i++) {
      int sum = 0;
      const byte *d = weights + six_size(i, depth);
      for (u32 j = 0; j < depth; j++)
        sum += six_read(d, j, mode == W6_LINEAR) * q[j];
      dst[i] = 0.f + (float)sum * scale * steps[i];
    }
    return 1;
  }
  int sum = 0;
  u32 lanes[256] __attribute__((aligned(32)));
  for (u32 j = 0; j < depth; j += 16)
    for (u32 i = 0; i < 8; i++) {
      int lo = mv_round(x[j + i] * mul), high = mv_round(x[j + i + 8] * mul);
      lanes[j / 2 + i] = mv_lanes(lo, high);
      sum += lo + high;
    }
  stream_pair *fn = mode == W6_DIRECT ? six_direct : mode == W6_PLD ? six_hint : six_twice;
  fn(weights, lanes, depth, rows, dst, steps, -32 * sum, scale);
  return 1;
}
