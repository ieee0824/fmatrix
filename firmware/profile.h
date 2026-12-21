// Optional ARM1176 performance counters. ARM DDI 0301 and Linux
// drivers/perf/arm_v6_pmu.c describe the event numbers and PMCR bits.
// No interrupts. Never enable this path in QEMU or during normal calls.
typedef struct {
  u32 old, cycles, access, miss, flags, midr, cachetype;
} profile;
static inline u32 pmcr_read(void) {
  u32 x;
  __asm__ volatile("mrc p15,0,%0,c15,c12,0" : "=r"(x)::"memory");
  return x;
}
static inline void pmcr_write(u32 x) {
  __asm__ volatile("mcr p15,0,%0,c15,c12,0" ::"r"(x) : "memory");
}
static int profile_begin(profile *p, int divide64) {
  __asm__ volatile("mrc p15,0,%0,c0,c0,0" : "=r"(p->midr));
  if ((p->midr & 0xff00fff0) != 0x4100b760)
    return 0;
  __asm__ volatile("mrc p15,0,%0,c0,c0,1" : "=r"(p->cachetype));
  p->old = pmcr_read();
  if (p->old & 1)
    return 0;
  // Counter 0: L1D accesses. Counter 1: L1D misses. PMCR.D selects
  // every 64th cycle for long products. Event counts are not divided.
  // Reset both event counters, the cycle counter and all overflow flags.
  pmcr_write((0xau << 20) | (0xbu << 12) | 0x707 | (divide64 ? 8 : 0));
  return 1;
}
static int profile_start(profile *p) { return profile_begin(p, 0); }
static void profile_stop(profile *p) {
  u32 state = pmcr_read();
  pmcr_write(state & ~0x701u);
  p->flags = pmcr_read() & 0x700;
  __asm__ volatile("mrc p15,0,%0,c15,c12,1" : "=r"(p->cycles));
  __asm__ volatile("mrc p15,0,%0,c15,c12,2" : "=r"(p->access));
  __asm__ volatile("mrc p15,0,%0,c15,c12,3" : "=r"(p->miss));
  pmcr_write((p->old & ~7u) | 0x700);
}
