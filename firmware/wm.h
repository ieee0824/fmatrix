// Pixel A / W2, five blocks, two independent sweeps of four KV snapshots.
// Every weight pointer comes from a checked, fixed-size, pointer-free layout.
// The only writable data is the current request's stack and reply buffer.
#include "wm_clock.h"
enum {
  WM_OP = 110,
  WM_MAGIC = 0x31574d46,
  WM_WIDTH = 96,
  WM_INNER = 320,
  WM_VOCAB = 4352,
  WM_BLOCKS = 5,
  WM_HEAD = 8,
  WM_KV = 48,
  WM_LEN = 64,
  WM_FIXED = 10308,
  WM_TRIM = 1,
  WM_REUSE_Q = 2,
  WM_PAIR = 4,
  WM_ONE_NORM = 8,
  WM_TABLE = 16,
  WM_TILES = 32,
  WM_TAIL = 64,
  WM_HALF = 128,
  WM_FRONT = 256,
  WM_ROUTE = 512,
  WM_QUARTIC = 1024,
  WM_RECIP = 2048,
  WM_EMB = 0,
  WM_Q,
  WM_OUT,
  WM_UP,
  WM_DOWN,
  WM_MEMORY
};
typedef struct {
  u32 op, rows, cols;
  const byte *data;
} wm_matrix;
typedef struct {
  const float *att, *ff, *qa, *qb;
  wm_matrix q, out, up, gate, down;
} wm_block;
typedef struct {
  const float *pre, *post, *route, *bias, *a[2], *b[2];
  wm_matrix project[2];
} wm_mix;
typedef struct {
  wm_matrix embedding;
  const float *boundary, *final, *kn[2], *angles;
  wm_block layer[WM_BLOCKS];
  wm_mix mix[2];
  const u32 *ids;
  u32 flags;
  wm_clock *clock;
} wm_model;
typedef struct {
  float k[2][WM_KV], v[2][WM_KV];
} wm_kv;
typedef struct {
  float key[WM_LEN * WM_HEAD], value[WM_LEN * WM_HEAD];
} wm_head_cache;
typedef union {
  wm_kv seq[WM_LEN+1];
  wm_head_cache tiles[2][WM_KV / WM_HEAD];
} wm_history;
typedef struct {
  wm_history at[2][4];
} wm_cache;
_Static_assert(sizeof(wm_cache) == 399360, "cache accounting");

