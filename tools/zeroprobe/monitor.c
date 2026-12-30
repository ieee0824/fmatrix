// Measurement front end for a Pi-LLM developer boot. The kernel image
// carries a fixed Go executable and a local return image. No SD writes,
// model replacement, dynamic code upload, or host-selected addresses.
#include "uart.h"
typedef unsigned u32;
typedef unsigned char byte;
#define NOW REG(0x20003004)
#include "profile.h"
#include "image.h"

extern void cache_on(void), hal_connect(void), hal_poll(void), call_go(void);
extern int hal_configured(void), hal_tx(const byte *, u32), hal_dev_idle(void),
    hal_dev_warm(void);
extern u32 hal_dev_crc(void);
extern void dev_jump(u32, u32, u32) __attribute__((noreturn));
extern const byte return_kernel[];

__attribute__((used, section(".dev_header")))
const u32 model_signature[2] = {MODEL_BYTES, MODEL_CRC};

enum { MAGIC = 0x31505a46, MAX_FRAME = FRAME_BYTES, CAP = 40 };
#define RX ((byte *)0x01000000)
#define SAMPLE ((byte *)(0x01000000u + MAX_FRAME))
_Static_assert(MAX_FRAME == (4 << 20) || MAX_FRAME == (10 << 20), "frame span");
_Static_assert(0x01000000u + 2 * MAX_FRAME + (8 << 20) <= 0x02c00000u,
               "input plus output/work invade the minimum arena");
#define MAIL ((volatile u32 *)0x00e00000)
static u32 lut[256], reply[CAP], used, wanted, last_rx, selected;
static int ready;

static u32 digest(const byte *p, u32 len) {
  u32 c = ~0u;
  while (len--)
    c = (c >> 8) ^ lut[(c ^ *p++) & 255];
  return ~c;
}

void sara_reset(void) {
  used = 0;
  wanted = 16;
  ready = 0;
}

void sara_rx(byte x) {
  if (ready)
    return;
  u32 now = NOW;
  if (used && now - last_rx > 3000000)
    sara_reset();
  last_rx = now;
  if (used < 4 && x != (byte)(MAGIC >> (8 * used))) {
    used = x == (byte)MAGIC;
    if (used)
      RX[0] = x;
    return;
  }
  RX[used++] = x;
  if (used == 16) {
    u32 n = ((const u32 *)RX)[2];
    if (n > MAX_FRAME - 16) {
      sara_reset();
      return;
    }
    wanted = 16 + n;
  }
  if (used == wanted)
    ready = 1;
}

static int bad_schedule(const struct spec *v, u32 n) {
  if (n > v->size || 576u + v->m*128u + ((16u*v->m+31u)&~31u) + ((n+31u)&~31u) != v->size)
    return 1;
  if (v->family < 57)
    return n < 1104u;
  if (v->family == 81 || v->family == 82 || v->family == 83 || v->family == 84 || v->family == 85 || v->family == 86 || v->family == 87 || v->family == 88 || v->family == 89 || v->family == 90)
    return v->m > 65536u || v->k != 128u || n != 0u;
  if (v->family == 67 || v->family == 91 || v->family == 92 || v->family == 93 || v->family == 94 || v->family == 95 || v->family == 96 || v->family == 97)
    return v->m > 16384u || v->k != 128u || n != 0u;
  if (v->m > 4096u || v->k != 128u)
    return 1;
  switch (v->family) {
    case 64:
    case 65:
    case 66:
    case 68: case 69: case 70: case 71: case 72: case 73: case 74: case 75: case 76: case 77: case 78: case 79: case 80: return n != 0u;
    case 57: return n != 64u + 18u*v->m;
    case 58: return n != 80u + 36u*v->m;
    case 59:
    case 61:
    case 62:
    case 63: return n < 320u || n > (1u<<20);
    default: return 1;
  }
}

static u32 load(const u32 *in, u32 len, u32 *out) {
  selected = 0;
  if (len < 68 || in[0] >= NUM_INPUTS)
    return 0;
  const struct spec *v = &cases[in[0]];
  const u32 *f = in + 1;
  if (v->size > MAX_FRAME - 20 || len != v->size + 4 || f[0] != 0x314d4d50 || f[1] != v->size ||
      f[2] != 1 || f[3] || f[8] != v->size - 32 || f[9] != v->m ||
      f[10] != v->k || f[11] != 4 ||
      (v->family >= 55 ? bad_schedule(v, f[12]) :
       f[12] != ((v->family == 40 || v->family == 43 || v->family == 44 || v->family == 45 || v->family == 46 || v->family == 47 || v->family == 48 || v->family == 49 || v->family == 50 || v->family == 51 || v->family == 52 || v->family == 53 || v->family == 54) ? 1088u : 0u)) ||
      digest((const byte *)f, v->size) != v->crc)
    return 0;
  for (u32 i = 0; i < v->size / 4; i++)
    ((u32 *)SAMPLE)[i] = f[i];
  if (digest(SAMPLE, v->size) != v->crc)
    return 0;
  selected = in[0] + 1;
  out[0] = selected - 1;
  out[1] = v->crc;
  return 2;
}

