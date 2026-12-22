// Isolate reuse across row blocks from the transformation of X.
// Both operands are exactly the same as slab-d96-w32 or slab-d80-w24.
// The copy case moves preordered X to a stack slice, without transposing.
typedef struct {
  u32 height, depth, stripe;
} blocked_desc;
static const blocked_desc blocked[] = {
    {32,96,32}, {64,96,32}, {96,96,32}, {128,96,32}, {192,96,32}, {256,96,32},
    {384,96,32}, {128,96,32}, {32,80,24}, {64,80,24}, {96,80,24}, {128,80,24},
    {192,80,24}, {256,80,24}, {384,80,24}, {128,80,24},
};
enum { BLOCK_FIRST = 180, BLOCK_END = BLOCK_FIRST + sizeof(blocked)/sizeof(blocked[0]) };

static __attribute__((noinline)) void block_run(float *c, const float *a, u32 m, u32 k, u32 n,
                                                const blocked_desc *s, float *buf) {
  const float *b = a + m*k;
  for (u32 p = 0; p < k; p += s->depth) {
    u32 d = small(k - p, s->depth);
    batch_fn *fn = p ? batch4_acc : batch4_both;
    for (u32 start = 0; start < m; start += s->height) {
      u32 rows = small(m - start, s->height);
      const float *x = a + p*m + start*d;
      if (buf) {
        for (u32 i = 0; i < rows*d; i++)
          buf[i] = x[i];
        x = buf;
      }
      for (u32 col = 0; col < n; col += s->stripe)
        fn(c + start*n + col, x, b + p*n + col*d, rows, d, n, small(n-col,s->stripe));
    }
  }
}
static __attribute__((noinline)) void block_copy(float *c, const float *a, u32 m, u32 k, u32 n,
                                                 const blocked_desc *s) {
  // Only the two 128-row copy modes reach this function.
  float left[128*96] __attribute__((aligned(32)));
  block_run(c,a,m,k,n,s,left);
}
static void block_product(float *c, const float *a, u32 m, u32 k, u32 n, u32 mode) {
  const blocked_desc *s = &blocked[mode-BLOCK_FIRST];
  if (mode == 187 || mode == 195)
    block_copy(c,a,m,k,n,s);
  else
    block_run(c,a,m,k,n,s,0);
}