static const float *wm_take(const byte **cursor, u32 size) {
  const float *p = (const float *)*cursor;
  *cursor += 4 * size;
  return p;
}
static wm_matrix wm_take_projection(const byte **cursor, u32 op, u32 m, u32 k) {
  wm_matrix w = {op, m, k, *cursor};
  *cursor += mv_weight_bytes(op, m, k);
  return w;
}
static int wm_open(wm_model *m, const u32 *x, u32 len) {
  if (len < 64 || x[0] != WM_OP || !x[1] || x[1] > WM_LEN || x[2] > 4095 ||
      ((x[2] & (WM_HALF|WM_QUARTIC|WM_RECIP)) && !(x[2] & WM_TILES)) || !x[3] || x[3] > x[1] ||
      !x[4] || x[4] > 8 || x[5] > 4 || (x[5] >= 3 && (!(x[2] & WM_TILES) || x[4] != 1)) || x[6] != WM_MAGIC || x[14] || x[15])
    return 0;
  const u32 *kind = x + 8;
  for (u32 i = 0; i < 6; i++)
    if (kind[i] && (kind[i] < MV8 || kind[i] == WM_OP || kind[i] > MV_LAST))
      return 0;
  u32 bytes = 4 * WM_FIXED + mv_weight_bytes(kind[WM_EMB], WM_VOCAB, WM_WIDTH) +
              WM_BLOCKS * (mv_weight_bytes(kind[WM_Q], WM_WIDTH, WM_WIDTH) +
                           mv_weight_bytes(kind[WM_OUT], WM_WIDTH, WM_WIDTH) +
                           2 * mv_weight_bytes(kind[WM_UP], WM_INNER, WM_WIDTH) +
                           mv_weight_bytes(kind[WM_DOWN], WM_WIDTH, WM_INNER)) +
              4 * mv_weight_bytes(kind[WM_MEMORY], WM_KV, WM_WIDTH);
  if (bytes != x[7] || len != 64 + bytes + 4 * (WM_LEN * WM_HEAD + x[3]))
    return 0;
  const byte *p = (const byte *)(x + 16);
  m->flags = x[2];
  m->embedding = wm_take_projection(&p, kind[WM_EMB], WM_VOCAB, WM_WIDTH);
  m->boundary = wm_take(&p, 4 * WM_KV);
  m->final = wm_take(&p, WM_WIDTH);
  for (u32 i = 0; i < 2; i++)
    m->kn[i] = wm_take(&p, WM_HEAD);
  for (u32 i = 0; i < WM_BLOCKS; i++) {
    wm_block *b = &m->layer[i];
    b->att = wm_take(&p, WM_WIDTH);
    b->ff = wm_take(&p, WM_WIDTH);
    b->q = wm_take_projection(&p, kind[WM_Q], WM_WIDTH, WM_WIDTH);
    u32 rank = (i == 4) ? 2 : 1;
    b->qa = wm_take(&p, rank * WM_WIDTH);
    b->qb = wm_take(&p, rank * WM_WIDTH);
    b->out = wm_take_projection(&p, kind[WM_OUT], WM_WIDTH, WM_WIDTH);
    if (m->flags & WM_PAIR)
      b->up = wm_take_projection(&p, kind[WM_UP], 2 * WM_INNER, WM_WIDTH);
    else {
      b->up = wm_take_projection(&p, kind[WM_UP], WM_INNER, WM_WIDTH);
      b->gate = wm_take_projection(&p, kind[WM_UP], WM_INNER, WM_WIDTH);
    }
    b->down = wm_take_projection(&p, kind[WM_DOWN], WM_WIDTH, WM_INNER);
  }
  for (u32 r = 0; r < 2; r++) {
    wm_mix *mixer = &m->mix[r];
    mixer->pre = wm_take(&p, WM_WIDTH);
    mixer->post = wm_take(&p, WM_WIDTH);
    mixer->route = wm_take(&p, 30 * WM_WIDTH);
    mixer->bias = wm_take(&p, 10);
    for (u32 i = 0; i < 2; i++) {
      mixer->project[i] = wm_take_projection(&p, kind[WM_MEMORY], WM_KV, WM_WIDTH);
      if (r) {
        mixer->a[i] = wm_take(&p, 6 * WM_WIDTH);
        mixer->b[i] = wm_take(&p, 6 * WM_KV);
      }
    }
  }
  if (p != (const byte *)(x + 16) + bytes)
    return 0;
  m->angles = wm_take(&p, WM_LEN * WM_HEAD);
  m->ids = (const u32 *)p;
  for (u32 i = 0; i < x[3]; i++)
    if (m->ids[i] >= WM_VOCAB)
      return 0;
  return 1;
}

