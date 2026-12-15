// Heartstone: the whole number of any size.
//
// An Earth is sixty-four bits and stops the program when an answer will not
// fit. Most Advent of Code answers fit; the few that do not — a product of
// cycle lengths, a number grown by repeated squaring, a puzzle that asks for
// the hundredth term of something exponential — need a number that grows. That
// is a Heartstone. It is a type of its own rather than a wider Earth so that an
// Earth stays what it is: sixty-four bits in the Value itself, added with one
// instruction, and nothing in an Earth loop pays for a number that might one
// day grow.
//
// A Heartstone is always boxed: a sign and a magnitude, little-endian base 2^32
// limbs, with no zero limbs at the top. Zero is no limbs at all. It is
// immutable, like every value in the language, so it is made once and shared,
// and every operation answers a new one.
//
// The arithmetic verbs take an Earth on either side as readily as a
// Heartstone, and treat it as the Heartstone it equals. The type checker never
// puts the two side by side, but the runtime meets an Earth where it supplied
// one itself — `sum` of an empty Thread is the Earth 0, whatever the Thread
// held — and that must still add.
//
// Division rounds down and the remainder takes the sign of the divisor, as an
// Earth's do, and dividing by zero answers zero. See wp_div in prelude.c.

#include "weave.h"
#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

// A magnitude to read: a Heartstone's own limbs, or an Earth's written out.
typedef struct {
  int32_t sign;
  uint32_t len;
  const uint32_t *d;
  uint32_t buf[2];
} HV;

static void view(Value v, HV *x) {
  if (v.tag == W_HEART) {
    const WHeart *h = (const WHeart *)v.obj;
    x->sign = h->sign;
    x->len = h->len;
    x->d = h->d;
    return;
  }
  int64_t e = v.earth;
  uint64_t m = e < 0 ? (uint64_t)0 - (uint64_t)e : (uint64_t)e;
  x->sign = e < 0 ? -1 : (e > 0);
  x->buf[0] = (uint32_t)m;
  x->buf[1] = (uint32_t)(m >> 32);
  x->len = m == 0 ? 0 : (x->buf[1] ? 2 : 1);
  x->d = x->buf;
}

static WHeart *heart_new(uint32_t cap) {
  WHeart *h = (WHeart *)w_alloc(sizeof(WHeart) + (size_t)(cap ? cap : 1) * sizeof(uint32_t));
  h->obj.rc = W_SHARED;
  h->obj.kind = W_HEART;
  h->sign = 0;
  h->len = 0;
  return h;
}

static Value heart_value(WHeart *h) {
  while (h->len && h->d[h->len - 1] == 0)
    h->len--;
  if (h->len == 0)
    h->sign = 0;
  Value v;
  v.tag = W_HEART;
  v.aux = 0;
  v.obj = &h->obj;
  return v;
}

static Value heart_copy(const HV *x, int32_t sign) {
  WHeart *h = heart_new(x->len);
  memcpy(h->d, x->d, x->len * sizeof(uint32_t));
  h->len = x->len;
  h->sign = x->len ? sign : 0;
  return heart_value(h);
}

Value w_heart_from_i64(int64_t n) {
  HV x;
  view(w_earth(n), &x);
  return heart_copy(&x, x.sign);
}

// ---------------------------------------------------------------- magnitudes

static int mag_cmp(const uint32_t *a, uint32_t an, const uint32_t *b, uint32_t bn) {
  if (an != bn)
    return an < bn ? -1 : 1;
  for (uint32_t i = an; i-- > 0;)
    if (a[i] != b[i])
      return a[i] < b[i] ? -1 : 1;
  return 0;
}

static uint32_t mag_add(uint32_t *r, const uint32_t *a, uint32_t an, const uint32_t *b, uint32_t bn) {
  if (an < bn) {
    const uint32_t *t = a;
    a = b;
    b = t;
    uint32_t tn = an;
    an = bn;
    bn = tn;
  }
  uint64_t c = 0;
  uint32_t i = 0;
  for (; i < bn; i++) {
    c += (uint64_t)a[i] + b[i];
    r[i] = (uint32_t)c;
    c >>= 32;
  }
  for (; i < an; i++) {
    c += a[i];
    r[i] = (uint32_t)c;
    c >>= 32;
  }
  if (c)
    r[i++] = (uint32_t)c;
  return i;
}

