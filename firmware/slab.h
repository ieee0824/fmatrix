// Keep a microtile in registers for one slab. The first slab initializes
// the output in registers. Only subsequent slabs load the partial sums.
// Layout 0 uses packed operands, 1 accepts row-major X and packed W,
// 2 accepts two row-major operands and charges both packings to the timer.
extern batch_fn batch4_acc, batch4_merge;
typedef struct {
  u32 depth, stripe, layout;
} slab_desc;
static const slab_desc slabs[] = {
    {64, 24, 0},  {64, 32, 0},  {64, 40, 0}, {80, 16, 0},  {80, 24, 0},  {80, 32, 0},
    {96, 16, 0},  {96, 24, 0},  {96, 32, 0}, {128, 16, 0}, {128, 24, 0}, {160, 16, 0},
    {48, 40, 0},  {32, 64, 0},
    {64, 32, 1},  {80, 24, 1},  {96, 24, 1}, {96, 32, 1},
    {64, 32, 2},  {80, 24, 2},  {96, 24, 2}, {96, 32, 2},
};
enum { SLAB_FIRST = 150, SLAB_END = SLAB_FIRST + sizeof(slabs)/sizeof(slabs[0]) };

static const slab_desc reductions[] = {
    {80,24,0}, {64,32,0}, {96,32,0}, {128,16,0},
    {80,24,1}, {96,32,1}, {80,24,2}, {96,32,2},
};
enum { SUM_FIRST = 200, SUM_END = SUM_FIRST + sizeof(reductions)/sizeof(reductions[0]) };

static int slab_shape(u32 m, u32 k, u32 n, u32 bytes) {
  return !((m | k | n) & 3) && bytes == 4 * k * (m + n);
}

// Bound scratch independently of the dimensions. All dynamic modes have
// depth <= 96 and stripe <= 32. A compact left slice serves every column.
static __attribute__((noinline)) void slab_rows(float *c, const float *a, const float *b,
                                                u32 m, u32 k, u32 n, const slab_desc *s, batch_fn *next) {
  enum { R = 128, D = 96, W = 32 };
  float left[R * D] __attribute__((aligned(32)));
  float right[W * D] __attribute__((aligned(32)));
  for (u32 p = 0; p < k; p += s->depth) {
    u32 d = small(k - p, s->depth);
    batch_fn *fn = p ? next : batch4_both;
    for (u32 start = 0; start < m; start += R) {
      u32 rows = small(m - start, R);
      for (u32 i = 0; i < rows; i += 4)
        quad_pack_left(left + i*d, a + (start+i)*k + p, 4, d, k);
      for (u32 col = 0; col < n; col += s->stripe) {
        u32 w = small(n - col, s->stripe);
        const float *y = b + p*n + col*d;
        if (s->layout == 2) {
          quad_pack_right(right, b + p*n + col, d, w, n);
          y = right;
        }
        fn(c + start*n + col, left, y, rows, d, n, w);
      }
    }
  }
}
static void slab_product(float *c, const float *a, u32 m, u32 k, u32 n, u32 mode) {
  const slab_desc *s = mode >= SUM_FIRST ? &reductions[mode-SUM_FIRST] : &slabs[mode-SLAB_FIRST];
  batch_fn *next = mode >= SUM_FIRST ? batch4_merge : batch4_acc;
  const float *b = a + m*k;
  if (s->layout) {
    slab_rows(c,a,b,m,k,n,s,next);
    return;
  }
  for (u32 p = 0; p < k; p += s->depth) {
    u32 d = small(k - p, s->depth);
    batch_fn *fn = p ? next : batch4_both;
    for (u32 col = 0; col < n; col += s->stripe)
      fn(c + col, a + p*m, b + p*n + col*d, m, d, n, small(n-col,s->stripe));
  }
}