static inline void wm_copy(float *d, const float *s, u32 n) {
  for (u32 i = 0; i < n; i++)
    d[i] = s[i];
}
static inline float wm_dot(const float *a, const float *b, u32 n) {
  float v = 0;
  for (u32 i = 0; i < n; i++)
    v += a[i] * b[i];
  return v;
}
static void wm_linear(float *out, const float *w, const float *x, u32 rows, u32 cols) {
  for (u32 i = 0; i < rows; i++)
    out[i] = wm_dot(w + i * cols, x, cols);
}
static int wm_project(float *y, const wm_matrix *w, const float *x) {
  if (!w->op) {
    wm_linear(y, (const float *)w->data, x, w->rows, w->cols);
    return 1;
  }
  return mv_product(y, w->data, x, w->rows, w->cols, w->op);
}
static void wm_lookup(float *x, const wm_matrix *w, u32 id) {
  u32 op = w->op;
  if (op < W8_SCALAR) {
    u32 lanes = op == 0 ? 1 : (op == MV16 ? 16 : 8);
    const float *a = (const float *)w->data + (id - id % lanes) * WM_WIDTH + id % lanes;
    for (u32 j = 0; j < WM_WIDTH; j++)
      x[j] = a[j * lanes];
    return;
  }
  if (op >= W6_LINEAR && op <= W6_LITERAL_PAIR) {
    const float *scale = (const float *)(w->data + six_size(WM_VOCAB, WM_WIDTH));
    const byte *row = w->data + (op >= W6_PAIRED ? six_size(id & ~1u, WM_WIDTH) + 4*(id&1)
                                                  : six_size(id, WM_WIDTH));
    for (u32 j = 0; j < WM_WIDTH; j++)
      x[j] = (float)six_read(row, j, op) * scale[id];
    return;
  }
  int four = mv_four(op);
  u32 groups = mv_groups(op) ? 3 : 1;
  const float *scale = (const float *)(w->data + (four ? WM_VOCAB * WM_WIDTH / 2 : WM_VOCAB * WM_WIDTH));
  int paired = (op == W8_PAIR || op == W8_PLD || op == W4_PAIR || op == W4_PLD || op >= W8_A16 || mv_groups(op));
  u32 batch = four ? 8 : 4;
  for (u32 j = 0; j < WM_WIDTH; j++) {
    u32 pos = id * WM_WIDTH + j;
    if (paired)
      pos = (id & ~1u) * WM_WIDTH + 2 * (j - j % batch) + (id & 1) * batch + j % batch;
    int q = four ? (int)((w->data[pos / 2] >> (4 * (pos & 1))) & 15) - 8
                 : ((const signed char *)w->data)[pos];
    x[j] = (float)q * scale[id * groups + (groups == 1 ? 0 : j / 32)];
  }
}
static void wm_norm(float *dst, const float *a, const float *weight, u32 n) {
  double v = (double)wm_dot(a, a, n) / (double)n + 1e-5;
  double root;
  __asm__("vsqrt.f64 %P0,%P1" : "=w"(root) : "w"(v));
  float s = (float)(1.0 / root);
  for (u32 i = 0; i < n; i++)
    dst[i] = a[i] * s * weight[i];
}
static void wm_turn(float *x, u32 n, const float *angle) {
  for (u32 j = 0; j < n; j += 2) {
    float a = x[j], b = x[j + 1], co = angle[j % WM_HEAD], si = angle[(j + 1) % WM_HEAD];
    x[j] = a * co - b * si;
    x[j + 1] = a * si + b * co;
  }
}
// For the CPU reference, evaluate exp with double precision before the
// FP32 softmax and sigmoid casts. |r| <= ln(2)/2 after range reduction.
static double wm_exp(float a) {
  if (!(a >= -87))
    return 0;
  if (a > 87)
    a = 87;
  double x = a;
  int n = (int)(x * 1.4426950408889634 + (x < 0 ? -0.5 : 0.5));
  double r = x - (double)n * 0.69314718055994530942;
  double p = 1.0 / 479001600;
  p = p * r + 1.0 / 39916800;
  p = p * r + 1.0 / 3628800;
  p = p * r + 1.0 / 362880;
  p = p * r + 1.0 / 40320;
  p = p * r + 1.0 / 5040;
  p = p * r + 1.0 / 720;
  p = p * r + 1.0 / 120;
  p = p * r + 1.0 / 24;
  p = p * r + 1.0 / 6;
  p = p * r + 0.5;
  p = p * r + 1;
  p = p * r + 1;
  return p * (double)((mv_number){.u = (u32)(127 + n) << 23}).f;
}

#include "wm_exp.h"
#include "wm_quartic.h"
static inline double wm_exp_eval(float a, u32 flags) {
  if (flags & WM_QUARTIC)
    return wm_exp_quartic(a);
  return flags & WM_TABLE ? wm_exp_short(a) : wm_exp(a);
}
static inline void wm_normalize(float *p, u32 n, float sum, u32 flags) {
  if (flags & WM_RECIP) {
    double inv = 1.0/(double)sum;
    for (u32 i=0; i<n; i++)
      p[i] = wm_ratio(p[i], sum, inv);
  } else {
    for (u32 i=0; i<n; i++)
      p[i] /= sum;
  }
}
#include "wm_tiles.h"
#include "wm_parity.h"

