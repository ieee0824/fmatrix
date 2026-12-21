// Host-only differential test of the arithmetic shared with ARM1176.
// clang -O3 -ffp-contract=off tools/check_exp.c -o build/check-exp -lm
#include <math.h>
#include <stdint.h>
#include <stdio.h>
typedef uint32_t u32;
#include "../firmware/wm_exp.h"
static unsigned tested, rounded;
static double worst;
static int check_one(float a) {
  double got = wm_exp_short(a);
  double want = exp((double)a);
  double e = fabs((got-want)/want);
  if (!isfinite(got) || e > 2e-15)
    return 0;
  if (e > worst)
    worst = e;
  rounded += (float)got != (float)want;
  tested++;
  return 1;
}
int main(void) {
  if (wm_exp_short(-88.0f) != 0 || wm_exp_short(88.0f) != wm_exp_short(87.0f) ||
      wm_exp_short(0) != 1.0)
    return 1;
  for (int i=-87*65536; i<=87*65536; i++) {
    if (!check_one((float)i/65536.0f)) return 2;
  }
  for (int j=-4017; j<=4017; j++) {
    float a = (float)((j+0.5)*log(2.0)/32.0);
    if (fabsf(a) >= 87) continue;
    if (!check_one(a) || !check_one(nextafterf(a,INFINITY)) ||
        !check_one(nextafterf(a,-INFINITY))) return 3;
  }
  printf("exp vs host libm, grid and reduction boundaries, %u cases, max relative %.6g, rounded FP32 differences %u\n",tested,worst,rounded);
  return rounded != 0;
}
