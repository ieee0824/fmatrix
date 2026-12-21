// Counterpart to compact.go. Decode directly into bounded work panels.
static const byte *expand(float *dst, u32 count, const byte *p, const byte *end) {
  u32 *out = (u32 *)dst;
  while (count) {
    u32 n = small(64, count);
    count -= n;
    if (p == end)
      return 0;
    u32 w = *p++;
    if (!w) {
      if (end - p < 4)
        return 0;
      u32 value = p[0] | p[1] << 8 | p[2] << 16 | (u32)p[3] << 24;
      p += 4;
      for (u32 j = 0; j < n; j++)
        *out++ = value;
    } else if (w == 33) {
      if ((u32)(end - p) < n)
        return 0;
      float *values = (float *)out;
      for (u32 j = 0; j < n; j++)
        values[j] = (float)(signed char)*p++;
      out += n;
    } else if (w >= 34 && w <= 36) {
      // Exact two's-complement integers with one normal power of two.
      u32 bytes = w - 33;
      if ((u32)(end - p) < 1 + bytes * n || *p == 0 || *p == 255)
        return 0;
      union {
        u32 u;
        float f;
      } scale = {(u32)*p++ << 23};
      float *values = (float *)out;
      if (bytes == 3) {
        for (u32 j = 0; j < n; j++, p += 3) {
          u32 u = p[0] | (u32)p[1] << 8 | (u32)p[2] << 16;
          values[j] = (float)((int)(u << 8) >> 8) * scale.f;
        }
      } else if (bytes == 2) {
        for (u32 j = 0; j < n; j++, p += 2) {
          u32 u = p[0] | (u32)p[1] << 8;
          values[j] = (float)(short)u * scale.f;
        }
      } else {
        for (u32 j = 0; j < n; j++)
          values[j] = (float)(signed char)*p++ * scale.f;
      }
      out += n;
    } else if (w == 32) {
      if ((u32)(end - p) < 4 * n)
        return 0;
      for (u32 j = 0; j < n; j++) {
        *out++ = p[0] | p[1] << 8 | p[2] << 16 | (u32)p[3] << 24;
        p += 4;
      }
    } else {
      if (w > 31 || (u32)(end - p) < 2 + (n * w + 7) / 8)
        return 0;
      u32 base = (u32)p[0] << 23, tz = p[1];
      p += 2;
      if (tz > 23)
        return 0;
      u32 sign = 1u << (w - 1), used = 0;
      // Load two adjacent aligned words per value. A record is used only
      // when both reads stay inside the supplied packet, including at its tail.
      u32 bytes = (n * w + 7) / 8;
      if ((u32)(end - p) >= bytes + 7) {
        const u32 *aligned = (const u32 *)((u32)p & ~3u);
        u32 bit = ((u32)p & 3u) * 8;
        for (u32 j = 0; j < n; j++, bit += w) {
          u32 off = bit & 31;
          const u32 *pair = aligned + (bit >> 5);
          u32 q = pair[0] >> off;
          if (off)
            q |= pair[1] << (32 - off);
          *out++ = (base + ((q & (sign - 1)) << tz)) | ((q & sign) << (32 - w));
        }
        p += bytes;
        continue;
      }
      unsigned long long bits = 0;
      for (u32 j = 0; j < n; j++) {
        while (used < w) {
          bits |= (unsigned long long)*p++ << used;
          used += 8;
        }
        u32 q = (u32)bits;
        bits >>= w;
        used -= w;
        *out++ = (base + ((q & (sign - 1)) << tz)) | ((q & sign) << (32 - w));
      }
    }
  }
  return p;
}
static int compact(float *c, const byte *src, const byte *end, u32 m, u32 k, u32 n, int fast) {
  if (end - src < 4)
    return 0;
  u32 alen = *(const u32 *)src;
  src += 4;
  if (alen > (u32)(end - src))
    return 0;
  const byte *bp = src + alen, *aend = bp;
  float left[2 * MR * KR], right[KR * NR];
  clear(c, m * n);
  for (u32 p = 0; p < k; p += KR) {
    u32 d = small(KR, k - p);
    const byte *next = bp;
    u32 step = fast ? 2 * MR : MR;
    for (u32 i = 0; i < m; i += step) {
      u32 h = small(step, m - i);
      for (u32 r = 0; r < h; r += MR) {
        src = expand(left + r * d, small(MR, h - r) * d, src, aend);
        if (!src)
          return 0;
      }
      next = bp;
      for (u32 j = 0; j < n; j += NR) {
        u32 w = small(NR, n - j);
        next = expand(right, d * w, next, end);
        if (!next)
          return 0;
        if (fast)
          fast_tile(c + i * n + j, left, right, h, d, w, n);
        else
          tile(c + i * n + j, left, right, h, d, w, n);
      }
    }
    bp = next;
  }
  return src == aend && bp == end;
}