static void wm_delta(float *dst, const float *a, const float *b, const float *x, u32 rank, u32 width) {
  float u[6];
  wm_linear(u, a, x, rank, WM_WIDTH);
  for (u32 j = 0; j < width; j++)
    dst[j] += wm_dot(u, b + j * rank, rank);
}
static int wm_pool(wm_kv *pair, const wm_model *m, const float *const states[5], const float *angle,
                   u32 pass, int initial) {
  float z[5][WM_WIDTH], flat[3 * WM_WIDTH], scores[10], mixed[WM_WIDTH];
  for (u32 r = 0; r < 2; r++) {
    const wm_mix *w = &m->mix[r];
    for (u32 i = 0; i < 5; i++) {
      if (i && initial && (m->flags & WM_ONE_NORM))
        wm_copy(z[i], z[0], WM_WIDTH);
      else
        wm_norm(z[i], states[i], w->pre, WM_WIDTH);
    }
    for (u32 i = 0; i < 3; i++)
      wm_copy(flat + i * WM_WIDTH, z[2 * i], WM_WIDTH);
    if (m->flags & WM_ROUTE) {
      gemv8_hint(scores, w->route, flat, 8, 3 * WM_WIDTH);
      wm_linear(scores + 8, w->route + 8 * 3 * WM_WIDTH, flat, 2, 3 * WM_WIDTH);
    } else
      wm_linear(scores, w->route, flat, 10, 3 * WM_WIDTH);
    for (u32 j = 0; j < 10; j++)
      scores[j] += w->bias[j];
    for (u32 c = 0; c < 2; c++) {
      clear(mixed, WM_WIDTH);
      for (u32 i = 0; i < 5; i++)
        for (u32 j = 0; j < WM_WIDTH; j++)
          mixed[j] += z[i][j] * scores[5 * c + i];
      wm_norm(mixed, mixed, w->post, WM_WIDTH);
      float *dst = r ? pair->v[c] : pair->k[c];
      if (!wm_project(dst, &w->project[c], mixed))
        return 0;
      if (!r) {
        for (u32 j = 0; j < WM_KV; j += WM_HEAD)
          wm_norm(dst + j, dst + j, m->kn[c], WM_HEAD);
        wm_turn(dst, WM_KV, angle);
      } else if (pass)
        wm_delta(dst, w->a[c], w->b[c], mixed, 6, WM_KV);
    }
  }
  return 1;
}
static void wm_attention(float *out, const float *q, const wm_kv *hist, u32 n, u32 channel, u32 flags) {
  float scores[WM_LEN];
  for (u32 j = 0; j < WM_WIDTH / WM_HEAD; j++) {
    u32 offset = (j / 2) * WM_HEAD;
    float peak = -__FLT_MAX__;
    for (u32 i = 0; i < n; i++) {
      float s = wm_dot(q + j * WM_HEAD, hist[i].k[channel] + offset, WM_HEAD) * 0.3535533905932738f;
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
    float *dst = out + j * WM_HEAD;
    clear(dst, WM_HEAD);
    for (u32 i = 0; i < n; i++) {
      float a = scores[i] / (float)sum;
      const float *v = hist[i].v[channel] + offset;
      for (u32 t = 0; t < WM_HEAD; t++)
        dst[t] += v[t] * a;
    }
  }
}
static int wm_pass(float *x, const wm_model *m, void *history, u32 pass, u32 pos, u32 steps) {
  const float *angle = m->angles + pos * WM_HEAD;
  float y[WM_WIDTH], h[WM_WIDTH], q[WM_WIDTH], first[WM_WIDTH], proj[WM_WIDTH], ff[2 * WM_INNER];
  float saved[5][WM_WIDTH];
  const float *states[5] = {x, x, x, x, x};
  wm_kv pair;
  // At position 0 all queries see only the boundary. Hence B=C
  // there, so position 1 also sees identical histories on both visits.
  int same = (m->flags & WM_FRONT) && pos < 2;
  int store = !(m->flags & WM_TAIL) || pos + 1 < steps;
  wm_mark(m->clock, T_OTHER);
  if (store && !wm_pool(&pair, m, states, angle, pass, 1))
    return 0;
  wm_mark(m->clock, T_POOL);
  for (u32 turn = 0; turn < 4; turn++) {
    if (store)
      wm_record(history, pass, turn, &pair, pos+1, m->flags);
    if (((turn ^ pos) & 1) || (same && turn >= 2))
      continue;
    wm_copy(h, x, WM_WIDTH);
    for (u32 i = 0; i < WM_BLOCKS; i++) {
      const wm_block *b = &m->layer[i];
      // The next pool reads layer inputs. On the first visit there is
      // no reader of the final block's output, including in the next turn.
      if (turn < 3) {
        wm_copy(saved[i], h, WM_WIDTH);
        states[i] = saved[i];
      }
      if (!same && (m->flags & WM_TRIM) && turn < 2 && i == 4)
        break;
      wm_mark(m->clock, T_OTHER);
      if ((m->flags & WM_REUSE_Q) && turn >= 2 && i == 0)
        wm_copy(q, first, WM_WIDTH);
      else {
        wm_norm(y, h, b->att, WM_WIDTH);
        if (!wm_project(q, &b->q, y))
          return 0;
        if (pass)
          wm_delta(q, b->qa, b->qb, y, i == 4 ? 2 : 1, WM_WIDTH);
        wm_turn(q, WM_WIDTH, angle);
        if ((m->flags & WM_REUSE_Q) && i == 0)
          wm_copy(first, q, WM_WIDTH);
      }
      wm_mark(m->clock, T_QUERY);
      if (m->flags & WM_HALF)
        wm_half_attention(y, q, history, pass, turn, pos + 1, i % 2, m->flags, m->clock);
      else {
        wm_history *hist = &((wm_cache *)history)->at[pass][turn];
        if (m->flags & WM_TILES)
          wm_tiled_attention(y, q, hist, pos + 1, i % 2, m->flags, m->clock);
        else
          wm_attention(y, q, hist->seq, pos + 1, i % 2, m->flags);
      }
      if (!wm_project(proj, &b->out, y))
        return 0;
      for (u32 j = 0; j < WM_WIDTH; j++)
        h[j] += proj[j];
      wm_mark(m->clock, T_ATT_OUT);
      wm_norm(y, h, b->ff, WM_WIDTH);
      wm_mark(m->clock, T_NORM);
      if (!wm_project(ff, &b->up, y))
        return 0;
      if (!(m->flags & WM_PAIR) && !wm_project(ff + WM_INNER, &b->gate, y))
        return 0;
      wm_mark(m->clock, T_UP_GATE);
      for (u32 j = 0; j < WM_INNER; j++) {
        float g = ff[WM_INNER + j];
        float sig = 1.0f / (1.0f + (float)wm_exp_eval(-g, m->flags));
        ff[j] = g * sig * ff[j];
      }
      wm_mark(m->clock, T_SILU);
      if (!wm_project(proj, &b->down, ff))
        return 0;
      for (u32 j = 0; j < WM_WIDTH; j++)
        h[j] += proj[j];
      wm_mark(m->clock, T_DOWN);
    }
    wm_mark(m->clock, T_OTHER);
    if (store && turn < 3 && !wm_pool(&pair, m, states, angle, pass, 0))
      return 0;
    wm_mark(m->clock, T_POOL);
    // Keep the original input until its second visit.
    if (same || turn >= 2)
      wm_copy(x, h, WM_WIDTH);
  }
  return 1;
}

static __attribute__((noinline)) int wm_run(float *logits, u32 *top, const wm_model *m, u32 steps,
                                            u32 known, void *history) {
  if (m->flags & WM_HALF)
    wm_half_init(history, steps);
  wm_kv first;
  for (u32 c = 0; c < 2; c++) {
    wm_copy(first.k[c], m->boundary + c * WM_KV, WM_KV);
    wm_copy(first.v[c], m->boundary + (c + 2) * WM_KV, WM_KV);
  }
  for (u32 pass = 0; pass < 2; pass++)
    for (u32 t = 0; t < 4; t++) {
      // Padded K and V values must be valid even for a short prefix.
      if ((m->flags & (WM_TILES | WM_HALF)) == WM_TILES) {
        wm_history *hist = &((wm_cache *)history)->at[pass][t];
        for (u32 c = 0; c < 2; c++)
          for (u32 g = 0; g < WM_KV / WM_HEAD; g++) {
            u32 count = ((steps+7) & ~7u) * WM_HEAD;
            clear(hist->tiles[c][g].key, count);
            clear(hist->tiles[c][g].value, count);
          }
      }
      wm_record(history, pass, t, &first, 0, m->flags);
    }
  float x[WM_WIDTH];
  for (u32 pos = 0; pos < steps; pos++) {
    u32 id = pos < known ? m->ids[pos] : top[pos - 1];
    wm_lookup(x, &m->embedding, id);
    if (!wm_pass(x, m, history, 0, pos, steps) || !wm_pass(x, m, history, 1, pos, steps))
      return 0;
    wm_norm(x, x, m->final, WM_WIDTH);
    wm_mark(m->clock, T_OTHER);
    if (!wm_project(logits, &m->embedding, x))
      return 0;
    wm_mark(m->clock, T_HEAD);
    u32 best = 0;
    for (u32 i = 1; i < WM_VOCAB; i++)
      if (logits[i] > logits[best])
        best = i;
    top[pos] = best;
    logits += WM_VOCAB;
    wm_mark(m->clock, T_CHOOSE);
  }
  return 1;
}
// Separate non-inlined frames keep the compact path from reserving the
// larger historical layout on the stack.
static __attribute__((noinline)) int wm_full_run(float *logits, u32 *top, const wm_model *m, u32 steps,
                                                 u32 known) {
  wm_cache history __attribute__((aligned(32)));
  return wm_run(logits, top, m, steps, known, &history);
}
static __attribute__((noinline)) int wm_half_run(float *logits, u32 *top, const wm_model *m, u32 steps,
                                                 u32 known) {
  wm_halves history __attribute__((aligned(32)));
  return wm_run(logits, top, m, steps, known, &history);
}
static __attribute__((noinline)) u32 wm_compute(const u32 *x, u32 len, u32 *res, u32 cap) {
  wm_model model;
  if (!wm_open(&model, x, len))
    return 0;
  u32 steps = x[1], known = x[3], reps = x[4], words = steps * (WM_VOCAB + 1);
  if (cap < 16 + 4 * words)
    return 0;
  profile perf;
  int measure = x[5] == 2 || x[5] == 3;
  wm_clock costs;
  model.clock=x[5]>=3?&costs:(wm_clock*)0;
  for (u32 i=0;i<T_COUNT;i++) costs.us[i]=0;
  if (measure && !profile_start(&perf))
    return 0;
  u32 start = NOW;
  costs.last=start;
  for (u32 rep = 0; rep < reps; rep++) {
    if (!(model.flags & WM_HALF ? wm_half_run : wm_full_run)(
            (float *)(res + 4), res + 4 + steps * WM_VOCAB, &model, steps, known)) {
      if (measure)
        profile_stop(&perf);
      return 0;
    }
    __asm__ volatile("" ::: "memory");
  }
  u32 end = NOW;
  if (model.clock)
    costs.us[T_OTHER]+=end-costs.last;
  res[0] = end - start;
  if (measure)
    profile_stop(&perf);
  res[1] = reps;
  res[2] = 0;
  res[3] = APP_VERSION;
  for (u32 i = 0; i < words; i++) {
    u32 bits = res[4 + i];
    if (i < steps * WM_VOCAB && (bits & 0x7f800000) == 0x7f800000)
      return 0;
    res[2] = res[2] * 31 + bits;
  }
  if (measure) {
    res[4] = perf.cycles;
    res[5] = perf.access;
    res[6] = perf.miss;
    res[7] = perf.flags;
    res[8] = perf.midr;
    res[9] = perf.cachetype;
  }
  if (model.clock) {
    if (!measure)
      for (u32 i=4;i<10;i++) res[i]=0;
    for (u32 i=0;i<T_COUNT;i++)
      res[10+i]=costs.us[i];
    return 40+4*T_COUNT;
  }
  return measure ? 40 : x[5] ? 16 : 16 + 4 * words;
}
