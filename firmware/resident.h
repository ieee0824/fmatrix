// The same 64 MiB can hold eight 8 MiB slots (0..7) or four disjoint
// pairs (8..11). No address above 0x0fffffff is accessed. Never treat
// arbitrary bytes in the upper half of a live pair as an ordinary header.
static u32 resident(const byte **pp, u32 *len, byte *out) {
  const u32 *x = (const u32 *)*pp;
  if (*len < 12 || x[1] > 11)
    return 0;
  enum { SINGLE = 0x314d5246, DOUBLE = 0x324d5246, HALF = 0x800000 };
  int wide = x[1] >= 8;
  u32 i = wide ? 2*(x[1]-8) : x[1];
  u32 magic = wide ? DOUBLE : SINGLE;
  u32 limit = (wide ? 2*HALF : HALF) - 8;
  u32 *slot = (u32 *)(0xc000000 + i*HALF);
  u32 *pair = (u32 *)(0xc000000 + (i & ~1u)*HALF);
  byte *data = (byte *)(slot + 2);
  if (!wide && pair[1] == DOUBLE && !(x[0] == 16 && x[2] == 0))
    return 0;
  if (x[0] == 16) {
    u32 pos = x[2], n = *len - 12;
    if (pos > limit || n > limit - pos)
      return 0;
    if (!pos) {
      if (!wide && pair[1] == DOUBLE) {
        pair[1] = 0;
        pair[HALF/4+1] = 0;
      }
      slot[0] = 0;
      slot[1] = magic;
    }
    if (slot[1] != magic || pos > slot[0])
      return 0;
    for (u32 j = 0; j < n; j++)
      data[pos + j] = (*pp)[12 + j];
    slot[0] = pos + n;
    *(u32 *)out = pos + n;
    return 4;
  }
  if (x[0] != 17 || *len != 20 || slot[1] != magic || slot[0] < 24 || slot[0] > limit ||
      slot[0] != x[2])
    return 0;
  ((u32 *)data)[4] = x[3];
  ((u32 *)data)[5] = x[4];
  *pp = data;
  *len = slot[0];
  return 1;
}
