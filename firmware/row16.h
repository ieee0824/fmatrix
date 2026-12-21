// The 16-bit row layout uses a single stream in each batch. The low
// seven bits are an absolute index into the current partial-product table.
// The high nine are exactly the sign and biased exponent of the scale.
typedef unsigned short halfword;
extern void gather16(float *, const float *, const halfword *, u32, u32, u32, u32);

static int valid_codes(const halfword *refs, const source_group *groups, u32 m, u32 num) {
  for (u32 i = 0; i < m; i++) {
    u32 first = 0;
    for (u32 g = 0; g < num; g++) {
      u32 v = *refs++, e = (v >> 7) & 255;
      if (!e || e == 255 || (v & 127) - first >= groups[g].r)
        return 0;
      first += groups[g].r;
    }
  }
  return 1;
}

// All the variants below consume an already initialised output row.
// The local index needs only three bits when r <= 8. The issue order
// changes in the pipelined variants, but the additions do not.
enum { ROW16_VECTOR=2, ROW16_PIPE=3, ROW8_SCALAR=4, ROW8_VECTOR=5, ROW8_PIPE=6 };
extern void ref16_vector(float *, const float *, const halfword *, u32, u32, u32);
extern void ref16_pipeline(float *, const float *, const halfword *, u32, u32, u32);
extern void ref8_scalar(float *, const float *, const byte *, u32, u32, u32);
extern void ref8_vector(float *, const float *, const byte *, u32, u32, u32);
extern void ref8_pipeline(float *, const float *, const byte *, u32, u32, u32);

static int valid_local(const byte *refs, const source_group *groups, u32 m, u32 num) {
  for (u32 i = 0; i < m; i++)
    for (u32 g = 0; g < num; g++)
      if ((*refs++ & 7) >= groups[g].r)
        return 0;
  for (u32 p = m*num; p & 3; p++)
    if (*refs++ != 0)
      return 0;
  return 1;
}