static int timed(u32 phase, int pmu, u32 *out) {
  MAIL[0] = phase;
  // Only the batched conversion trials have a multi-call setup. The
  // validated row count sets a power of two, never a host repeat field.
  u32 repeat = 1;
  if (phase == 1 && (MAIL[3] == 71 || MAIL[3] == 78 || MAIL[3] == 79 || MAIL[3] == 80)) {
    u32 cap = MAIL[3] == 71 ? 32 : 64;
    while (repeat < cap && repeat * MAIL[1] < 2048)
      repeat <<= 1;
  }
  profile counters = {0};
  if (pmu && !profile_start(&counters))
    return 0;
  u32 begin = NOW;
  do {
    call_go();
    if (MAIL[6])
      break;
  } while (--repeat);
  u32 elapsed = NOW - begin;
  if (pmu)
    profile_stop(&counters);
  if (counters.flags & 0x80000000u)
    return 0;
  out[0] = elapsed;
  out[1] = counters.cycles;
  out[2] = counters.access; // raw event 0, data stalls in the duo image
  out[3] = counters.miss;
  out[4] = counters.flags;
  out[5] = counters.midr;
  out[6] = counters.cachetype;
  return MAIL[6] == 0;
}

static u32 measure(const u32 *in, u32 len, u32 *out) {
  if (!selected || len != 16 || in[0] + 1 != selected)
    return 0;
  const struct spec *v = &cases[selected - 1];
  if (in[1] >= v->count || !in[2] || in[2] > v->limit[in[1]] || in[3] > 1 ||
      (in[3] && !hal_configured()))
    return 0;
  MAIL[1] = v->m;
  MAIL[2] = v->k;
  MAIL[3] = v->family;
  MAIL[4] = in[1];
  MAIL[5] = in[2];
  MAIL[6] = 99;
  MAIL[10] = 0;
  if (!timed(1, in[3], out + 8))
    return 0;
  MAIL[0] = 2;
  call_go();
  if (MAIL[6] || !timed(3, in[3], out + 15))
    return 0;
  MAIL[0] = 4;
  call_go();
  if (MAIL[6] || digest(SAMPLE, v->size) != v->crc)
    return 0;
  for (u32 i = 0; i < 4; i++)
    out[i] = in[i];
  out[4] = MAIL[7];
  out[5] = MAIL[8];
  out[6] = MAIL[9];
  out[7] = 4 * v->m;
  return 22;
}

static int process(void) {
  const u32 *head = (const u32 *)RX, *in = head + 4;
  u32 op = head[1], len = head[2], *out = reply + 4, n = 0;
  int leave = 0;
  if (digest(RX + 16, len) == head[3]) {
    if (op == 1 && len == 0) {
      out[0] = 1;
      out[1] = hal_dev_crc();
      out[2] = hal_configured();
      out[3] = NUM_INPUTS;
      out[4] = selected;
      out[5] = RETURN_CRC;
      n = 6;
    } else if (op == 2)
      n = load(in, len, out);
    else if (op == 3)
      n = measure(in, len, out);
    else if (op == 4 && len == 4 && *in == RETURN_CRC &&
             digest(return_kernel, RETURN_BYTES) == RETURN_CRC) {
      byte *stage = (byte *)0x17800000;
      for (u32 i = 0; i < RETURN_BYTES; i++)
        stage[i] = return_kernel[i];
      if (digest(stage, RETURN_BYTES) == RETURN_CRC) {
        out[0] = RETURN_CRC;
        n = 1;
        leave = 1;
      }
    }
  }
  reply[0] = MAGIC;
  reply[1] = n ? 0 : 1;
  reply[2] = n * 4;
  reply[3] = digest((const byte *)out, n * 4);
  return leave;
}

void generate(void) {
  u32 cfg;
  __asm__ volatile("mrc p15,0,%0,c1,c0,0" : "=r"(cfg));
  const u32 align_bits = 2u | (1u << 22);
  const u32 original_align = cfg & align_bits;
  cfg = (cfg & ~2u) | (1u << 22);
  __asm__ volatile("mcr p15,0,%0,c1,c0,0\nmcr p15,0,%0,c7,c5,4" ::"r"(cfg)
                   : "memory");
  cache_on();
  if (hal_dev_warm())
    hal_connect();
  // Leave the board's GPIO14/15 configuration alone on the USB path.
  // Only the raspi0 run needs the fallback polled serial channel.
  if (!hal_configured())
    init();
  for (u32 i = 0; i < 256; i++) {
    u32 c = i;
    for (u32 j = 0; j < 8; j++)
      c = (c >> 1) ^ ((c & 1) ? 0xedb88320u : 0);
    lut[i] = c;
  }
  for (u32 i = 0; i < 4096; i++)
    ((u32 *)0x00d80000)[i] = 0;
  sara_reset();
  if (!hal_configured()) {
    send('F');
    send('Z');
    send('P');
    send('1');
    send('\n');
  }
  u32 remain = 0, at = 0;
  int leave = 0;
  for (;;) {
    if (hal_dev_warm())
      hal_poll();
    if (!hal_configured() && !ready && !(UART(24) & 16))
      sara_rx((byte)UART(0));
    if (ready && !remain) {
      leave = process();
      remain = 16 + reply[2];
      at = 0;
    }
    if (remain) {
      const byte *src = (const byte *)reply + at;
      u32 size = remain > 63 ? 63 : remain;
      if (hal_configured()) {
        if (!hal_tx(src, size))
          continue;
      } else
        for (u32 i = 0; i < size; i++)
          send(src[i]);
      remain -= size;
      at += size;
      if (!remain) {
        if (leave) {
          u32 until = NOW;
          while (hal_configured() && !hal_dev_idle() && NOW - until < 2000000u)
            hal_poll();
          if (hal_dev_idle()) {
            __asm__ volatile("mrc p15,0,%0,c1,c0,0" : "=r"(cfg));
            cfg = (cfg & ~align_bits) | original_align;
            __asm__ volatile("mcr p15,0,%0,c1,c0,0\nmcr p15,0,%0,c7,c5,4"
                             ::"r"(cfg) : "memory");
            dev_jump(RETURN_BYTES, RETURN_CRC, 0);
          }
          // A failed drain leaves the monitor available for --restore.
          leave = 0;
        }
        sara_reset();
      }
    }
  }
}
