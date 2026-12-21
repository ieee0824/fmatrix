// Optional transport for repeated products. Use up to eight distinct slots.
// The 8 MiB virtual reservation per slot is not touched beyond actual data.
// The serial monitor has CRC-checked each incoming fragment.
static u32 resident(const byte **pp, u32 *len, byte *out) {
  const u32 *x = (const u32 *)*pp;
  if (*len < 12 || x[1] > 7)
    return 0;
  u32 *slot = (u32 *)(0xc000000 + x[1] * 0x800000);
  byte *data = (byte *)(slot + 2);
  if (x[0] == 16) {
    u32 pos = x[2], n = *len - 12;
    if (pos > 0x7ffff8 || n > 0x7ffff8 - pos)
      return 0;
    if (!pos) {
      slot[0] = 0;
      slot[1] = 0x314d5246;
    }
    if (slot[1] != 0x314d5246 || pos > slot[0])
      return 0;
    for (u32 i = 0; i < n; i++)
      data[pos + i] = (*pp)[12 + i];
    slot[0] = pos + n;
    *(u32 *)out = pos + n;
    return 4;
  }
  if (x[0] != 17 || *len != 20 || slot[1] != 0x314d5246 || slot[0] < 24 || slot[0] > 0x7ffff8 ||
      slot[0] != x[2])
    return 0;
  ((u32 *)data)[4] = x[3];
  ((u32 *)data)[5] = x[4];
  *pp = data;
  *len = slot[0];
  return 1;
}