// mag_sub writes a − b, which must not be negative.
static uint32_t mag_sub(uint32_t *r, const uint32_t *a, uint32_t an, const uint32_t *b, uint32_t bn) {
  uint64_t borrow = 0;
  uint32_t i = 0;
  for (; i < bn; i++) {
    uint64_t t = (uint64_t)a[i] - b[i] - borrow;
    r[i] = (uint32_t)t;
    borrow = (t >> 32) & 1;
  }
  for (; i < an; i++) {
    uint64_t t = (uint64_t)a[i] - borrow;
    r[i] = (uint32_t)t;
    borrow = (t >> 32) & 1;
  }
  while (an && r[an - 1] == 0)
    an--;
  return an;
}

static uint32_t mag_mul(uint32_t *r, const uint32_t *a, uint32_t an, const uint32_t *b, uint32_t bn) {
  if (an == 0 || bn == 0)
    return 0;
  memset(r, 0, (size_t)(an + bn) * sizeof(uint32_t));
  for (uint32_t i = 0; i < an; i++) {
    uint64_t c = 0, ai = a[i];
    if (ai == 0)
      continue;
    for (uint32_t j = 0; j < bn; j++) {
      c += ai * b[j] + r[i + j];
      r[i + j] = (uint32_t)c;
      c >>= 32;
    }
    r[i + bn] = (uint32_t)c;
  }
  uint32_t n = an + bn;
  while (n && r[n - 1] == 0)
    n--;
  return n;
}

// mag_divsmall writes a ÷ d into q, which may be a, and answers the remainder.
static uint32_t mag_divsmall(uint32_t *q, const uint32_t *a, uint32_t an, uint32_t d) {
  uint64_t r = 0;
  for (uint32_t i = an; i-- > 0;) {
    uint64_t cur = (r << 32) | a[i];
    q[i] = (uint32_t)(cur / d);
    r = cur % d;
  }
  return (uint32_t)r;
}

// mag_divmod is Knuth's algorithm D, as Hacker's Delight writes it: q gets
// an − bn + 1 limbs and r gets bn. It needs an >= bn >= 2.
static void mag_divmod(uint32_t *q, uint32_t *r, const uint32_t *a, uint32_t an, const uint32_t *b,
                       uint32_t bn) {
  int s = __builtin_clz(b[bn - 1]);
  uint32_t *vn = (uint32_t *)malloc(bn * sizeof(uint32_t));
  uint32_t *un = (uint32_t *)malloc((an + 1) * sizeof(uint32_t));
  for (uint32_t i = bn - 1; i > 0; i--)
    vn[i] = (b[i] << s) | (s ? b[i - 1] >> (32 - s) : 0);
  vn[0] = b[0] << s;
  un[an] = s ? a[an - 1] >> (32 - s) : 0;
  for (uint32_t i = an - 1; i > 0; i--)
    un[i] = (a[i] << s) | (s ? a[i - 1] >> (32 - s) : 0);
  un[0] = a[0] << s;

  const uint64_t base = (uint64_t)1 << 32;
  for (int64_t j = (int64_t)(an - bn); j >= 0; j--) {
    uint64_t num = ((uint64_t)un[j + bn] << 32) | un[j + bn - 1];
    uint64_t qhat = num / vn[bn - 1], rhat = num % vn[bn - 1];
    while (qhat >= base || qhat * vn[bn - 2] > ((rhat << 32) | un[j + bn - 2])) {
      qhat--;
      rhat += vn[bn - 1];
      if (rhat >= base)
        break;
    }
    int64_t k = 0, t;
    for (uint32_t i = 0; i < bn; i++) {
      uint64_t p = qhat * vn[i];
      t = (int64_t)un[i + j] - k - (int64_t)(p & 0xFFFFFFFFu);
      un[i + j] = (uint32_t)t;
      k = (int64_t)(p >> 32) - (t >> 32);
    }
    t = (int64_t)un[j + bn] - k;
    un[j + bn] = (uint32_t)t;
    q[j] = (uint32_t)qhat;
    if (t < 0) {
      q[j]--;
      uint64_t c = 0;
      for (uint32_t i = 0; i < bn; i++) {
        c += (uint64_t)un[i + j] + vn[i];
        un[i + j] = (uint32_t)c;
        c >>= 32;
      }
      un[j + bn] += (uint32_t)c;
    }
  }
  for (uint32_t i = 0; i + 1 < bn; i++)
    r[i] = (un[i] >> s) | (s ? un[i + 1] << (32 - s) : 0);
  r[bn - 1] = un[bn - 1] >> s;
  free(vn);
  free(un);
}

