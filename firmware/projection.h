// ABI 1 modes 90..109, 111..119. Matrix data, FP32 scales (if any), FP32 x.
// Weight packing is offline. All x processing is inside the device timer.
enum {
  MV8 = 90,
  MV8_PLD,
  MV16,
  MV8_SCALAR,
  W8_SCALAR,
  W8_DUAL,
  W8_PAIR,
  W8_PLD,
  W4_SCALAR,
  W4_PAIR,
  W4_PLD,
  W4_G32,
  W8_G32,
  W8_A16,
  W4_A16,
  W8_STREAM16,
  W4_STREAM16,
  W8_WIDE16,
  W8_STREAM,
  W4_STREAM,
  W6_LINEAR = 111,
  W6_SCALAR,
  W6_DIRECT,
  W6_PLD,
  W6_TWICE,
  W6_LITERAL,
  W6_PAIRED,
  W6_LITERAL_PAIR,
  W4_LINE16,
  MV_LAST = W4_LINE16
};
typedef unsigned long long dot_pair;
typedef void (*fp_projection)(float *, const float *, const float *, u32, u32);
extern void gemv8(float *, const float *, const float *, u32, u32);
extern void gemv8_hint(float *, const float *, const float *, u32, u32);
extern void gemv16(float *, const float *, const float *, u32, u32);
extern void gemv8_scalar(float *, const float *, const float *, u32, u32);
extern dot_pair dot8_rows(const byte *, const u32 *, u32);
extern dot_pair dot8_pair(const byte *, const u32 *, u32);
extern dot_pair dot8_hint(const byte *, const u32 *, u32);
extern dot_pair dot4_pair(const byte *, const u32 *, u32, int);
extern dot_pair dot4_hint(const byte *, const u32 *, u32, int);

static int mv_four(u32 mode) { return (mode >= W4_SCALAR && mode <= W4_G32) || mode == W4_A16 || mode == W4_STREAM16 || mode == W4_STREAM || mode == W4_LINE16; }
static int mv_groups(u32 mode) { return mode == W4_G32 || mode == W8_G32; }
static u32 mv_weight_bytes(u32 mode, u32 m, u32 k) {
  if (mode < W8_SCALAR)
    return m * k * 4;
  if (mode >= W6_LINEAR && mode <= W6_LITERAL_PAIR)
    return m * (k * 3 / 4 + 4);
  return (mv_four(mode) ? m * k / 2 : m * k) + 4 * (mv_groups(mode) ? m * (k / 32) : m);
}
static int mv_shape(u32 mode, u32 m, u32 k, u32 n, u32 bytes) {
  if (n != 1 || (mode >= W8_A16 && k > 512) || k > 4096 || (k & 15) || (mv_groups(mode) && (k & 31)))
    return 0;
  u32 lanes =
      mode == MV16 ? 16 : (mode < W8_SCALAR ? 8 : ((mode >= W6_LINEAR && mode <= W6_LITERAL) || mode == W4_SCALAR || mode == W8_SCALAR ? 1 : 2));
  return !(m & (lanes - 1)) && bytes == mv_weight_bytes(mode, m, k) + 4 * k;
}

typedef union {
  float f;
  u32 u;
  int i;
} mv_number;
static int mv_round(float v) {
  // Boot FPSCR has round-to-nearest-even. VCVT without the R would truncate.
  mv_number out;
  __asm__("vcvtr.s32.f32 %0,%1" : "=t"(out.f) : "t"(v));
  return out.i;
}
static u32 mv_lanes(int a, int b) { return (u32)(unsigned short)a | ((u32)b << 16); }

static __attribute__((noinline)) int mv_quant(float *out, const byte *w, const float *x, u32 m, u32 k,
                                              u32 mode) {
  signed char q[4096];
  u32 lanes[2048];
  int bias[128];
  int four = mv_four(mode);
  const float *scale = (const float *)(w + (four ? m * k / 2 : m * k));
  u32 mx = 0;
  for (u32 j = 0; j < k; j++) {
    u32 a = ((const u32 *)x)[j] & 0x7fffffff;
    mx = a > mx ? a : mx;
  }
  if (mx == 0) {
    clear(out, m);
    return 1;
  }
  if (mx >= 0x7f800000 || mx < 0x00800000)
    return 0;
  float peak = ((mv_number){.u = mx}).f;
  float mul = 127.0f / peak, step = peak / 127.0f;
  if (step == 0 || mul == 0 || ((mv_number){.f = mul}).u >= 0x7f800000)
    return 0;
  for (u32 j = 0; j < k; j++)
    q[j] = (signed char)mv_round(x[j] * mul);
  if (mode == W8_SCALAR || mode == W4_SCALAR) {
    for (u32 i = 0; i < m; i++) {
      int acc = 0;
      const byte *row = w + (four ? i * k / 2 : i * k);
      if (four) {
        for (u32 j = 0; j < k; j += 2) {
          int b = row[j / 2];
          acc += ((b & 15) - 8) * q[j] + ((b >> 4) - 8) * q[j + 1];
        }
      } else {
        for (u32 j = 0; j < k; j++)
          acc += ((const signed char *)row)[j] * q[j];
      }
      out[i] = (float)acc * step * scale[i];
    }
    return 1;
  }

  u32 span = mv_groups(mode) ? 32 : k, groups = mv_groups(mode) ? k / 32 : 1;
  if (four) {
    for (u32 j = 0; j < k; j += 8) {
      for (u32 l = 0; l < 4; l++)
        lanes[j / 2 + l] = mv_lanes(q[j + l], q[j + l + 4]);
    }
    for (u32 g = 0; g < groups; g++) {
      int sum = 0;
      for (u32 j = g * span; j < (g + 1) * span; j++)
        sum += q[j];
      bias[g] = -8 * sum;
    }
  } else {
    for (u32 j = 0; j < k; j += 4) {
      lanes[j / 2] = mv_lanes(q[j], q[j + 2]);
      lanes[j / 2 + 1] = mv_lanes(q[j + 1], q[j + 3]);
    }
  }
  for (u32 i = 0; i < m; i += 2) {
    float a = 0, b = 0;
    for (u32 g = 0; g < groups; g++) {
      const u32 *v = lanes + g * (span / 2);
      dot_pair z;
      if (four) {
        z = mode == W4_PLD ? dot4_hint(w, v, span, bias[g]) : dot4_pair(w, v, span, bias[g]);
        w += span;
      } else {
        if (mode == W8_DUAL)
          z = dot8_rows(w, v, span);
        else if (mode == W8_PLD)
          z = dot8_hint(w, v, span);
        else
          z = dot8_pair(w, v, span);
        w += 2 * span;
      }
      a += (float)(int)(u32)z * step * scale[i * groups + g];
      b += (float)(int)(u32)(z >> 32) * step * scale[(i + 1) * groups + g];
    }
    out[i] = a;
    out[i + 1] = b;
  }
  return 1;
}

#include "wide_activation.h"
#include "six.h"

static int mv_product(float *out, const byte *w, const float *x, u32 m, u32 k, u32 mode) {
  if (mode >= W6_LINEAR && mode <= W6_LITERAL_PAIR)
    return mv_six(out, w, x, m, k, mode);
  if (mode >= W8_A16)
    return mv_quant16(out, w, x, m, k, mode);
  if (mode >= W8_SCALAR)
    return mv_quant(out, w, x, m, k, mode);
  fp_projection fn = mode == MV8       ? gemv8
                     : mode == MV8_PLD ? gemv8_hint
                     : mode == MV16    ? gemv16
                                       : gemv8_scalar;
  fn(out, (const float *)w, x, m, k);
  return 1;
}
