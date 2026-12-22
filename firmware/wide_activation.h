// Limit K so |sum_i qx_i qw_i| <= 512 * 32767 * 128 < INT32_MAX.
// INT4 has a conservative bound of 512 * 32767 * (15+8).
// The two 16-bit halves required by SMLAD hold all activation bits.
typedef void stream_pair(const byte *,const u32 *,u32,u32,float *,const float *,int,float);
extern stream_pair stream8, stream8_wide, stream4, stream4_line;
static __attribute__((noinline)) int mv_quant16(float *out, const byte *w, const float *x,
                                                u32 m, u32 k, u32 mode) {
  int four = mv_four(mode);
  u32 lanes[256] __attribute__((aligned(32)));
  if (k > 512 || (k&15) || (m&1))
    return 0;
  u32 peak = 0;
  for (u32 j = 0; j < k; j++) {
    u32 a = ((const u32 *)x)[j] & 0x7fffffff;
    peak = a > peak ? a : peak;
  }
  if (peak == 0) {
    clear(out,m);
    return 1;
  }
  if (peak < 0x00800000 || peak >= 0x7f800000)
    return 0;
  float hi = ((mv_number){.u=peak}).f;
  float bound = mode == W8_STREAM || mode == W4_STREAM ? 127.0f : 32767.0f;
  float step = hi / bound, mul = bound / hi;
  if (step == 0 || mul == 0 || ((mv_number){.f=mul}).u >= 0x7f800000)
    return 0;
  int sum = 0;
  u32 b = four ? 4 : 2;
  for (u32 j = 0; j < k; j += 2*b)
    for (u32 z = 0; z < b; z++) {
      int lo = mv_round(x[j+z]*mul);
      int high = mv_round(x[j+z+b]*mul);
      lanes[j/2+z] = mv_lanes(lo,high);
      if (four)
        sum += lo + high;
    }
  const float *scales = (const float *)(w + (four ? m*k/2 : m*k));
  if (mode >= W8_STREAM16) {
    stream_pair *fn = four ? stream4 : mode == W8_WIDE16 ? stream8_wide : stream8;
    if (mode == W4_LINE16 && (k & 31) == 0)
      fn = stream4_line;
    fn(w,lanes,k,m,out,scales,-8*sum,step);
    return 1;
  }
  for (u32 i = 0; i < m; i += 2) {
    dot_pair d = four ? dot4_hint(w,lanes,k,-8*sum) : dot8_hint(w,lanes,k);
    w += four ? k : 2*k;
    // Match the existing accumulation from positive zero, including -0.
    out[i] = 0.0f + (float)(int)(u32)d * step * scales[i];
    out[i+1] = 0.0f + (float)(int)(u32)(d>>32) * step * scales[i+1];
  }
  return 1;
}
