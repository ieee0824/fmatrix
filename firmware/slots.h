// FAT32 is parsed read-only. Only the contents of two preallocated,
// independently tagged files can change. A new header is committed last.
enum {
  SLOT_SECTORS = 1024,
  APP_MAX = (SLOT_SECTORS - 2) * 512,
  SLOT_MAGIC = 0x31534d46,
  APP_MAGIC = 0x31414d46
};
#define APP ((byte *)0x01000000u)
#define STAGE ((byte *)0x01200000u)
static u32 first, fat, spc, clusters, fatsize, lba[2][SLOT_SECTORS], generation, app_len;
static int active = -1, mounted;
static Sector scratch;
extern const byte board_key[16], fallback[], fallback_end[];
static u32 get16(const byte *p) { return p[0] | (u32)p[1] << 8; }
static u32 get32(const byte *p) { return get16(p) | get16(p + 2) << 16; }
static int valid(u32 c) { return c >= 2 && c - 2 < clusters; }
static u32 locate(u32 c) { return first + (c - 2) * spc; }
static u32 next_cluster(u32 c) {
  if (!valid(c) || c / 128 >= fatsize || !sector(fat + c / 128, &scratch, 0))
    return 0;
  return scratch.word[c % 128] & 0x0fffffff;
}
static int mount_slots(void) {
  byte *b = scratch.b;
  if (!sector(0, &scratch, 0) || get16(b + 510) != 0xaa55)
    return 0;
  u32 base = get32(b + 454), size = get32(b + 458);
  if (!base || base > 65536 || size < 32768 || size > 0x20000000 || !sector(base, &scratch, 0))
    return 0;
  if (get16(b + 11) != 512 || get16(b + 510) != 0xaa55 || get16(b + 17) || get16(b + 22) ||
      !b[16] || b[16] > 2)
    return 0;
  spc = b[13];
  fat = base + get16(b + 14);
  fatsize = get32(b + 36);
  if (!spc || spc > 128 || (spc & (spc - 1)) || !fatsize || fatsize > size / 3 || fat <= base)
    return 0;
  first = fat + fatsize * b[16];
  u32 total = get32(b + 32);
  if (total > size || first >= base + total)
    return 0;
  clusters = base + total - first;
  for (u32 x = spc; x > 1; x >>= 1)
    clusters >>= 1;
  u32 root = get32(b + 44), start[2] = {0, 0};
  for (u32 pass = 0; pass < 32 && valid(root); pass++) {
    for (u32 i = 0; i < spc; i++) {
      if (!sector(locate(root) + i, &scratch, 0))
        return 0;
      for (u32 j = 0; j < 512; j += 32) {
        const byte *e = b + j;
        if (!e[0])
          goto found;
        if (e[11] & 0x1f || get32(e + 28) != SLOT_SECTORS * 512)
          continue;
        unsigned id = e[7] - '0';
        if (id > 1)
          continue;
        unsigned t = 0;
        for (; t < 11; t++)
          if (t != 7 && e[t] != "FMATRIX0BIN"[t])
            break;
        if (t != 11)
          continue;
        if (start[id])
          return 0;
        start[id] = get16(e + 26) | (get16(e + 20) << 16);
      }
    }
    root = next_cluster(root);
  }
found:
  for (u32 id = 0; id < 2; id++) {
    u32 c = start[id];
    for (u32 i = 0; i < SLOT_SECTORS; i += spc) {
      if (!valid(c))
        return 0;
      u32 addr = locate(c);
      for (u32 j = 0; j < id * SLOT_SECTORS + i; j += spc)
        if (lba[j / SLOT_SECTORS][j % SLOT_SECTORS] == addr)
          return 0;
      for (u32 j = 0; j < spc; j++)
        lba[id][i + j] = addr + j;
      c = next_cluster(c);
    }
    if (c < 0xffffff8 || !sector(lba[id][0], &scratch, 0) || scratch.word[0] != SLOT_MAGIC ||
        scratch.word[1] != id || scratch.word[2] != (u32)~SLOT_MAGIC)
      return 0;
    for (u32 i = 0; i < 16; i++) {
      if (board_key[i] != scratch.b[16 + i])
        return 0;
    }
  }
  return 1;
}
static int read_app(u32 id, byte *dst, u32 *gen, u32 *len) {
  if (!sector(lba[id][1], &scratch, 0))
    return 0;
  u32 *h = scratch.word;
  if (h[0] != APP_MAGIC || !h[1] || h[2] < 16 || h[2] > APP_MAX || crc(scratch.b, 16) != h[4])
    return 0;
  *gen = h[1];
  *len = h[2];
  u32 sum = h[3];
  for (u32 j = 0; j < *len; j += 512)
    if (!sector(lba[id][2 + j / 512], (Sector *)(dst + j), 0))
      return 0;
  return get32(dst + 4) == APP_MAGIC && crc(dst, *len) == sum;
}
static void activate(unsigned id, u32 gen, u32 len) {
  for (u32 i = 0; i < len; i++)
    APP[i] = STAGE[i];
  __asm__ volatile(
      "mcr p15,0,%0,c7,c10,0\nmcr p15,0,%0,c7,c10,4\nmcr p15,0,%0,c7,c5,0\nmcr p15,0,%0,c7,c5,4" ::
          "r"(0)
      : "memory");
  generation = gen;
  app_len = len;
  active = id;
}
static void load_apps(void) {
  for (unsigned id = 0; id < 2; id++) {
    u32 gen, len;
    if (read_app(id, STAGE, &gen, &len) && gen > generation)
      activate(id, gen, len);
  }
}
static int install(const byte *image, u32 len) {
  if (!mounted || generation == ~0u || len < 16 || len > APP_MAX || !mount_slots())
    return 0;
  u32 id = active == 0 ? 1 : 0;
  for (u32 j = 0; j < len; j += 512) {
    for (u32 i = 0; i < 512; i++)
      scratch.b[i] = j + i < len ? image[j + i] : 0;
    if (!sector(lba[id][2 + j / 512], &scratch, 1))
      return 0;
  }
  for (u32 j = 0; j < len; j += 512)
    if (!sector(lba[id][2 + j / 512], (Sector *)(STAGE + j), 0))
      return 0;
  for (u32 i = 0; i < len; i++)
    if (STAGE[i] != image[i])
      return 0;
  for (u32 i = 0; i < 128; i++)
    scratch.word[i] = 0;
  u32 *h = scratch.word;
  h[0] = APP_MAGIC;
  h[1] = generation + 1;
  h[2] = len;
  h[3] = crc(image, len);
  h[4] = crc(scratch.b, 16);
  if (!sector(lba[id][1], &scratch, 1))
    return 0;
  u32 gen, sz;
  if (!read_app(id, STAGE, &gen, &sz) || gen != generation + 1 || sz != len ||
      crc(image, len) != crc(STAGE, len))
    return 0;
  activate(id, gen, sz);
  return 1;
}
