// Slots 1,3,5,... come from even prefix positions. These positions
// contribute A,B,B,C on turns 0..3. Even slots come from the boundary
// or odd positions and contribute A,A,B,B. Store each vector only once.
typedef struct {
  float key[WM_LEN / 2 * WM_HEAD], value[WM_LEN / 2 * WM_HEAD];
} wm_half_head;
typedef struct {
  wm_half_head h[2][WM_KV / WM_HEAD];
} wm_bank;
typedef struct {
  wm_bank bank[2][5];
} wm_halves;
_Static_assert(sizeof(wm_halves) == 245760, "W2 five half snapshots");
extern void wm_qk_half(float *, const float *, const float *, const float *, u32);
extern void wm_pv_half(float *, const float *, const float *, const float *, u32);

static inline u32 wm_even_bank(u32 turn) { return turn >> 1; }
static inline u32 wm_odd_bank(u32 turn) { return 2 + ((turn + 1) >> 1); }

static void wm_record(void *storage, u32 pass, u32 turn, const wm_kv *pair, u32 slot, u32 flags) {
  if (!(flags & WM_HALF)) {
    wm_insert(&((wm_cache *)storage)->at[pass][turn], pair, slot, flags);
    return;
  }
  if (slot >= WM_LEN || ((slot & 1) ? turn == 2 : (turn & 1)))
    return;
  u32 i = slot >> 1;
  wm_bank *b =
      &((wm_halves *)storage)->bank[pass][(slot & 1) ? wm_odd_bank(turn) : wm_even_bank(turn)];
  u32 off = (i & ~3u) * WM_HEAD + (i & 3);
  for (u32 c = 0; c < 2; c++)
    for (u32 g = 0; g < WM_KV / WM_HEAD; g++) {
      wm_half_head *h = &b->h[c][g];
      for (u32 j = 0; j < WM_HEAD; j++) {
        h->key[off + 4 * j] = pair->k[c][g * WM_HEAD + j];
        h->value[i * WM_HEAD + j] = pair->v[c][g * WM_HEAD + j];
      }
    }
}

static void wm_half_init(wm_halves *a, u32 steps) {
  u32 count = ((steps + 7) & ~7u) * (WM_HEAD / 2);
  for (u32 p = 0; p < 2; p++)
    for (u32 i = 0; i < 5; i++)
      for (u32 c = 0; c < 2; c++)
        for (u32 g = 0; g < WM_KV / WM_HEAD; g++) {
          clear(a->bank[p][i].h[c][g].key, count);
          clear(a->bank[p][i].h[c][g].value, count);
        }
}

static void wm_half_attention(float *out, const float *q, const wm_halves *a, u32 pass, u32 turn,
                              u32 n, u32 channel, u32 flags, wm_clock *clock) {
  const wm_bank *e = &a->bank[pass][wm_even_bank(turn)], *o = &a->bank[pass][wm_odd_bank(turn)];
  u32 padded = (n + 7) & ~7u;
  float dots[2 * WM_LEN] __attribute__((aligned(32)));
  float both[2 * WM_LEN] __attribute__((aligned(32)));
  for (u32 group = 0; group < WM_KV / WM_HEAD; group++) {
    const wm_half_head *even = &e->h[channel][group], *odd = &o->h[channel][group];
    wm_qk_half(dots, q + 2 * group * WM_HEAD, even->key, odd->key, padded);
    wm_mark(clock, T_QK);
    for (u32 j = 0; j < 2; j++) {
      float *scores = both + j * padded;
      const float *z = dots + j * padded;
      float peak = -__FLT_MAX__;
      for (u32 i = 0; i < n; i++) {
        u32 pos = (i & ~7u) + ((i >> 1) & 3) + ((i & 1) << 2);
        float s = z[pos] * 0.3535533905932738f;
        scores[i] = s;
        if (s > peak)
          peak = s;
      }
      double sum = 0;
      for (u32 i = 0; i < n; i++) {
        double p = wm_exp_eval(scores[i] - peak, flags);
        sum += p;
        scores[i] = (float)p;
      }
      for (u32 i = 0; i < n; i++)
        scores[i] /= (float)sum;
      for (u32 i = n; i < padded; i++)
        scores[i] = 0;
    }
    wm_mark(clock, T_SOFTMAX);
    wm_pv_half(out + 2 * group * WM_HEAD, both, even->value, odd->value, padded);
    wm_mark(clock, T_PV);
  }
}
