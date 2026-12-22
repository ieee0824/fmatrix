// Diagnostic mode measures contiguous, non-overlapping time intervals.
// The regular benchmark and inference requests perform no stage reads.
// The microsecond timer can wrap during a request. Unsigned differences
// telescope modulo 2^32, and the host verifies the total.
enum {
  T_OTHER, T_POOL, T_QUERY, T_QK, T_SOFTMAX, T_PV, T_ATT_OUT,
  T_NORM, T_UP_GATE, T_SILU, T_DOWN, T_HEAD, T_CHOOSE, T_COUNT
};
typedef struct {
  u32 last, us[T_COUNT];
} wm_clock;
static void wm_mark(wm_clock *clock, u32 stage) {
  if (!clock)
    return;
  __asm__ volatile("" ::: "memory");
  u32 t=NOW;
  clock->us[stage]+=t-clock->last;
  clock->last=t;
  __asm__ volatile("" ::: "memory");
}
