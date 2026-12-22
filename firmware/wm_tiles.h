// The model assigns two adjacent queries to the same KV head. Save
// K transposed in 8-position panels as each position is appended and V
// in ordinary head-major rows. The two matrix products share batch8_rows.
// The true softmax extent is n, even when a tile is incomplete.
extern void batch8_rows(float *, const float *, const float *, u32, u32, u32, u32);

static void wm_insert(wm_history *hist, const wm_kv *pair, u32 pos, u32 flags) {
  if (!(flags & WM_TILES)) {
    for (u32 c = 0; c < 2; c++) {
      wm_copy(hist->seq[pos].k[c], pair->k[c], WM_KV);
      wm_copy(hist->seq[pos].v[c], pair->v[c], WM_KV);
    }
    return;
  }
  if (pos >= WM_LEN)
    return;
  for (u32 c = 0; c < 2; c++) {
    for (u32 g = 0; g < WM_KV / WM_HEAD; g++) {
      wm_head_cache *h = &hist->tiles[c][g];
      u32 off = (pos & ~7u) * WM_HEAD + (pos & 7);
      for (u32 z = 0; z < WM_HEAD; z++) {
        h->key[off + 8*z] = pair->k[c][g*WM_HEAD + z];
        h->value[pos*WM_HEAD+z] = pair->v[c][g*WM_HEAD + z];
      }
    }
  }
}

static void wm_tiled_attention(float *out, const float *q, const wm_history *hist, u32 n, u32 channel,
                               u32 flags, wm_clock *clock) {
  u32 padded = (n + 7) & ~7u;
  float both[2 * WM_LEN] __attribute__((aligned(32)));
  for (u32 group = 0; group < WM_KV / WM_HEAD; group++) {
    const wm_head_cache *h = &hist->tiles[channel][group];
    batch8_rows(both, q + 2*group*WM_HEAD, h->key, 2, WM_HEAD, padded, padded);
    wm_mark(clock, T_QK);
    for (u32 j = 0; j < 2; j++) {
      float *scores = both + j*padded;
      float peak = -__FLT_MAX__;
      for (u32 i = 0; i < n; i++) {
        float s = scores[i] * 0.3535533905932738f;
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
    batch8_rows(out + 2*group*WM_HEAD, both, h->value, 2, padded, WM_HEAD, WM_HEAD);
    wm_mark(clock, T_PV);
  }
}
