// Resident monitor. USB CDC and UART use the same stop-and-wait protocol.
#include "uart.h"
#include "usb.h"
#include "sd.h"
static u32 lut[256];
static u32 crc(const byte *p, u32 n) {
  u32 c = ~0u;
  while (n--)
    c = (c >> 8) ^ lut[(c ^ *p++) & 255];
  return ~c;
}
#include "slots.h"
extern void cache_on(void);
static void puts_uart(const char *s) {
  while (*s)
    send(*s++);
}
enum { MAX_PAYLOAD = 64 << 20, MAGIC = 0x31584d46, STATUS = 1, RUN = 2, UPDATE = 3 };
#define RX ((byte *)0x02000000u)
#define TX ((byte *)0x07000000u)
static u32 used, want, pending, offset, last_rx;
static int ready;
// GPIO47, active low. Pulses are 120 ms on / 180 ms off. The pause
// separates groups. A configured link has a single long heartbeat.
static void indicate(void) {
  static u32 epoch, last, lit = 1;
  u32 now = NOW;
  if (now - last < 5000)
    return;
  last = now;
  if (now - epoch >= 3000000)
    epoch = now;
  u32 phase = now - epoch, on = phase < 750000;
  if (!configured) {
    on = 0;
    for (u32 i = 0; i < progress; i++)
      on |= phase - i * 300000 < 120000;
  }
  if (on != lit) {
    GPIO(on ? 0x2c : 0x20) = BIT(15);
    lit = on;
  }
}
static void reset_channel(void) {
  used = offset = pending = ready = 0;
  want = 16;
}
static void receive_byte(byte v) {
  if (ready || pending)
    return;
  if (used && NOW - last_rx > 3000000)
    reset_channel();
  last_rx = NOW;
  if (used < 4 && v != (byte)(MAGIC >> (used * 8))) {
    used = (v == (byte)MAGIC);
    if (used)
      RX[0] = v;
    return;
  }
  RX[used++] = v;
  if (used == 16) {
    u32 size = get32(RX + 8);
    if (size > MAX_PAYLOAD) {
      reset_channel();
      return;
    }
    want += size;
  }
  if (used == want)
    ready = 1;
}
typedef u32 (*Application)(const byte *, u32, byte *, u32);
static void dispatch(void) {
  u32 *req = (u32 *)RX, *head = (u32 *)TX, *out = head + 4;
  u32 n = req[2], op = req[1], len = 0, err = 0;
  byte *p = RX + 16;
  if (crc(p, n) != req[3])
    err = 1;
  else if (op == STATUS && n == 0) {
    out[0] = 0x314d5a46;
    out[1] = mounted;
    out[2] = active;
    out[3] = generation;
    out[4] = app_len;
    out[5] = crc(APP, app_len);
    out[6] = sd_error;
    out[7] = online;
    len = 32;
  } else if (op == UPDATE || op == 4) {
    if (n < 32 || n > APP_MAX + 16 || get32(p + 20) != APP_MAGIC || (op == UPDATE && !mounted))
      err = 2;
    else {
      u32 diff = 0;
      for (u32 i = 0; i < 16; i++)
        diff |= p[i] ^ board_key[i];
      if (diff)
        err = 5;
      else if (op == 4) {
        for (u32 i = 16; i < n; i++)
          STAGE[i - 16] = p[i];
        activate(active, generation, n - 16);
        out[0] = generation;
        out[1] = crc(APP, app_len);
        len = 8;
      } else if (!install(p + 16, n - 16))
        err = 3;
      else {
        out[0] = generation;
        out[1] = crc(APP, app_len);
        len = 8;
      }
    }
  } else if (op == RUN && app_len) {
    len = ((Application)APP)(p, n, TX + 16, MAX_PAYLOAD);
    if (!len || len > MAX_PAYLOAD) {
      err = 4;
      len = 0;
    }
  } else
    err = 2;
  head[0] = MAGIC;
  head[1] = err;
  head[2] = len;
  head[3] = crc(TX + 16, len);
  pending = 16 + len;
  offset = 0;
  ready = 0;
}
void monitor(void) {
  init();
  puts_uart("FM-ZERO 1\r\n");
  for (u32 i = 0; i < 256; i++) {
    u32 x = i;
    for (u32 j = 0; j < 8; j++)
      x = (x >> 1) ^ ((x & 1) ? 0xedb88320u : 0);
    lut[i] = x;
  }
  mounted = sd_init() && mount_slots();
  if (mounted)
    load_apps();
  if (!app_len) {
    app_len = (u32)fallback_end - (u32)fallback;
    for (u32 i = 0; i < app_len; i++)
      APP[i] = fallback[i];
  }
  puts_uart(active >= 0 ? "APP OK\r\n" : mounted ? "NO APP\r\n" : "NO SD\r\n");
  reset_channel();
  prepare_usb();
  cache_on();
  usb_start();
  puts_uart("READY\r\n");
  for (;;) {
    usb_poll();
    indicate();
    if (!configured && !pending && !ready && (!used || NOW - last_rx > 3000000))
      retry_enumeration();
    if (!configured && !(UART(24) & 16))
      receive_byte((byte)UART(0));
    if (ready)
      dispatch();
    if (pending) {
      if (configured) {
        u32 n = pending > 63 ? 63 : pending;
        if (tx(IN1, TX + offset, n)) {
          offset += n;
          pending -= n;
        }
      } else {
        send(TX[offset++]);
        pending--;
      }
      if (!pending)
        reset_channel();
    }
  }
}