// ---------------------------------------------------------------- arithmetic

static Value signed_add(const HV *x, int32_t xs, const HV *y, int32_t ys) {
  if (y->len == 0)
    return heart_copy(x, xs);
  if (x->len == 0)
    return heart_copy(y, ys);
  WHeart *h;
  if (xs == ys) {
    h = heart_new((x->len > y->len ? x->len : y->len) + 1);
    h->len = mag_add(h->d, x->d, x->len, y->d, y->len);
    h->sign = xs;
    return heart_value(h);
  }
  int c = mag_cmp(x->d, x->len, y->d, y->len);
  if (c == 0)
    return heart_value(heart_new(0));
  if (c > 0) {
    h = heart_new(x->len);
    h->len = mag_sub(h->d, x->d, x->len, y->d, y->len);
    h->sign = xs;
  } else {
    h = heart_new(y->len);
    h->len = mag_sub(h->d, y->d, y->len, x->d, x->len);
    h->sign = ys;
  }
  return heart_value(h);
}

Value w_heart_add(Value a, Value b) {
  HV x, y;
  view(a, &x);
  view(b, &y);
  return signed_add(&x, x.sign, &y, y.sign);
}

Value w_heart_sub(Value a, Value b) {
  HV x, y;
  view(a, &x);
  view(b, &y);
  return signed_add(&x, x.sign, &y, -y.sign);
}

Value w_heart_mul(Value a, Value b) {
  HV x, y;
  view(a, &x);
  view(b, &y);
  WHeart *h = heart_new(x.len + y.len);
  h->len = mag_mul(h->d, x.d, x.len, y.d, y.len);
  h->sign = x.sign * y.sign;
  return heart_value(h);
}

Value w_heart_neg(Value a) {
  HV x;
  view(a, &x);
  return heart_copy(&x, -x.sign);
}

Value w_heart_abs(Value a) {
  HV x;
  view(a, &x);
  return heart_copy(&x, x.sign ? 1 : 0);
}

Value w_heart_inc(Value a) { return w_heart_add(a, w_earth(1)); }
Value w_heart_dec(Value a) { return w_heart_sub(a, w_earth(1)); }

// heart_divmod answers both halves, rounded down. Either pointer may be NULL.
static void heart_divmod(Value a, Value b, Value *qo, Value *ro) {
  HV x, y;
  view(a, &x);
  view(b, &y);
  if (y.len == 0 || x.len == 0) {
    if (qo)
      *qo = heart_value(heart_new(0));
    if (ro)
      *ro = heart_value(heart_new(0));
    return;
  }
  WHeart *q, *r;
  if (x.len < y.len || mag_cmp(x.d, x.len, y.d, y.len) < 0) {
    q = heart_new(0);
    r = heart_new(x.len);
    memcpy(r->d, x.d, x.len * sizeof(uint32_t));
    r->len = x.len;
  } else if (y.len == 1) {
    q = heart_new(x.len);
    r = heart_new(1);
    r->d[0] = mag_divsmall(q->d, x.d, x.len, y.d[0]);
    q->len = x.len;
    r->len = 1;
  } else {
    q = heart_new(x.len - y.len + 1);
    r = heart_new(y.len);
    mag_divmod(q->d, r->d, x.d, x.len, y.d, y.len);
    q->len = x.len - y.len + 1;
    r->len = y.len;
  }
  q->sign = x.sign * y.sign;
  r->sign = x.sign;
  Value qv = heart_value(q), rv = heart_value(r);
  // Truncation rounded towards zero; a remainder whose sign is not the
  // divisor's says it should have gone one further down.
  if (((WHeart *)rv.obj)->sign && ((WHeart *)rv.obj)->sign != y.sign) {
    qv = w_heart_sub(qv, w_earth(1));
    rv = w_heart_add(rv, b);
  }
  if (qo)
    *qo = qv;
  if (ro)
    *ro = rv;
}

Value w_heart_div(Value a, Value b) {
  Value q;
  heart_divmod(a, b, &q, NULL);
  return q;
}

