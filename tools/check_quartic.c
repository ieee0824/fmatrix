// Compare the W2 range reducer with the host double-precision library.
// clang -O3 -ffp-contract=off tools/check_quartic.c -o build/check-quartic -lm
#include <math.h>
#include <stdint.h>
#include <stdio.h>
typedef uint32_t u32;
#include "../firmware/wm_exp.h"
#include "../firmware/wm_quartic.h"

static unsigned exps, ratios, diff;
static double worst;
static int check_one(float a) {
  double got = wm_exp_quartic(a);
  double want = exp((double)a);
  double e = fabs((got-want)/want);
  if (!isfinite(got) || e > 2e-15)
    return 0;
  if (e > worst) worst = e;
  diff += (float)got != (float)want;
  exps++;
  return 1;
}
static int check_div(float x, float sum) {
  ratios++;
  return wm_ratio(x, sum, 1.0/(double)sum) == x/sum;
}
static u32 state = 9383;
static u32 toss(void) {
  state ^= state << 13;
  state ^= state >> 17;
  state ^= state << 5;
  return state;
}
int main(void) {
  if (wm_exp_quartic(NAN) != 0 || wm_exp_quartic(-INFINITY) != 0 ||
      wm_exp_quartic(INFINITY) != wm_exp_quartic(87) ||
      wm_exp_quartic(nextafterf(-87,-INFINITY)) != 0 ||
      wm_exp_quartic(nextafterf(87,INFINITY)) != wm_exp_quartic(87) ||
      wm_exp_quartic(0) != 1.0 || wm_exp_short(0) != 1.0)
    return 1;
  for (int i=-87*65536; i<=87*65536; i++)
    if (!check_one((float)i/65536.0f)) return 2;
  for (int j=-32134; j<=32134; j++) {
    float a = (float)((j+0.5)*log(2.0)/256.0);
    if (fabsf(a) >= 87) continue;
    if (!check_one(a) || !check_one(nextafterf(a,INFINITY)) ||
        !check_one(nextafterf(a,-INFINITY))) return 3;
  }
  for (int i=0; i<10000000; i++) {
    float a = ((wm_float){.bits=toss()%0x42ae0001u}).x;
    float sum = ((wm_float){.bits=0x3f800000u+toss()%0x03000001u}).x;
    float x = ((wm_float){.bits=toss()%0x3f800001u}).x;
    if (!check_one((i&1) ? -a : a)) return 4;
    if (!check_div(x,sum) || !check_div(1,sum)) return 5;
  }
  for (u32 i=0x03700000;i<0x03900000;i++)
    if (!check_div(((wm_float){.bits=i}).x,64)) return 6;
  printf("exp vs host libm, grid, reduction boundaries and random, %u cases, max relative %.6g, rounded FP32 differences %u\n",exps,worst,diff);
  printf("ratio vs FP32 division, %u cases, zero differences\n",ratios);
  return diff!=0;
}
