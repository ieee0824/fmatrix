// Helpers for W2 only. All arguments are FP32, each score is cast back
// after its unrounded FP64 contribution to the left-to-right sum.
#include "wm_biased.h"
typedef union {
  float x;
  u32 bits;
} wm_float;

static inline double wm_exp_quartic(float x) {
  if (((wm_float){.x=x}).bits << 1 > 0x855c0000u) {
    if (!(x >= -87.0f))
      return 0;
    x = 87.0f;
  }
  const double magic = 0x1.8p52;
  wm_double t = {.d=(double)x * 0x1.71547652b82fep8 + magic};
  double n = t.d - magic;
  wm_double scale = wm_biased[t.u.lo & 255];
  scale.u.hi += t.u.lo << 12;
  double r = ((double)x - n * 0x1.62e42fe000000p-9) - n * 0x1.f473de6af278fp-38;
  double r2 = r * r;
  return scale.d * ((1.0 + r) + r2 * ((0.5 + r * (1.0/6)) + r2 * (1.0/24)));
}

// numerator in [0,1], denominator in [1,64]. A normal FP32 quotient
// scaled into [1,2) is more than 2^-48 from the nearest FP32 midpoint;
// inverse and product roundings in FP64 cost less than 2^-50 together.
// Guard the subnormal result range with an ordinary FP32 division.
static inline float wm_ratio(float x, float sum, double inv) {
  if (((wm_float){.x=x}).bits < 0x03800000u)
    return x / sum;
  return (float)((double)x * inv);
}