Value w_heart_mod(Value a, Value b) {
  Value r;
  heart_divmod(a, b, NULL, &r);
  return r;
}

int w_heart_sign(Value a) {
  HV x;
  view(a, &x);
  return x.sign;
}

bool w_heart_odd(Value a) {
  HV x;
  view(a, &x);
  return x.len && (x.d[0] & 1);
}

Value w_heart_gcd(Value a, Value b) {
  a = w_heart_abs(a);
  b = w_heart_abs(b);
  while (w_heart_sign(b) != 0) {
    Value r = w_heart_mod(a, b);
    a = b;
    b = r;
  }
  return a;
}

Value w_heart_lcm(Value a, Value b) {
  if (w_heart_sign(a) == 0 || w_heart_sign(b) == 0)
    return heart_value(heart_new(0));
  return w_heart_abs(w_heart_mul(w_heart_div(a, w_heart_gcd(a, b)), b));
}

// w_heart_pow raises base to exp. The exponent has to be an Earth's worth, and
// a negative one answers what dividing would: 0, unless the base is 1 or −1.
Value w_heart_pow(Value base, Value exp) {
  int64_t e;
  if (!w_heart_fits(exp, &e))
    w_fail("`pow`: the exponent is too large to raise anything but 0, 1 or −1 to");
  HV b;
  view(base, &b);
  if (e < 0) {
    if (b.len == 1 && b.d[0] == 1)
      return w_heart_from_i64((b.sign < 0 && (e & 1)) ? -1 : 1);
    return heart_value(heart_new(0));
  }
  Value r = w_heart_from_i64(1), sq = base;
  while (e) {
    if (e & 1)
      r = w_heart_mul(r, sq);
    e >>= 1;
    if (e)
      sq = w_heart_mul(sq, sq);
  }
  return r;
}

// ------------------------------------------------------------ comparison

int w_heart_compare(Value a, Value b) {
  HV x, y;
  view(a, &x);
  view(b, &y);
  if (x.sign != y.sign)
    return x.sign < y.sign ? -1 : 1;
  int c = mag_cmp(x.d, x.len, y.d, y.len);
  return x.sign < 0 ? -c : c;
}

bool w_heart_fits(Value a, int64_t *out) {
  if (a.tag == W_EARTH) {
    *out = a.earth;
    return true;
  }
  HV x;
  view(a, &x);
  if (x.len > 2)
    return false;
  uint64_t m = x.len ? x.d[0] : 0;
  if (x.len == 2)
    m |= (uint64_t)x.d[1] << 32;
  if (x.sign >= 0) {
    if (m > (uint64_t)INT64_MAX)
      return false;
    *out = (int64_t)m;
    return true;
  }
  if (m > (uint64_t)INT64_MAX + 1)
    return false;
  *out = m == (uint64_t)INT64_MAX + 1 ? INT64_MIN : -(int64_t)m;
  return true;
}

double w_heart_to_d(Value a) {
  HV x;
  view(a, &x);
  double d = 0;
  for (uint32_t i = x.len; i-- > 0;)
    d = d * 4294967296.0 + x.d[i];
  return x.sign < 0 ? -d : d;
}

// ------------------------------------------------------------------- text

size_t w_heart_room(Value a) {
  HV x;
  view(a, &x);
  return (size_t)x.len * 10 + 2;
}

// w_heart_text writes the number in decimal into out, which has
// w_heart_room(a) bytes, and answers how many it used. Nothing is terminated.
size_t w_heart_text(Value a, char *out) {
  HV x;
  view(a, &x);
  if (x.len == 0) {
    out[0] = '0';
    return 1;
  }
  uint32_t n = x.len;
  uint32_t *t = (uint32_t *)malloc(n * sizeof(uint32_t));
  memcpy(t, x.d, n * sizeof(uint32_t));
  uint32_t *chunks = (uint32_t *)malloc(((size_t)n * 10 / 9 + 2) * sizeof(uint32_t));
  size_t k = 0;
  while (n) {
    chunks[k++] = mag_divsmall(t, t, n, 1000000000u);
    while (n && t[n - 1] == 0)
      n--;
  }
  size_t at = 0;
  if (x.sign < 0)
    out[at++] = '-';
  char tmp[16];
  int w = snprintf(tmp, sizeof tmp, "%u", chunks[k - 1]);
  memcpy(out + at, tmp, (size_t)w);
  at += (size_t)w;
  for (size_t i = k - 1; i-- > 0;) {
    snprintf(tmp, sizeof tmp, "%09u", chunks[i]);
    memcpy(out + at, tmp, 9);
    at += 9;
  }
  free(t);
  free(chunks);
  return at;
}

