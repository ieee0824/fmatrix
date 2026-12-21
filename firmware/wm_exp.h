// Range reduction of an FP32 argument, with FP64 intermediate terms.
// Preserve wm_exp's clipping policy. This is for the W2 model only.
// The low five bits select 2^(j/32). The signed quotient adjusts its
// exponent. Constants are rounded from 90-digit real values.
static const double wm_exp2_32[32] __attribute__((aligned(32))) = {
  0x1.0000000000000p+0, 0x1.059b0d3158574p+0, 0x1.0b5586cf9890fp+0, 0x1.11301d0125b51p+0,
  0x1.172b83c7d517bp+0, 0x1.1d4873168b9aap+0, 0x1.2387a6e756238p+0, 0x1.29e9df51fdee1p+0,
  0x1.306fe0a31b715p+0, 0x1.371a7373aa9cbp+0, 0x1.3dea64c123422p+0, 0x1.44e086061892dp+0,
  0x1.4bfdad5362a27p+0, 0x1.5342b569d4f82p+0, 0x1.5ab07dd485429p+0, 0x1.6247eb03a5585p+0,
  0x1.6a09e667f3bcdp+0, 0x1.71f75e8ec5f74p+0, 0x1.7a11473eb0187p+0, 0x1.82589994cce13p+0,
  0x1.8ace5422aa0dbp+0, 0x1.93737b0cdc5e5p+0, 0x1.9c49182a3f090p+0, 0x1.a5503b23e255dp+0,
  0x1.ae89f995ad3adp+0, 0x1.b7f76f2fb5e47p+0, 0x1.c199bdd85529cp+0, 0x1.cb720dcef9069p+0,
  0x1.d5818dcfba487p+0, 0x1.dfc97337b9b5fp+0, 0x1.ea4afa2a490dap+0, 0x1.f50765b6e4540p+0,
};

typedef union {
  double d;
  struct {
    u32 lo, hi;
  } u;
} wm_double;

// ARM1176 is little-endian, FPSCR round-to-nearest. n is in
// [-4017,4017], so the low word of magic+n gives n modulo 2^32.
// For |r| <= ln(2)/64, the degree-six Taylor truncation error is
// below 4e-18 in real arithmetic. This excludes FP64 rounding.
static __attribute__((noinline)) double wm_exp_short(float a) {
  if (!(a >= -87))
    return 0;
  if (a > 87)
    a = 87;
  const double magic = 0x1.8p+52;
  double x = a;
  wm_double z = {.d = x * 0x1.71547652b82fep+5 + magic};
  double n = z.d - magic;
  double r = (x - n * 0x1.62e42fe000000p-6) - n * 0x1.f473de6af278fp-35;
  wm_double scale = {.d = wm_exp2_32[z.u.lo & 31]};
  scale.u.hi += (z.u.lo >> 5) << 20;
  double r2 = r * r;
  double a0 = 1.0 + r;
  double a1 = 0.5 + r * (1.0 / 6.0);
  double a2 = (1.0 / 24.0) + r * (1.0 / 120.0);
  double p = a0 + r2 * (a1 + r2 * (a2 + r2 * (1.0 / 720.0)));
  return p * scale.d;
}
