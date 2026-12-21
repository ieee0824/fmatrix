// Full-depth matrix products for the model's exact block dimensions.
typedef void batch_fn(float *, const float *, const float *, u32, u32, u32, u32);
extern batch_fn batch4, batch4_x, batch4_w, batch4_both;
extern batch_fn batch8_rows, batch8_rows_w, batch4_rows, batch4_rows_w;
extern batch_fn batch4_long, batch4_long_both;

typedef struct {
  batch_fn *kernel;
  u32 stripe;
} batch_desc;
static const batch_desc batches[] = {
    {batch4, 4},          {batch4, 8},           {batch4, 16},         {batch4, 24},          {batch4, 32},
    {batch4_both, 4},     {batch4_both, 8},      {batch4_both, 16},    {batch4_both, 24},     {batch4_both, 32},
    {batch8_rows, 8},     {batch8_rows, 16},     {batch8_rows, 32},
    {batch8_rows_w, 8},   {batch8_rows_w, 16},   {batch8_rows_w, 32},
    {batch4_rows, 8},     {batch4_rows, 24},     {batch4_rows_w, 8},   {batch4_rows_w, 24},
    {batch4_long, 8},     {batch4_long, 24},     {batch4_long_both, 8},{batch4_long_both, 24},
    {batch4_x, 8},        {batch4_x, 24},        {batch4_w, 8},        {batch4_w, 24},
};
enum { BATCH_FIRST = 120, BATCH_END = BATCH_FIRST + sizeof(batches)/sizeof(batches[0]) };

static int batch_shape(u32 mode, u32 m, u32 k, u32 n, u32 bytes) {
  int wide = mode >= 130 && mode <= 135;
  return mode >= BATCH_FIRST && mode < BATCH_END && !(k & 3) &&
         !(m & (wide ? 1 : 3)) && !(n & (wide ? 7 : 3)) && bytes == 4 * k * (m + n);
}
static void batch_product(float *c, const float *a, u32 m, u32 k, u32 n, u32 mode) {
  const batch_desc *d = &batches[mode - BATCH_FIRST];
  const float *b = a + m * k;
  for (u32 col = 0; col < n; col += d->stripe)
    d->kernel(c + col, a, b + col * k, m, k, n, small(n - col, d->stripe));
}