// w_heart_parse reads a whole number of any length: digits, with a sign in
// front if it likes. Anything else is no number, and answers Stilled.
Value w_heart_parse(const char *s, size_t len) {
  size_t i = 0;
  int32_t sign = 1;
  if (i < len && (s[i] == '-' || s[i] == '+')) {
    if (s[i] == '-')
      sign = -1;
    i++;
  }
  if (i == len)
    return w_stilled();
  for (size_t j = i; j < len; j++)
    if (s[j] < '0' || s[j] > '9')
      return w_stilled();
  WHeart *h = heart_new((uint32_t)((len - i) / 9 + 2));
  uint32_t n = 0;
  while (i < len) {
    size_t take = (len - i) % 9;
    if (take == 0)
      take = 9;
    uint32_t chunk = 0, scale = 1;
    for (size_t j = 0; j < take; j++) {
      chunk = chunk * 10 + (uint32_t)(s[i + j] - '0');
      scale *= 10;
    }
    i += take;
    uint64_t c = chunk;
    for (uint32_t j = 0; j < n; j++) {
      c += (uint64_t)h->d[j] * scale;
      h->d[j] = (uint32_t)c;
      c >>= 32;
    }
    if (c)
      h->d[n++] = (uint32_t)c;
  }
  h->len = n;
  h->sign = sign;
  return w_held(heart_value(h));
}

uint64_t w_heart_digest(Value a) {
  HV x;
  view(a, &x);
  uint64_t d = 14695981039346656037ULL ^ (uint64_t)(int64_t)x.sign;
  for (uint32_t i = 0; i < x.len; i++) {
    d ^= x.d[i];
    d *= 1099511628211ULL;
  }
  return d;
}

Value w_heart_evac(WEvac *e, Value v) {
  WHeart *h = (WHeart *)v.obj;
  size_t bytes = sizeof(WHeart) + (size_t)(h->len ? h->len : 1) * sizeof(uint32_t);
  WHeart *n = (WHeart *)w_evac_alloc(e, bytes);
  w_evac_note(e, h, n);
  memcpy(n, h, bytes);
  n->obj.rc = W_SHARED;
  v.obj = &n->obj;
  return v;
}

// ------------------------------------------------------------- the verbs

Value wp_hearten(Value n) { return n.tag == W_HEART ? n : w_heart_from_i64(n.earth); }

Value wp_earthen(Value h) {
  int64_t n;
  return w_heart_fits(h, &n) ? w_held(w_earth(n)) : w_stilled();
}

Value wp_heartstone(Value text) {
  WAir *a = (WAir *)text.obj;
  return w_heart_parse(a->bytes, a->len);
}

// wp_heartdigits is the decimal digits, most significant first, sign dropped.
Value wp_heartdigits(Value h) {
  size_t room = w_heart_room(h);
  char *buf = (char *)malloc(room);
  size_t n = w_heart_text(h, buf);
  size_t start = buf[0] == '-' ? 1 : 0;
  int64_t *raw = (int64_t *)w_alloc((n - start) * sizeof(int64_t));
  for (size_t i = start; i < n; i++)
    raw[i - start] = buf[i] - '0';
  free(buf);
  return w_thread_packed(raw, n - start, W_EARTH);
}

// wp_heartbits is the binary digits the same way, for the puzzles that count
// or read bits of a number too long for an Earth.
Value wp_heartbits(Value h) {
  HV x;
  view(h, &x);
  size_t n = 1;
  if (x.len)
    n = (size_t)(x.len - 1) * 32 + 32 - (uint32_t)__builtin_clz(x.d[x.len - 1]);
  int64_t *raw = (int64_t *)w_alloc(n * sizeof(int64_t));
  raw[0] = 0;
  for (size_t i = 0; i < n && x.len; i++) {
    size_t bit = n - 1 - i;
    raw[i] = (x.d[bit / 32] >> (bit % 32)) & 1;
  }
  return w_thread_packed(raw, n, W_EARTH);
}
