// Temporary RAM-only app for checking the SD boot path. No SD writes.
typedef unsigned u32;
__attribute__((section(".entry"))) u32 run(const unsigned char *input, u32 len, unsigned char *out,
                                           u32 cap) {
  if (len != 4 || cap < 4 || *(const u32 *)input != 0x544f4f42)
    return 0;
  *(u32 *)out = 0x544f4f42;
  volatile u32 *rst = (volatile u32 *)0x2010001c;
  u32 control = (*rst & 0xffffffcf) | 0x5a000020;
  *(volatile u32 *)0x20100024 = 0x5a008000; // allow the reply before reset
  *rst = control;
  return 4;
}
