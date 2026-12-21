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
