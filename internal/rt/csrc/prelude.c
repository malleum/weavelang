// prelude.c — the built-in verbs of Weave, as C functions.
//
// Each verb here matches the signature declared in internal/prelude/prelude.go,
// with arguments in the same order. Verbs that take a function call back
// through w_call, so a partially applied closure works as a pipeline stage.
//
// Threads are strict vectors in this version of the runtime. Fusing a chain of
// bend/sift/seek into a single pass with no intermediate Thread is the next
// optimisation; the semantics are already what fusion would produce, apart
// from `flow`, which needs real laziness and is not implemented yet.

// The build is `-std=c11`, which is strict ISO and hides everything POSIX.
// `rask`, `crust` and `domain` at the bottom of this file need `popen`,
// `mkdtemp` and `rmdir` to hand a program to another language's interpreter,
// so this asks for them here rather than loosening the standard for the whole
// runtime — everything else in it is ISO C and stays that way. It has to come
// before any system header, which weave.h pulls in.
#define _POSIX_C_SOURCE 200809L

#include "weave.h"

#include <ctype.h>
#include <math.h>
#include <stdarg.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
// mkdtemp, rmdir and popen. The runtime is otherwise ISO C; these are what
// running another language's interpreter costs, and every platform the flake
// builds for is POSIX. See the note above lang_run.
#include <sys/wait.h>
#include <unistd.h>

// A growable Value buffer, used to build Threads.
typedef struct {
  Value *items;
  size_t len, cap;
} Buf;

static void buf_push(Buf *b, Value v) {
  if (b->len == b->cap) {
    size_t cap = b->cap ? b->cap * 2 : 8;
    Value *items = (Value *)w_alloc(sizeof(Value) * cap);
    if (b->len) {
      memcpy(items, b->items, sizeof(Value) * b->len);
      // The old array is unreachable the moment the new one replaces it: a Buf
      // is a local, and nothing has seen its storage yet.
      w_free(b->items, sizeof(Value) * b->cap);
    }
    b->items = items;
    b->cap = cap;
  }
  b->items[b->len++] = v;
}

// buf_thread hands back the doubling slack as it seals the buffer: a Buf that
// grew to 2048 to hold 1300 elements has 11 KB nobody will ever ask it for.
static Value buf_thread(Buf *b) { return w_thread_fit(b->items, b->len, b->cap); }

// EBuf is Buf for a verb that knows every element will carry the same tag: the
// same doubling, eight bytes to the element rather than sixteen, sealed into a
// packed Thread. See the layout note in weave.h.
typedef struct {
  int64_t *items;
  size_t len, cap;
} EBuf;

static void ebuf_push(EBuf *b, int64_t v) {
  if (b->len == b->cap) {
    size_t cap = b->cap ? b->cap * 2 : 8;
    int64_t *items = (int64_t *)w_alloc(sizeof(int64_t) * cap);
    if (b->len) {
      memcpy(items, b->items, sizeof(int64_t) * b->len);
      w_free(b->items, sizeof(int64_t) * b->cap);
    }
    b->items = items;
    b->cap = cap;
  }
  b->items[b->len++] = v;
}

static Value ebuf_thread(EBuf *b, uint32_t elem) {
  return w_thread_packed_fit(b->items, b->len, b->cap, elem);
}

// PBuf is a Buf that packs itself when it can.
//
// EBuf is for a verb that *knows* every element will be an Earth — a parse, a
// span. These are the other kind: `unravel`, `uniq`, `plait`, `pivot` build a
// Thread out of elements they are handed one at a time, and whether those are
// all Earths is a fact about the input rather than about the verb. So the
// buffer starts hopeful and widens the first time it is proved wrong, which is
// the same bargain the Web makes between its flat table and its trie.
//
// Only W_EARTH packs. The layout works for any Power that lives in the Value
// itself, but a Fire fills four bytes of an eight-byte union and a Water is a
// double: reading either back as an `int64_t` is only sound if whoever wrote it
// zeroed the rest, and nothing promises that. Earth is where the memory is.
typedef struct {
  int64_t *raw;  // while packing
  Value *items;  // once widened
  size_t len, cap;
  bool wide;
} PBuf;

static void pbuf_widen(PBuf *b) {
  size_t cap = b->cap ? b->cap : 8;
  Value *items = (Value *)w_alloc(sizeof(Value) * cap);
  for (size_t i = 0; i < b->len; i++)
    items[i] = w_earth(b->raw[i]);
  if (b->cap)
    w_free(b->raw, sizeof(int64_t) * b->cap);
  b->raw = NULL;
  b->items = items;
  b->cap = cap;
  b->wide = true;
}

// pbuf_reserve allocates for a length the caller already knows.
//
// It is not an optimisation to skip: doubling from eight costs nineteen
// reallocations and nineteen copies for three million elements, and a verb like
// `sortby` — which knows its answer is exactly as long as its argument — pays
// all of that for nothing. Measured, routing `sortby` through a doubling buffer
// made it 1.6x *slower* than the array it used to allocate once.
static void pbuf_reserve(PBuf *b, size_t n) {
  if (n <= b->cap || n == 0)
    return;
  if (b->wide) {
    Value *items = (Value *)w_alloc(sizeof(Value) * n);
    if (b->len)
      memcpy(items, b->items, sizeof(Value) * b->len);
    if (b->cap)
      w_free(b->items, sizeof(Value) * b->cap);
    b->items = items;
  } else {
    int64_t *raw = (int64_t *)w_alloc(sizeof(int64_t) * n);
    if (b->len)
      memcpy(raw, b->raw, sizeof(int64_t) * b->len);
    if (b->cap)
      w_free(b->raw, sizeof(int64_t) * b->cap);
    b->raw = raw;
  }
  b->cap = n;
}

static void pbuf_push(PBuf *b, Value v) {
  if (!b->wide && v.tag != W_EARTH)
    pbuf_widen(b);
  if (b->len == b->cap) {
    size_t cap = b->cap ? b->cap * 2 : 8;
    if (b->wide) {
      Value *items = (Value *)w_alloc(sizeof(Value) * cap);
      if (b->len) {
        memcpy(items, b->items, sizeof(Value) * b->len);
        w_free(b->items, sizeof(Value) * b->cap);
      }
      b->items = items;
    } else {
      int64_t *raw = (int64_t *)w_alloc(sizeof(int64_t) * cap);
      if (b->len) {
        memcpy(raw, b->raw, sizeof(int64_t) * b->len);
        w_free(b->raw, sizeof(int64_t) * b->cap);
      }
      b->raw = raw;
    }
    b->cap = cap;
  }
  if (b->wide)
    b->items[b->len++] = v;
  else
    b->raw[b->len++] = v.earth;
}

static Value pbuf_thread(PBuf *b) {
  if (b->wide)
    return w_thread_fit(b->items, b->len, b->cap);
  if (b->len == 0)
    return w_thread((Value *)w_alloc(sizeof(Value)), 0);
  return w_thread_packed_fit(b->raw, b->len, b->cap, W_EARTH);
}

static WAir *air_of(Value v) { return (WAir *)v.obj; }
static WThread *thr_of(Value v) { return (WThread *)v.obj; }

// call1 and call2 go through the inline fast paths rather than w_call itself:
// a saturated closure is then an indirect jump with no call in front of it,
// which on a verb that runs its function once per element is worth having.
static Value call1(Value f, Value a) { return w_call1(f, a); }
static Value call2(Value f, Value a, Value b) { return w_call2(f, a, b); }

// ------------------------------------------------------------------- numbers

#define BOTH_WATER(a, b) ((a).tag == W_WATER || (b).tag == W_WATER)
static double as_d(Value v) { return v.tag == W_WATER ? v.water : (double)v.earth; }

// inc and dec are `add x 1` and `sub x 1` under a name, because stepping by one
// is what half the arithmetic in an Advent of Code program is and `add 1` reads
// like the number matters.
Value wp_inc(Value a) {
  return a.tag == W_WATER ? w_water(a.water + 1.0) : w_add_e(a, w_earth(1));
}
Value wp_dec(Value a) {
  return a.tag == W_WATER ? w_water(a.water - 1.0) : w_sub_e(a, w_earth(1));
}

// The general forms dispatch on the tag and then hand the Earth case to the
// specialised helpers, so `-overflow` covers both spellings of `add`.
Value wp_add(Value a, Value b) {
  return BOTH_WATER(a, b) ? w_water(as_d(a) + as_d(b)) : w_add_e(a, b);
}
Value wp_sub(Value a, Value b) {
  return BOTH_WATER(a, b) ? w_water(as_d(a) - as_d(b)) : w_sub_e(a, b);
}
Value wp_mul(Value a, Value b) {
  return BOTH_WATER(a, b) ? w_water(as_d(a) * as_d(b)) : w_mul_e(a, b);
}
// Division rounds down, and the remainder takes the sign of the divisor.
//
// That is Python's rule and not C's, and the difference shows the moment a
// number goes negative: `div (neg 7) 3` is -3 rather than -2, and `mod (neg 7)
// 3` is 2 rather than -1. C rounds towards zero and gives the remainder the
// sign of the *dividend*, which means `mod` there answers a negative number
// about a third of the time — and almost nothing anyone writes `mod` for wants
// that. Wrapping an index round a grid, walking a cycle, hashing into a table:
// every one of them wants a residue in `0 .. b-1`, and every one of them is
// written `mod (add i step) n` with no thought about whether `i` went below
// zero. Under C's rule that is a bug that only appears with some inputs.
//
// What it costs is the identity `abs (mod a b) <= abs a`, and agreement with C
// and Go for negative operands. What it keeps is the one that matters:
// `a = add (mul (div a b) b) (mod a b)` holds for every b except zero, which is
// as true here as it was before.
//
// Dividing an Earth by zero answers zero, and so does the remainder.
//
// There is no whole number to answer with, so the choices were: stop the
// program, answer a `Hold`, or name a value. Stopping is a failure nothing can
// catch and nothing can see coming. A `Hold` is the honest type but it taxes
// every division in the language for a divisor that is almost never zero, and
// `div a b | otherwise 0` written everywhere is the same zero with more words
// around it.
//
// So it is named, the way Gleam names it. It is worth knowing that this gives
// up the identity `a = mul (div a b) b | add (mod a b)` at b = 0 — some
// languages keep that by answering `mod a 0` with `a` — but "dividing by zero
// gives zero" is one rule for both verbs and the one people remember.
//
// A Water divides by zero the way IEEE says: infinity, or a NaN for 0.0/0.0.
// That is not an error either, and `inf` is a value the language already has.
Value wp_div(Value a, Value b) {
  if (BOTH_WATER(a, b))
    return w_water(as_d(a) / as_d(b));
  return w_div_e(a, b);
}
Value wp_mod(Value a, Value b) { return w_mod_e(a, b); }
Value wp_abs(Value a) {
  if (a.tag == W_WATER)
    return w_water(a.water < 0 ? -a.water : a.water);
  return w_earth(a.earth < 0 ? -a.earth : a.earth);
}
Value wp_neg(Value a) {
  return a.tag == W_WATER ? w_water(-a.water) : w_earth(-a.earth);
}
Value wp_min(Value a, Value b) { return w_compare(a, b) <= 0 ? a : b; }
Value wp_max(Value a, Value b) { return w_compare(a, b) >= 0 ? a : b; }
Value wp_even(Value n) { return w_spirit(n.earth % 2 == 0); }
Value wp_odd(Value n) { return w_spirit(n.earth % 2 != 0); }
// divby d n: is n divisible by d.
// `divby 0 n` is the one place the rule above would say something silly. With
// `mod n 0` answering zero, "is the remainder zero" would call every number
// divisible by zero. Divisibility has an answer of its own — nothing divides
// into zero except zero itself — so that is what it says.
Value wp_divby(Value d, Value n) {
  if (d.earth == 0)
    return w_spirit(n.earth == 0);
  return w_spirit(n.earth % d.earth == 0);
}

// ---------------------------------------------------------- compare & logic

Value wp_eq(Value a, Value b) { return w_spirit(w_equal(a, b)); }
Value wp_neq(Value a, Value b) { return w_spirit(!w_equal(a, b)); }
// Comparisons read as `gt bound value`, so the pipeline `| sift (gt 10)` keeps
// 'greater than 10'.
Value wp_lt(Value b, Value a) { return w_spirit(w_compare(a, b) < 0); }
Value wp_lte(Value b, Value a) { return w_spirit(w_compare(a, b) <= 0); }
Value wp_gt(Value b, Value a) { return w_spirit(w_compare(a, b) > 0); }
Value wp_gte(Value b, Value a) { return w_spirit(w_compare(a, b) >= 0); }

Value wp_and(Value a, Value b) { return w_spirit(a.spirit && b.spirit); }
Value wp_or(Value a, Value b) { return w_spirit(a.spirit || b.spirit); }
Value wp_not(Value a) { return w_spirit(!a.spirit); }
Value wp_pick(Value c, Value a, Value b) { return c.spirit ? a : b; }

// --------------------------------------------------------------------- fire

Value wp_isdigit(Value c) { return w_spirit(c.fire < 128 && isdigit((int)c.fire)); }
Value wp_isalpha(Value c) { return w_spirit(c.fire < 128 && isalpha((int)c.fire)); }
Value wp_isspace(Value c) { return w_spirit(c.fire < 128 && isspace((int)c.fire)); }

// ---------------------------------------------------------------------- air

Value wp_lines(Value text) {
  WAir *a = air_of(text);
  Buf b = {0};
  size_t start = 0;
  for (size_t i = 0; i <= a->len; i++) {
    if (i == a->len || a->bytes[i] == '\n') {
      // A trailing newline ends the last line rather than starting an empty
      // one, which is what every input file looks like.
      if (i == a->len && i == start)
        break;
      buf_push(&b, w_air(a->bytes + start, i - start));
      start = i + 1;
    }
  }
  return buf_thread(&b);
}

Value wp_words(Value text) {
  WAir *a = air_of(text);
  Buf b = {0};
  size_t i = 0;
  while (i < a->len) {
    while (i < a->len && isspace((unsigned char)a->bytes[i]))
      i++;
    size_t start = i;
    while (i < a->len && !isspace((unsigned char)a->bytes[i]))
      i++;
    if (i > start)
      buf_push(&b, w_air(a->bytes + start, i - start));
  }
  return buf_thread(&b);
}

// carve is `words` with the separators named: the runs of text lying between
// any of these characters, empty runs dropped.
//
// It is the verb for input with punctuation in it, which is most input. Weave
// had `split`, which takes one separator, and `words`, which takes whitespace
// and nothing else — so a line like `Machine [1,2] (3)` was six chained
// `replace` calls before `words` could be reached for, which is eight lines
// saying one thing. `carve "[](){}, " l` is the line.
//
// Separators are bytes, which is what every input that needs this uses; a rune
// above ASCII is never a separator and so passes through inside a run.
Value wp_carve(Value seps, Value text) {
  WAir *s = air_of(seps);
  WAir *a = air_of(text);

  bool cut[256] = {false};
  for (size_t i = 0; i < s->len; i++)
    cut[(unsigned char)s->bytes[i]] = true;

  Buf b = {0};
  size_t i = 0;
  while (i < a->len) {
    while (i < a->len && cut[(unsigned char)a->bytes[i]])
      i++;
    size_t start = i;
    while (i < a->len && !cut[(unsigned char)a->bytes[i]])
      i++;
    if (i > start)
      buf_push(&b, w_air(a->bytes + start, i - start));
  }
  return buf_thread(&b);
}

// rune_width is how many bytes the character starting at i occupies, never
// running past the end of the text.
static size_t rune_width(const WAir *a, size_t i) {
  unsigned char c = (unsigned char)a->bytes[i];
  size_t n = 1;
  if (c >= 0xF0)
    n = 4;
  else if (c >= 0xE0)
    n = 3;
  else if (c >= 0xC0)
    n = 2;
  return i + n > a->len ? 1 : n;
}

Value wp_fires(Value text) {
  WAir *a = air_of(text);
  Buf b = {0};
  for (size_t i = 0; i < a->len;) {
    unsigned char c = (unsigned char)a->bytes[i];
    uint32_t r = c;
    size_t n = rune_width(a, i);
    if (n == 2)
      r = c & 0x1F;
    else if (n == 3)
      r = c & 0x0F;
    else if (n == 4)
      r = c & 0x07;
    for (size_t k = 1; k < n; k++)
      r = (r << 6) | ((unsigned char)a->bytes[i + k] & 0x3F);
    buf_push(&b, w_fire(r));
    i += n;
  }
  return buf_thread(&b);
}

// A verb that reads its argument element by element reads text as its Fires,
// the way `first` and `nth` do.
static Value elements(Value xs) { return xs.tag == W_AIR ? wp_fires(xs) : xs; }


Value wp_split(Value sep, Value text) {
  WAir *s = air_of(sep), *a = air_of(text);
  Buf b = {0};
  if (s->len == 0) {
    // Splitting on nothing gives one piece per character — as text, since that
    // is what `split` promises. Handing back `fires` here was a Thread of Fires
    // wearing the type of a Thread of Air, and the first verb to treat one as
    // text read a character code as a pointer.
    for (size_t i = 0; i < a->len;) {
      size_t n = rune_width(a, i);
      buf_push(&b, w_air(a->bytes + i, n));
      i += n;
    }
    return buf_thread(&b);
  }
  size_t start = 0;
  for (size_t i = 0; i + s->len <= a->len;) {
    if (memcmp(a->bytes + i, s->bytes, s->len) == 0) {
      buf_push(&b, w_air(a->bytes + start, i - start));
      i += s->len;
      start = i;
    } else {
      i++;
    }
  }
  buf_push(&b, w_air(a->bytes + start, a->len - start));
  return buf_thread(&b);
}

Value wp_scour(Value text) {
  WAir *a = air_of(text);
  size_t i = 0, j = a->len;
  while (i < j && isspace((unsigned char)a->bytes[i]))
    i++;
  while (j > i && isspace((unsigned char)a->bytes[j - 1]))
    j--;
  return w_air(a->bytes + i, j - i);
}

Value wp_join(Value sep, Value parts) {
  WThread *t = thr_of(parts);
  WAir *s = air_of(sep);
  size_t total = 0;
  for (size_t i = 0; i < t->len; i++)
    total += air_of(thr_at(t, i))->len;
  if (t->len > 1)
    total += s->len * (t->len - 1);
  char *out = (char *)w_alloc(total ? total : 1);
  size_t at = 0;
  for (size_t i = 0; i < t->len; i++) {
    if (i && s->len) {
      memcpy(out + at, s->bytes, s->len);
      at += s->len;
    }
    WAir *p = air_of(thr_at(t, i));
    memcpy(out + at, p->bytes, p->len);
    at += p->len;
  }
  return w_air(out, at);
}

Value wp_air(Value v) {
  size_t len = 0;
  char *bytes = w_render(v, &len);
  return w_air(bytes, len);
}

// ------------------------------------------------- reading a Power from text
//
// One verb per Power, named for it: `earth "42"` is `Held 42`, and `earth "x"`
// is `Stilled`. These replaced a single `parse` whose first argument was a
// type rather than a value — the one verb in the language that needed the
// checker and the code generator to know its name.

Value wp_earth(Value text) {
  WAir *a = air_of(text);
  char tmp[32];
  if (a->len == 0 || a->len >= sizeof(tmp))
    return w_stilled();
  memcpy(tmp, a->bytes, a->len);
  tmp[a->len] = 0;
  char *end = NULL;
  long long n = strtoll(tmp, &end, 10);
  if (end == tmp || *end != 0)
    return w_stilled();
  return w_held(w_earth(n));
}

Value wp_water(Value text) {
  WAir *a = air_of(text);
  char tmp[64];
  if (a->len == 0 || a->len >= sizeof(tmp))
    return w_stilled();
  memcpy(tmp, a->bytes, a->len);
  tmp[a->len] = 0;
  char *end = NULL;
  double d = strtod(tmp, &end);
  if (end == tmp || *end != 0)
    return w_stilled();
  return w_held(w_water(d));
}

Value wp_fire(Value text) {
  Value runes = wp_fires(text);
  if (w_thread_len(runes) != 1)
    return w_stilled();
  return w_held(w_thread_at(runes, 0));
}

// --------------------------------------------------------------------- hold

Value wp_otherwise(Value dflt, Value h) {
  return w_is_held(h) ? w_hold_inner(h) : dflt;
}
Value wp_holds(Value h) { return w_spirit(w_is_held(h)); }

// woven is `holds` for the other half of the pair. Without it, asking whether a
// Weaving succeeded is a two-armed `ward` — which is fine when you want the
// value and clumsy when you only want to know.
Value wp_woven(Value w) { return w_spirit(w_data_index(w) == 0); }

// A Weaving is a two-case sum type on the general data representation, so
// `Woven` is index 0 and `Gentled` index 1, exactly as they are written.
Value wp_rescue(Value dflt, Value w) {
  return w_data_index(w) == 0 ? w_data_field(w, 0) : dflt;
}

// snag is rescue from the other side: the value the weaving snagged on. A
// `gentle` that stopped early put its answer there, and a `harvest` that could
// not convert put the offending element there, so both are read out this way.
Value wp_snag(Value dflt, Value w) {
  return w_data_index(w) == 1 ? w_data_field(w, 0) : dflt;
}

// ------------------------------------------------------------------ threads

Value wp_bend(Value f, Value xs) {
  WThread *t = thr_of(xs);
  Value *out = (Value *)w_alloc(sizeof(Value) * (t->len ? t->len : 1));
  for (size_t i = 0; i < t->len; i++)
    out[i] = call1(f, thr_at(t, i));
  return w_thread(out, t->len);
}

Value wp_sift(Value p, Value xs) {
  WThread *t = thr_of(xs);
  Buf b = {0};
  for (size_t i = 0; i < t->len; i++)
    if (call1(p, thr_at(t, i)).spirit)
      buf_push(&b, thr_at(t, i));
  return buf_thread(&b);
}

Value wp_braid(Value f, Value seed, Value xs) {
  WThread *t = thr_of(xs);
  Value acc = seed;
  for (size_t i = 0; i < t->len; i++)
    acc = call2(f, acc, thr_at(t, i));
  return acc;
}

Value wp_seek(Value p, Value xs) {
  WThread *t = thr_of(xs);
  for (size_t i = 0; i < t->len; i++)
    if (call1(p, thr_at(t, i)).spirit)
      return w_held(thr_at(t, i));
  return w_stilled();
}

Value wp_span(Value lo, Value hi) {
  if (hi.earth < lo.earth)
    return w_thread_empty();
  size_t n = (size_t)(hi.earth - lo.earth + 1);
  Value *out = (Value *)w_alloc(sizeof(Value) * n);
  for (size_t i = 0; i < n; i++)
    out[i] = w_earth(lo.earth + (int64_t)i);
  return w_thread(out, n);
}

// under is `span 0 (sub n 1)` — the positions of n things rather than a range
// between two numbers. `span` is inclusive at both ends, which is what an input
// written `11-22` means, and that leaves "the first n whole numbers" spelled
// with a `sub` every time. It was written eight times across four of the twelve
// Advent of Code 2025 programs.
Value wp_under(Value n) {
  if (n.earth <= 0)
    return w_thread_empty();
  size_t len = (size_t)n.earth;
  Value *out = (Value *)w_alloc(sizeof(Value) * len);
  for (size_t i = 0; i < len; i++)
    out[i] = w_earth((int64_t)i);
  return w_thread(out, len);
}

// copies is `repeat` for a Thread rather than for text. A starting board, a row
// of zeroes, a counter per shape — all of them were `span 1 n | bend (i : 0)`,
// which says nothing about what it is for.
Value wp_copies(Value n, Value v) {
  if (n.earth <= 0)
    return w_thread_empty();
  size_t len = (size_t)n.earth;
  Value *out = (Value *)w_alloc(sizeof(Value) * len);
  for (size_t i = 0; i < len; i++)
    out[i] = v;
  return w_thread(out, len);
}

// size works on every collection. Values carry their tag, so one function
// serves the whole Bulk Talent.
Value wp_len(Value xs) {
  switch (xs.tag) {
  case W_THREAD:
    return w_earth((int64_t)w_thread_len(xs));
  case W_WEB:
  case W_CIRCLE:
    return w_earth((int64_t)w_web_size(xs));
  case W_TAVEREN:
    return w_earth((int64_t)w_taveren_size(xs));
  case W_PATTERN: {
    WPattern *p = (WPattern *)xs.obj;
    return w_earth((int64_t)(p->rows * p->cols));
  }
  case W_AIR: {
    // Runes, not bytes, so that `size` agrees with `runes | size`.
    WAir *a = air_of(xs);
    int64_t n = 0;
    for (size_t i = 0; i < a->len; i++)
      if (((unsigned char)a->bytes[i] & 0xC0) != 0x80)
        n++;
    return w_earth(n);
  }
  default:
    return w_earth(0);
  }
}

Value wp_count(Value p, Value xs) {
  WThread *t = thr_of(xs);
  int64_t n = 0;
  for (size_t i = 0; i < t->len; i++)
    if (call1(p, thr_at(t, i)).spirit)
      n++;
  return w_earth(n);
}

Value wp_sum(Value xs) {
  WThread *t = thr_of(xs);
  if (t->len == 0)
    return w_earth(0);
  Value acc = thr_at(t, 0);
  for (size_t i = 1; i < t->len; i++)
    acc = wp_add(acc, thr_at(t, i));
  return acc;
}

Value wp_prod(Value xs) {
  WThread *t = thr_of(xs);
  if (t->len == 0)
    return w_earth(1);
  Value acc = thr_at(t, 0);
  for (size_t i = 1; i < t->len; i++)
    acc = wp_mul(acc, thr_at(t, i));
  return acc;
}

// air_at is the byte offset of the nth rune, or the whole length when the text
// runs out first. Text is sliced by rune and not by byte, so that `take` agrees
// with `len` and never cuts a character in half.
static size_t air_at(const WAir *a, int64_t n) {
  if (n <= 0)
    return 0;
  size_t i = 0;
  int64_t seen = 0;
  while (i < a->len) {
    i++;
    while (i < a->len && ((unsigned char)a->bytes[i] & 0xC0) == 0x80)
      i++;
    if (++seen == n)
      break;
  }
  return i;
}

// air_rune decodes the rune at a byte offset. `wp_fires` walks the whole text
// and this reads one place in it, so the decoding is written out once here and
// used by both.
static uint32_t air_rune(const WAir *a, size_t i) {
  unsigned char c = (unsigned char)a->bytes[i];
  size_t n = rune_width(a, i);
  uint32_t r = c;
  if (n == 2)
    r = c & 0x1F;
  else if (n == 3)
    r = c & 0x0F;
  else if (n == 4)
    r = c & 0x07;
  for (size_t k = 1; k < n; k++)
    r = (r << 6) | ((unsigned char)a->bytes[i + k] & 0x3F);
  return r;
}

// The two things a `[…]` pattern over text needs.
//
// A pattern asks a bounded question — "are there exactly two runes", "is there
// at least one" — and `len` answers an unbounded one by walking the whole text.
// That difference is the whole cost of `[c ..rest]` recursion over a line: with
// a full count each step the walk is quadratic in the length of the text, and
// with a count that stops as soon as it knows it is linear. So the count takes
// a cap and never looks past it.
int64_t w_air_runes_upto(Value text, int64_t cap) {
  WAir *a = air_of(text);
  int64_t n = 0;
  for (size_t i = 0; i < a->len && n < cap; i++)
    if (((unsigned char)a->bytes[i] & 0xC0) != 0x80)
      n++;
  return n;
}

// The rune at a position, unwrapped. `wp_nth` answers a Hold because a program
// may ask for a position that is not there; a pattern has already tested the
// length before it reads, so the Hold would only be opened again.
Value w_air_rune_at(Value text, int64_t n) {
  WAir *a = air_of(text);
  return w_fire(air_rune(a, air_at(a, n)));
}

// take and drop share their source's storage, for a Thread and for text alike:
// an Air holds a pointer and a length, so a slice of one costs nothing.
Value wp_take(Value n, Value xs) {
  if (xs.tag == W_AIR) {
    WAir *a = air_of(xs);
    return w_air(a->bytes, air_at(a, n.earth));
  }
  WThread *t = thr_of(xs);
  size_t k = n.earth < 0 ? 0 : (size_t)n.earth;
  if (k > t->len)
    k = t->len;
  return thr_window(t, 0, k);
}

Value wp_drop(Value n, Value xs) {
  if (xs.tag == W_AIR) {
    WAir *a = air_of(xs);
    size_t at = air_at(a, n.earth);
    return w_air(a->bytes + at, a->len - at);
  }
  WThread *t = thr_of(xs);
  size_t k = n.earth < 0 ? 0 : (size_t)n.earth;
  if (k > t->len)
    k = t->len;
  return thr_window(t, k, t->len - k);
}

// weld puts one Thread on the end of another. `weld ys xs` is xs then ys, so
// `xs | weld ys` reads in the order it produces — and appending one element is
// `weld [x] xs`, prepending is `weld xs [x]`.
//
// It is the verb that was missing: until it existed a Thread could be read
// every way there is and built no way at all, short of rebuilding it from a
// fold.
// thread makes a Thread of a Twine. The signature only admits a pair whose
// halves agree, since a Twine of two different types has no element type to
// give a Thread — but the copy itself does not care how long the Twine is.
Value wp_thread(Value tw) {
  // A Twine of two of a kind read as the Thread it already was. Its elements
  // are inline and may be packed, so they are read one at a time rather than
  // handed over as an array.
  size_t n = w_twine_len(tw);
  Value *out = (Value *)w_alloc(sizeof(Value) * (n ? n : 1));
  for (size_t i = 0; i < n; i++)
    out[i] = w_twine_at(tw, i);
  return w_thread(out, n);
}

// w_around is the remainder a ring index wants: -1 of three is 2, not -1.
//
// That is exactly what `mod` now answers, so this is `w_floormod` with the one
// thing a ring adds — a length of zero has no positions at all, and answering 0
// keeps every caller from having to say so.
static int64_t w_around(int64_t at, int64_t len) {
  if (len <= 0)
    return 0;
  return w_floormod(at, len);
}

// turn shifts a Thread round: what comes off the front goes on the back. A
// negative count turns the other way, and any count works however far past the
// length it is, since the index goes round.
//
// Text turns too, by rune, which is what `Ply` says: the verb never names the
// element type.
Value wp_turn(Value n, Value xs) {
  if (xs.tag == W_AIR) {
    WAir *a = air_of(xs);
    int64_t runes = 0;
    for (size_t i = 0; i < a->len; i++)
      if (((unsigned char)a->bytes[i] & 0xC0) != 0x80)
        runes++;
    if (runes == 0)
      return xs;
    size_t k = (size_t)w_around(n.earth, runes);
    size_t at = air_at(a, (int64_t)k);
    char *out = (char *)w_alloc(a->len ? a->len : 1);
    memcpy(out, a->bytes + at, a->len - at);
    memcpy(out + (a->len - at), a->bytes, at);
    return w_air(out, a->len);
  }
  WThread *t = thr_of(xs);
  if (t->len == 0)
    return xs;
  size_t k = (size_t)w_around(n.earth, (int64_t)t->len);
  Value *out = (Value *)w_alloc(sizeof(Value) * t->len);
  Value *elems = thr_boxed(t);
  memcpy(out, elems + k, sizeof(Value) * (t->len - k));
  memcpy(out + (t->len - k), elems, sizeof(Value) * k);
  return w_thread(out, t->len);
}

// wrap is `nth` on a ring. Only an empty Thread has nothing to answer with.
Value wp_wrap(Value at, Value xs) {
  WThread *t = thr_of(xs);
  if (t->len == 0)
    return w_stilled();
  return w_held(thr_at(t, w_around(at.earth, (int64_t)t->len)));
}

Value wp_weld(Value extra, Value xs) {
  // Text welds too: the verb never names the element type, which is what lets
  // it carry the Ply Talent alongside `take`, `drop`, `sever` and `unwind`.
  if (xs.tag == W_AIR || extra.tag == W_AIR) {
    WAir *a = air_of(xs), *b = air_of(extra);
    size_t n = a->len + b->len;
    char *out = (char *)w_alloc(n ? n : 1);
    memcpy(out, a->bytes, a->len);
    memcpy(out + a->len, b->bytes, b->len);
    return w_air(out, n);
  }
  WThread *e = thr_of(extra), *x = thr_of(xs);
  size_t n = x->len + e->len;
  Value *out = (Value *)w_alloc(sizeof(Value) * (n ? n : 1));
  memcpy(out, thr_boxed(x), sizeof(Value) * x->len);
  memcpy(out + x->len, thr_boxed(e), sizeof(Value) * e->len);
  return w_thread(out, n);
}

// tuck puts an element in at a position and pluck takes one out, which are the
// two operations on a Thread that change its length at a place. `mend` and
// `twist` already write *at* a position, so these belong beside them; without
// them it is `sever` and `weld` by hand, which reads like plumbing rather than
// like the thing it does.
//
// Both follow `mend`'s rule for an index nothing is at: leave the Thread alone.
// `tuck` accepts one past the end, because inserting *after* the last element
// is the useful half of appending and refusing it would be a surprise.
Value wp_tuck(Value at, Value v, Value xs) {
  WThread *x = thr_of(xs);
  if (at.earth < 0 || (size_t)at.earth > x->len)
    return xs;
  size_t k = (size_t)at.earth;
  Value *out = (Value *)w_alloc(sizeof(Value) * (x->len + 1));
  Value *elems = thr_boxed(x);
  memcpy(out, elems, sizeof(Value) * k);
  out[k] = v;
  memcpy(out + k + 1, elems + k, sizeof(Value) * (x->len - k));
  return w_thread(out, x->len + 1);
}

Value wp_pluck(Value at, Value xs) {
  WThread *x = thr_of(xs);
  if (at.earth < 0 || (size_t)at.earth >= x->len)
    return xs;
  size_t k = (size_t)at.earth;
  Value *out = (Value *)w_alloc(sizeof(Value) * (x->len > 1 ? x->len - 1 : 1));
  Value *elems = thr_boxed(x);
  memcpy(out, elems, sizeof(Value) * k);
  memcpy(out + k, elems + k + 1, sizeof(Value) * (x->len - k - 1));
  return w_thread(out, x->len - 1);
}

// isuniq asks what `dupe` answers without the answer: does anything in here
// occur twice. It joins `isdigit` and its neighbours in spelling — a question
// about one value rather than a transformation of it.
Value wp_isuniq(Value xs) {
  WThread *t = thr_of(xs);
  Value seen = w_web_empty();
  seen.obj->rc = W_OWNED;
  for (size_t i = 0; i < t->len; i++) {
    Value x = thr_at(t, i);
    if (w_web_has(seen, x))
      return W_SHADOW;
    seen = w_web_put_owned(seen, x, W_LIGHT);
  }
  return W_LIGHT;
}

// mend replaces one element. An index nothing is at leaves the Thread alone,
// the way `place` does for a grid: a position that is not there is a question
// about the input, not a failure worth a Hold.
Value wp_mend(Value at, Value v, Value xs) {
  WThread *x = thr_of(xs);
  if (at.earth < 0 || (size_t)at.earth >= x->len)
    return xs;
  Value *out = (Value *)w_alloc(sizeof(Value) * (x->len ? x->len : 1));
  memcpy(out, thr_boxed(x), sizeof(Value) * x->len);
  out[at.earth] = v;
  return w_thread(out, x->len);
}

// sever cuts a Thread in two at a position, which is `take` and `drop` in one
// pass and one reading. Both halves share the original's storage.
// wp_mend_owned is `mend` for a Thread the compiler has proved is not shared,
// on exactly the terms wp_place_owned has: the first update in a loop copies and
// marks the copy owned, and every later one writes through.
//
// A Thread is the one ownable whose storage can be shared without a second
// Thread object — `take`, `drop`, `sever`, `strands` and the Thread patterns
// all hand back a window on the same buffer. That is why none of them may name
// an owned parameter; see the readOnly list in internal/codegen/inplace.go.
// The copy this makes has a buffer of its own, so the invariant holds from
// there on.
Value wp_mend_owned(Value at, Value v, Value xs) {
  WThread *t = thr_of(xs);
  if (at.earth < 0 || (size_t)at.earth >= t->len)
    return xs;
  if (t->obj.rc == W_OWNED) {
    thr_put(t, at.earth, v);
    return xs;
  }
  Value copy = wp_mend(at, v, xs);
  copy.obj->rc = W_OWNED;
  return copy;
}

// wind is mend that goes round, the way wrap is nth that goes round: the
// position wraps rather than falling off, so `wind (neg 1)` replaces the last
// strand. Only an empty Thread has nowhere to put anything, and it comes back
// as it was — which is what mend does for a position that is not there.
Value wp_wind(Value at, Value v, Value xs) {
  WThread *x = thr_of(xs);
  if (x->len == 0)
    return xs;
  size_t k = (size_t)w_around(at.earth, (int64_t)x->len);
  Value *out = (Value *)w_alloc(sizeof(Value) * x->len);
  memcpy(out, thr_boxed(x), sizeof(Value) * x->len);
  out[k] = v;
  return w_thread(out, x->len);
}

Value wp_wind_owned(Value at, Value v, Value xs) {
  WThread *t = thr_of(xs);
  if (t->len == 0)
    return xs;
  if (t->obj.rc == W_OWNED) {
    thr_put(t, w_around(at.earth, (int64_t)t->len), v);
    return xs;
  }
  Value copy = wp_wind(at, v, xs);
  copy.obj->rc = W_OWNED;
  return copy;
}

Value wp_sever(Value n, Value xs) {
  if (xs.tag == W_AIR) {
    Value pair[2] = {wp_take(n, xs), wp_drop(n, xs)};
    return w_twine_copy(pair, 2);
  }
  WThread *x = thr_of(xs);
  size_t k = n.earth < 0 ? 0 : (size_t)n.earth;
  if (k > x->len)
    k = x->len;
  Value pair[2];
  pair[0] = thr_window(x, 0, k);
  pair[1] = thr_window(x, k, x->len - k);
  return w_twine_copy(pair, 2);
}

// strands breaks a Thread into runs of adjacent equals, which is what
// counting repeats or reading a run-length encoding wants. The runs share the
// original's storage, so this costs one Thread per run and no copying.
Value wp_strands(Value key, Value xs) {
  WThread *x = thr_of(xs);
  Buf out = {0};
  size_t i = 0;
  while (i < x->len) {
    Value k = call1(key, thr_at(x, i));
    size_t start = i;
    i++;
    while (i < x->len && w_equal(call1(key, thr_at(x, i)), k))
      i++;
    buf_push(&out, thr_window(x, start, i - start));
  }
  return buf_thread(&out);
}

// plait takes from each Thread in turn and stops with the shorter. It is `bond`
// flattened — `plait as bs` is `bond as bs` with the Twines taken off — and it
// takes its arguments in the same order for that reason, so the first Thread
// leads in both.
Value wp_plait(Value as, Value bs) {
  WThread *a = thr_of(as), *b = thr_of(bs);
  size_t n = a->len < b->len ? a->len : b->len;
  PBuf out = {0};
  pbuf_reserve(&out, 2 * n);
  for (size_t i = 0; i < n; i++) {
    pbuf_push(&out, thr_at(a, i));
    pbuf_push(&out, thr_at(b, i));
  }
  return pbuf_thread(&out);
}

Value wp_bond(Value as, Value bs) {
  as = elements(as);
  bs = elements(bs);
  WThread *x = thr_of(as), *y = thr_of(bs);
  size_t n = x->len < y->len ? x->len : y->len;
  Value *out = (Value *)w_alloc(sizeof(Value) * (n ? n : 1));
  for (size_t i = 0; i < n; i++) {
        Value pair0 = thr_at(x, i), pair1 = thr_at(y, i);
    out[i] = w_twine2(pair0, pair1);
  }
  return w_thread(out, n);
}

// ------------------------------------------------------------------ sorting
//
// A sort of Weave's own rather than libc's qsort, for three reasons.
//
// qsort compares through a function pointer, so every comparison is an indirect
// call that cannot be inlined and that the branch predictor learns nothing
// from; it moves elements through a generic byte-wise path; and it is not
// required to be stable. The third is the one that decides it: ordering by a
// derived key has to keep equal keys in the order they were given, or a program
// that sorts and then walks gets a different answer on a different libc.
// Advent of Code 2025 day 8 orders half a million edges by distance, and there
// are a great many ties.
//
// So: a bottom-up merge sort. Stable by construction — the merge takes from the
// left run whenever the right is not strictly smaller — with no recursion and
// one scratch buffer, ping-ponged so that no pass copies back.

// W_MERGE_SORT writes that sort out for one element type and one comparison.
// Three are wanted — over values, over key/item pairs, and over pairs whose key
// is an unboxed integer — and the merge is the same in all three, so writing it
// three times to avoid a macro would be the worse trade.
//
// `before(x, y)` must be *strictly* before: it is what makes the sort stable.
#define W_MERGE_SORT(name, type, before)                                       \
  static void name(type *a, type *tmp, size_t n) {                             \
    type *src = a, *dst = tmp;                                                 \
    for (size_t width = 1; width < n; width *= 2) {                            \
      for (size_t i = 0; i < n; i += 2 * width) {                              \
        size_t mid = i + width < n ? i + width : n;                            \
        size_t end = i + 2 * width < n ? i + 2 * width : n;                    \
        size_t l = i, r = mid, k = i;                                          \
        while (l < mid && r < end)                                             \
          dst[k++] = before(src[r], src[l]) ? src[r++] : src[l++];             \
        while (l < mid)                                                        \
          dst[k++] = src[l++];                                                 \
        while (r < end)                                                        \
          dst[k++] = src[r++];                                                 \
      }                                                                        \
      type *swap = src;                                                        \
      src = dst;                                                               \
      dst = swap;                                                              \
    }                                                                          \
    if (src != a)                                                              \
      memcpy(a, src, sizeof(type) * n);                                        \
  }

#define W_VALUE_BEFORE(x, y) (w_compare(x, y) < 0)
W_MERGE_SORT(sort_values, Value, W_VALUE_BEFORE)

// An Earth key is sorted by its digits rather than by comparing at all.
//
// A merge sort of half a million elements is nineteen passes over the array,
// and every comparison in them is a branch nothing can predict. A least
// significant digit radix sort is one pass per byte that actually varies —
// three, for the squared distances Advent of Code 2025 day 8 orders — with no
// branch in the inner loop and a counting pass that is stable by construction.
//
// w_rank turns a signed key into the unsigned one whose bit order matches:
// flipping the sign bit puts the negatives, in order, below the positives.
static inline uint64_t w_rank(int64_t x) {
  return (uint64_t)x ^ ((uint64_t)1 << 63);
}

// Below this the counting arrays cost more than the comparisons they save.
#define W_RADIX_MIN 256

// W_RADIX_SORT writes that sort out for one element type and one way of
// reading its key, the same way W_MERGE_SORT does for a comparison.
#define W_RADIX_SORT(name, type, rank)                                         \
  static void name(type *a, type *tmp, size_t n) {                             \
    uint64_t ones = 0, zeros = ~(uint64_t)0;                                   \
    for (size_t i = 0; i < n; i++) {                                           \
      uint64_t k = rank(a[i]);                                                 \
      ones |= k;                                                               \
      zeros &= k;                                                              \
    }                                                                          \
    uint64_t vary = ones ^ zeros;                                              \
    type *src = a, *dst = tmp;                                                 \
    for (int byte = 0; byte < 8; byte++) {                                     \
      if (((vary >> (byte * 8)) & 0xFF) == 0)                                  \
        continue;                                                              \
      size_t count[256];                                                       \
      memset(count, 0, sizeof count);                                          \
      for (size_t i = 0; i < n; i++)                                           \
        count[(rank(src[i]) >> (byte * 8)) & 0xFF]++;                          \
      size_t at = 0;                                                           \
      for (int d = 0; d < 256; d++) {                                          \
        size_t c = count[d];                                                   \
        count[d] = at;                                                         \
        at += c;                                                               \
      }                                                                        \
      for (size_t i = 0; i < n; i++)                                           \
        dst[count[(rank(src[i]) >> (byte * 8)) & 0xFF]++] = src[i];            \
      type *swap = src;                                                        \
      src = dst;                                                               \
      dst = swap;                                                              \
    }                                                                          \
    if (src != a)                                                              \
      memcpy(a, src, sizeof(type) * n);                                        \
  }

#define W_VALUE_RANK(x) w_rank((x).earth)
W_RADIX_SORT(radix_values, Value, W_VALUE_RANK)

// The Earths are worth a sort of their own. `w_compare` is a switch on the tag
// followed by a call; when every element is an Earth the whole comparison is
// one signed load and a branch, and the tag check is one pass over the array
// rather than one per comparison.
#define W_EARTH_BEFORE(x, y) ((x).earth < (y).earth)
W_MERGE_SORT(sort_earths, Value, W_EARTH_BEFORE)

// The same two sorts again over bare payloads, for a Thread that is already
// packed. Nothing here compares a tag or reads one: an `int64_t` is the whole
// element, so the merge moves eight bytes where the Value version moves
// sixteen and the radix pass touches half as much memory.
//
// Only W_EARTH takes this path. The layout is written for any Power that lives
// in the Value itself, but ordering payloads as signed integers is only the
// same as ordering the elements when the element *is* a signed integer.
#define W_RAW_BEFORE(x, y) ((x) < (y))
W_MERGE_SORT(sort_raw, int64_t, W_RAW_BEFORE)
#define W_RAW_RANK(x) w_rank(x)
W_RADIX_SORT(radix_raw, int64_t, W_RAW_RANK)

static void sort_raw_in_place(int64_t *out, size_t n) {
  if (n < 2)
    return;
  int64_t *tmp = (int64_t *)w_alloc(sizeof(int64_t) * n);
  if (n >= W_RADIX_MIN)
    radix_raw(out, tmp, n);
  else
    sort_raw(out, tmp, n);
  w_free(tmp, sizeof(int64_t) * n);
}

static bool all_earths(const Value *xs, size_t n) {
  for (size_t i = 0; i < n; i++)
    if (xs[i].tag != W_EARTH)
      return false;
  return true;
}

// sort_in_place orders a buffer the caller owns, taking the Earth path when it
// can. The scratch buffer is given back before returning.
static void sort_in_place(Value *out, size_t n) {
  if (n < 2)
    return;
  Value *tmp = (Value *)w_alloc(sizeof(Value) * n);
  if (!all_earths(out, n))
    sort_values(out, tmp, n);
  else if (n >= W_RADIX_MIN)
    radix_values(out, tmp, n);
  else
    sort_earths(out, tmp, n);
  w_free(tmp, sizeof(Value) * n);
}

Value wp_sort(Value xs) {
  WThread *t = thr_of(xs);
  size_t n = t->len;
  // A packed Thread of Earths sorts as payloads and stays packed. `sort` is the
  // most-written line in Advent of Code that used to unpack, and unpacking to
  // sort costs twice: the widening itself, and then a sort moving sixteen bytes
  // an element instead of eight.
  if (thr_is_packed(t) && thr_tag(t) == W_EARTH) {
    size_t keep = n ? n : 1;
    int64_t *raw = (int64_t *)w_alloc(sizeof(int64_t) * keep);
    memcpy(raw, t->raw, sizeof(int64_t) * n);
    sort_raw_in_place(raw, n);
    return w_thread_packed(raw, n, W_EARTH);
  }
  Value *out = (Value *)w_alloc(sizeof(Value) * (n ? n : 1));
  memcpy(out, thr_boxed(t), sizeof(Value) * n);
  sort_in_place(out, n);
  return w_thread(out, n);
}

Value wp_all(Value p, Value xs) {
  WThread *t = thr_of(xs);
  for (size_t i = 0; i < t->len; i++)
    if (!call1(p, thr_at(t, i)).spirit)
      return W_SHADOW;
  return W_LIGHT;
}

Value wp_any(Value p, Value xs) {
  WThread *t = thr_of(xs);
  for (size_t i = 0; i < t->len; i++)
    if (call1(p, thr_at(t, i)).spirit)
      return W_LIGHT;
  return W_SHADOW;
}

// first, last and nth answer with an *element*, and text holds Fires. What that
// costs the type system is a constraint of its own — see settleStrands in
// internal/check — and what it costs here is a branch.
Value wp_first(Value xs) {
  if (xs.tag == W_AIR) {
    WAir *a = air_of(xs);
    return a->len ? w_held(w_fire(air_rune(a, 0))) : w_stilled();
  }
  WThread *t = thr_of(xs);
  return t->len ? w_held(thr_at(t, 0)) : w_stilled();
}

Value wp_last(Value xs) {
  if (xs.tag == W_AIR) {
    WAir *a = air_of(xs);
    if (a->len == 0)
      return w_stilled();
    // Back up over the continuation bytes to the start of the last rune.
    size_t i = a->len - 1;
    while (i > 0 && ((unsigned char)a->bytes[i] & 0xC0) == 0x80)
      i--;
    return w_held(w_fire(air_rune(a, i)));
  }
  WThread *t = thr_of(xs);
  return t->len ? w_held(thr_at(t, t->len - 1)) : w_stilled();
}

Value wp_unwind(Value xs) {
  if (xs.tag == W_AIR) {
    // Runes, back to front: the bytes of a character stay in their own order.
    WAir *a = air_of(xs);
    char *out = (char *)w_alloc(a->len ? a->len : 1);
    size_t at = a->len;
    size_t i = 0;
    while (i < a->len) {
      size_t start = i;
      i++;
      while (i < a->len && ((unsigned char)a->bytes[i] & 0xC0) == 0x80)
        i++;
      at -= i - start;
      memcpy(out + at, a->bytes + start, i - start);
    }
    return w_air(out, a->len);
  }
  WThread *t = thr_of(xs);
  size_t n = t->len;
  // A packed Thread reversed is a packed Thread. Going through Values here
  // would undo the producer's work on the way past, which on a program that
  // reverses what it has just built is most of what packing saved.
  if (t->elems == NULL) {
    int64_t *raw = (int64_t *)w_alloc(sizeof(int64_t) * (n ? n : 1));
    for (size_t i = 0; i < n; i++)
      raw[i] = t->raw[n - 1 - i];
    return w_thread_packed(raw, n, t->obj.kind & W_THR_TAG);
  }
  Value *out = (Value *)w_alloc(sizeof(Value) * (n ? n : 1));
  for (size_t i = 0; i < n; i++)
    out[i] = thr_at(t, n - 1 - i);
  return w_thread(out, n);
}

Value wp_unravel(Value xss) {
  WThread *outer = thr_of(xss);
  PBuf b = {0};
  // The total is known before a single element is read: one pass over the
  // inner headers, which is the cheapest thing in this function.
  size_t total = 0;
  for (size_t i = 0; i < outer->len; i++)
    total += thr_of(thr_at(outer, i))->len;
  pbuf_reserve(&b, total);
  for (size_t i = 0; i < outer->len; i++) {
    WThread *inner = thr_of(thr_at(outer, i));
    for (size_t j = 0; j < inner->len; j++)
      pbuf_push(&b, thr_at(inner, j));
  }
  return pbuf_thread(&b);
}

// uniq keeps the first of every value and drops the rest, in the order they
// first appeared. What has been seen goes in a set rather than being scanned:
// the straight comparison against everything kept is quadratic, which nobody
// notices on a hand-written Thread and which costs forty seconds on the eighty
// thousand candidates of Advent of Code 2025 day 2. `Eq` is all the type asks
// for, and it is all a Circle key asks for too.
Value wp_uniq(Value xs) {
  WThread *t = thr_of(xs);
  PBuf b = {0};
  Value seen = w_circle_empty();
  for (size_t i = 0; i < t->len; i++) {
    if (w_web_has(seen, thr_at(t, i)))
      continue;
    seen = w_web_put_owned(seen, thr_at(t, i), W_LIGHT);
    pbuf_push(&b, thr_at(t, i));
  }
  return pbuf_thread(&b);
}

// index says where each value sits, which is the Web a program builds the
// moment it has a Thread it means to look things up in. The first position
// wins, so it agrees with `uniq` about which of a repeated value is the one.
Value wp_index(Value xs) {
  xs = elements(xs);
  WThread *t = thr_of(xs);
  Value w = w_web_empty();
  w.obj->rc = W_OWNED;
  for (size_t i = 0; i < t->len; i++)
    if (!w_web_has(w, thr_at(t, i)))
      w = w_web_put_owned(w, thr_at(t, i), w_earth((int64_t)i));
  return w_disown(w);
}

// squeeze turns a sparse axis into a dense one: the sorted distinct values, and
// after each one that has a gap after it, a single stand-in for the whole run.
//
// It is what makes a plane too large to draw drawable. Nothing changes between
// one coordinate and the next, so a run of ten thousand columns behaves exactly
// as one column does, and five hundred coordinates become an axis of about a
// thousand lines.
//
// The stand-in is one past the value it follows, so it is a value the input
// cannot have held — there would have been no gap if it had. That is what lets
// `index` serve both: a real coordinate looks up its own line, and no stand-in
// can collide with one.
Value wp_squeeze(Value vs) {
  Value sorted = wp_uniq(wp_sort(vs));
  WThread *s = thr_of(sorted);
  Buf out = {0};
  for (size_t i = 0; i < s->len; i++) {
    int64_t v = thr_at(s, i).earth;
    buf_push(&out, w_earth(v));
    if (i + 1 < s->len && thr_at(s, i + 1).earth > v + 1)
      buf_push(&out, w_earth(v + 1));
  }
  return buf_thread(&out);
}

// ------------------------------------------------------------------ pattern

Value wp_pattern(Value text) {
  Value rows = wp_lines(text);
  size_t nrows = w_thread_len(rows), ncols = 0;
  for (size_t r = 0; r < nrows; r++) {
    size_t n = w_thread_len(wp_fires(w_thread_at(rows, r)));
    if (n > ncols)
      ncols = n;
  }
  Value *cells = (Value *)w_alloc(sizeof(Value) * (nrows * ncols ? nrows * ncols : 1));
  for (size_t r = 0; r < nrows; r++) {
    Value line = wp_fires(w_thread_at(rows, r));
    size_t n = w_thread_len(line);
    for (size_t c = 0; c < ncols; c++)
      cells[r * ncols + c] = c < n ? w_thread_at(line, c) : w_fire(' ');
  }
  WPattern *p = (WPattern *)w_alloc(sizeof(WPattern));
  p->obj.rc = W_SHARED;
  p->obj.kind = W_PATTERN;
  p->rows = nrows;
  p->cols = ncols;
  p->cells = cells;
  Value v;
  v.tag = W_PATTERN;
  v.obj = &p->obj;
  return v;
}

// weft builds a Pattern out of rows of anything, which is the only way to get
// a grid whose cells are not single characters: `Source | lines | bend earths
// | weft` is a grid of Earths. Short rows are padded with the fill value so
// the result stays rectangular.
Value wp_weft(Value fill, Value rows) {
  WThread *outer = thr_of(rows);
  size_t nrows = outer->len, ncols = 0;
  for (size_t r = 0; r < nrows; r++) {
    size_t n = w_thread_len(thr_at(outer, r));
    if (n > ncols)
      ncols = n;
  }
  Value *cells = (Value *)w_alloc(sizeof(Value) * (nrows * ncols ? nrows * ncols : 1));
  for (size_t r = 0; r < nrows; r++) {
    WThread *row = thr_of(thr_at(outer, r));
    for (size_t c = 0; c < ncols; c++)
      cells[r * ncols + c] = c < row->len ? thr_at(row, c) : fill;
  }
  WPattern *p = (WPattern *)w_alloc(sizeof(WPattern));
  p->obj.rc = W_SHARED;
  p->obj.kind = W_PATTERN;
  p->rows = nrows;
  p->cols = ncols;
  p->cells = cells;
  Value v;
  v.tag = W_PATTERN;
  v.obj = &p->obj;
  return v;
}

static WPattern *pat_of(Value v) { return (WPattern *)v.obj; }

static Value pattern_of(size_t rows, size_t cols, Value *cells) {
  WPattern *p = (WPattern *)w_alloc(sizeof(WPattern));
  p->obj.rc = W_SHARED;
  p->obj.kind = W_PATTERN;
  p->rows = rows;
  p->cols = cols;
  p->cells = cells;
  Value v;
  v.tag = W_PATTERN;
  v.obj = &p->obj;
  return v;
}

// warp is the grid constructor `weft` is not. `weft` weaves rows you already
// have; `warp` is given the shape and a function from a knot to what belongs
// there, which is how a board is laid out before anything is on it. Written by
// hand it is a `span` inside a `span` inside a `weft`, and the fill value the
// `weft` then needs is one nothing will ever use.
Value wp_warp(Value f, Value rows, Value cols) {
  int64_t r = rows.earth, c = cols.earth;
  if (r <= 0 || c <= 0)
    return pattern_of(0, 0, (Value *)w_alloc(sizeof(Value)));
  size_t nr = (size_t)r, nc = (size_t)c;
  Value *cells = (Value *)w_alloc(sizeof(Value) * nr * nc);
  for (size_t i = 0; i < nr; i++)
    for (size_t j = 0; j < nc; j++) {
      Value k = w_knot_make((int64_t)i, (int64_t)j);
      cells[i * nc + j] = w_call(f, &k, 1);
    }
  return pattern_of(nr, nc, cells);
}


// spin turns a Pattern a quarter turn clockwise, mirror reflects it left to right.
// Between them, and with repetition, they reach all eight orientations — which
// is what a jigsaw day needs and what nobody wants to write by hand twice.
Value wp_spin(Value g) {
  WPattern *p = pat_of(g);
  size_t rows = p->rows, cols = p->cols;
  Value *cells = (Value *)w_alloc(sizeof(Value) * (rows * cols ? rows * cols : 1));
  for (size_t r = 0; r < rows; r++)
    for (size_t c = 0; c < cols; c++)
      // The top-left cell becomes the top-right one.
      cells[c * rows + (rows - 1 - r)] = p->cells[r * cols + c];
  return pattern_of(cols, rows, cells);
}

Value wp_mirror(Value g) {
  WPattern *p = pat_of(g);
  size_t rows = p->rows, cols = p->cols;
  Value *cells = (Value *)w_alloc(sizeof(Value) * (rows * cols ? rows * cols : 1));
  for (size_t r = 0; r < rows; r++)
    for (size_t c = 0; c < cols; c++)
      cells[r * cols + (cols - 1 - c)] = p->cells[r * cols + c];
  return pattern_of(rows, cols, cells);
}

// pattern_of builds a grid from cells the caller has already allocated.

// cellwise maps over every square of a grid, keeping its shape. Without it a
// grid transformation is `cells | bend f` and then a rebuild, which loses the
// shape and is the one thing `grid` cannot give back.
Value wp_cellwise(Value f, Value g) {
  WPattern *p = pat_of(g);
  size_t n = p->rows * p->cols;
  Value *out = (Value *)w_alloc(sizeof(Value) * (n ? n : 1));
  for (size_t i = 0; i < n; i++)
    out[i] = call1(f, p->cells[i]);
  return pattern_of(p->rows, p->cols, out);
}

// tallies is the running total over a grid: each cell replaced by the sum of
// the rectangle from the top left corner to it, both ends included.
//
// It is what makes "how much is inside this box" one subtraction instead of a
// walk, for as many boxes as are asked. Advent of Code 2025 day 9 asks it a
// hundred thousand times over a grid a thousand a side; written out by hand it
// is a `priors` along each row and another down the rows, plus a four-corner
// query at every use, and every one of the off-by-ones is in the padding that
// the corners need. `tallied` below owns those, so nothing has to be padded.
Value wp_tallies(Value g) {
  WPattern *p = pat_of(g);
  size_t rows = p->rows, cols = p->cols, n = rows * cols;
  Value *out = (Value *)w_alloc(sizeof(Value) * (n ? n : 1));
  for (size_t r = 0; r < rows; r++) {
    for (size_t c = 0; c < cols; c++) {
      Value acc = p->cells[r * cols + c];
      if (c)
        acc = wp_add(acc, out[r * cols + c - 1]);
      if (r)
        acc = wp_add(acc, out[(r - 1) * cols + c]);
      if (r && c)
        acc = wp_sub(acc, out[(r - 1) * cols + c - 1]);
      out[r * cols + c] = acc;
    }
  }
  return pattern_of(rows, cols, out);
}

// tallied reads a rectangle back out of a grid `tallies` made: the total over
// the inclusive box between two knots, in whichever order they are given, and
// clipped to the grid.
//
// The four corners are the whole reason this is a verb. Three of them sit one
// row or one column *before* the box, which is where the hand-written version
// needs a border of zeroes, and getting the sign of the fourth wrong gives an
// answer that is plausible everywhere except at the edges.
Value wp_tallied(Value g, Value a, Value b) {
  WPattern *p = pat_of(g);
  if (p->rows == 0 || p->cols == 0)
    return w_earth(0);

  int64_t r1 = a.knot.row, r2 = b.knot.row;
  int64_t c1 = a.knot.col, c2 = b.knot.col;
  if (r1 > r2) {
    int64_t t = r1;
    r1 = r2;
    r2 = t;
  }
  if (c1 > c2) {
    int64_t t = c1;
    c1 = c2;
    c2 = t;
  }
  if (r1 < 0)
    r1 = 0;
  if (c1 < 0)
    c1 = 0;
  if (r2 >= (int64_t)p->rows)
    r2 = (int64_t)p->rows - 1;
  if (c2 >= (int64_t)p->cols)
    c2 = (int64_t)p->cols - 1;
  if (r1 > r2 || c1 > c2)
    return w_earth(0); // the box lies wholly off the grid

  Value total = p->cells[(size_t)r2 * p->cols + (size_t)c2];
  if (r1 > 0)
    total = wp_sub(total, p->cells[(size_t)(r1 - 1) * p->cols + (size_t)c2]);
  if (c1 > 0)
    total = wp_sub(total, p->cells[(size_t)r2 * p->cols + (size_t)(c1 - 1)]);
  if (r1 > 0 && c1 > 0)
    total = wp_add(total, p->cells[(size_t)(r1 - 1) * p->cols + (size_t)(c1 - 1)]);
  return total;
}

// ------------------------------------------------------------ linear systems
//
// solve reads a Pattern of Earths as an augmented matrix — one row per
// equation, the last column the right-hand side — and answers with the integer
// solutions.
//
// It exists because forty lines of one Advent of Code program were this and
// nothing else, and because the same forty lines turn up every year. What made
// it a design question rather than a function is the null space: a system with
// more unknowns than it pins down has infinitely many answers, and each puzzle
// uses that differently. So the answer is a Weaving, and which side it comes
// back on is the question "was this pinned down":
//
//   Woven x                  one solution, and it is whole numbers
//   Gentled (point, basis)   more than one, over the rationals
//
// The Gentled side carries a point as well as the directions, because the
// answer is point + span(basis) and the directions alone cannot rebuild it. An
// *empty* point means no whole-number answer was found: either the equations
// contradict each other, or the one solution they have is fractional, or — with
// a basis beside it — the solution set is real but does not pass through the
// place where every free unknown is zero.
//
// The arithmetic is integer throughout: rows are combined by the multipliers
// their gcd leaves behind and divided by their content afterwards, which is
// what keeps the entries from growing the way plain elimination makes them.
// Anything that would leave an Earth stops the program rather than wrapping.

// A row operation, guarded. Elimination is where these numbers grow, and an
// answer computed out of a wrapped multiply looks exactly like a right one.
static int64_t solve_mul(int64_t a, int64_t b) {
  int64_t r;
  if (__builtin_mul_overflow(a, b, &r))
    w_fail("`solve` overflowed: these equations need numbers larger than an Earth");
  return r;
}

static int64_t solve_sub(int64_t a, int64_t b) {
  int64_t r;
  if (__builtin_sub_overflow(a, b, &r))
    w_fail("`solve` overflowed: these equations need numbers larger than an Earth");
  return r;
}

static int64_t solve_gcd(int64_t a, int64_t b) {
  if (a < 0)
    a = -a;
  if (b < 0)
    b = -b;
  while (b) {
    int64_t t = a % b;
    a = b;
    b = t;
  }
  return a;
}

// solve_reduce divides a row by the gcd of its entries, which is the whole
// reason integer elimination stays inside an Earth. Without it the entries
// multiply up every turn and a five-by-five system overflows.
static void solve_reduce(int64_t *row, size_t n) {
  int64_t g = 0;
  for (size_t i = 0; i < n; i++)
    g = solve_gcd(g, row[i]);
  if (g <= 1)
    return;
  for (size_t i = 0; i < n; i++)
    row[i] /= g;
}

// solve_done hands the working copy back. A puzzle that solves one system per
// line of its input calls this often enough for the free lists to matter.
static void solve_done(int64_t *a, size_t *pivotRow, size_t m, size_t w, size_t n) {
  w_free(a, sizeof(int64_t) * (m * w ? m * w : 1));
  w_free(pivotRow, sizeof(size_t) * (n ? n : 1));
}

Value wp_solve(Value grid) {
  WPattern *p = pat_of(grid);
  size_t m = p->rows, w = p->cols;
  if (w == 0)
    w_fail("`solve` needs a column for the right-hand side");
  size_t n = w - 1; // unknowns

  int64_t *a = (int64_t *)w_alloc(sizeof(int64_t) * (m * w ? m * w : 1));
  for (size_t i = 0; i < m * w; i++)
    a[i] = p->cells[i].earth;

  // Which row pins down which unknown, and which unknowns nothing pins down.
  size_t *pivotRow = (size_t *)w_alloc(sizeof(size_t) * (n ? n : 1));
  for (size_t c = 0; c < n; c++)
    pivotRow[c] = m; // m means "free"

  size_t rank = 0;
  for (size_t c = 0; c < n && rank < m; c++) {
    size_t piv = m;
    for (size_t r = rank; r < m; r++)
      if (a[r * w + c] != 0) {
        piv = r;
        break;
      }
    if (piv == m)
      continue; // nothing here pins this unknown down
    if (piv != rank)
      for (size_t k = 0; k < w; k++) {
        int64_t t = a[rank * w + k];
        a[rank * w + k] = a[piv * w + k];
        a[piv * w + k] = t;
      }
    // Every other row, not just the ones below: clearing the column both ways
    // is what leaves each pivot row saying one thing about one unknown, which
    // is what the point and the directions are both read out of.
    for (size_t r = 0; r < m; r++) {
      if (r == rank || a[r * w + c] == 0)
        continue;
      int64_t g = solve_gcd(a[rank * w + c], a[r * w + c]);
      int64_t keep = a[rank * w + c] / g, drop = a[r * w + c] / g;
      for (size_t k = 0; k < w; k++)
        a[r * w + k] =
            solve_sub(solve_mul(keep, a[r * w + k]), solve_mul(drop, a[rank * w + k]));
      solve_reduce(&a[r * w], w);
    }
    pivotRow[c] = rank;
    rank++;
  }

  // A row saying `0 = c` is two equations that cannot both hold.
  bool consistent = true;
  for (size_t r = 0; r < m && consistent; r++) {
    bool allZero = true;
    for (size_t c = 0; c < n && allZero; c++)
      allZero = a[r * w + c] == 0;
    if (allZero && a[r * w + n] != 0)
      consistent = false;
  }

  // Which unknowns nothing pinned down, by column. The directions below come
  // out one per entry here and in the same order, so the two can be bonded to
  // say which unknown each direction moves.
  EBuf freeCols = {0};
  for (size_t c = 0; c < n; c++)
    if (pivotRow[c] == m)
      ebuf_push(&freeCols, (int64_t)c);
  size_t free = freeCols.len;

  // The point where every free unknown is zero. Each pivot row is now
  // `k * x = rhs` in its own unknown alone, so the answer is whole exactly
  // when it divides.
  EBuf point = {0};
  bool whole = consistent;
  for (size_t c = 0; c < n && whole; c++) {
    if (pivotRow[c] == m) {
      ebuf_push(&point, 0);
      continue;
    }
    size_t r = pivotRow[c];
    int64_t k = a[r * w + c], rhs = a[r * w + n];
    if (rhs % k != 0) {
      whole = false;
      break;
    }
    ebuf_push(&point, rhs / k);
  }
  Value pointT = whole ? ebuf_thread(&point, W_EARTH) : w_thread_empty();
  if (!whole && point.cap)
    w_free(point.items, sizeof(int64_t) * point.cap);

  // The working copy is dead from here: everything answered with has been
  // built out of it and none of it points back in.
  if (consistent && free == 0 && whole) {
    solve_done(a, pivotRow, m, w, n);
    Value one = pointT;
    return w_data("Woven", 0, &one, 1);
  }
  if (!consistent || free == 0) {
    // Equations that contradict each other have no solutions to point at, and
    // one fractional solution has no whole ones. Both say so the same way: no
    // point, no unknowns left loose, and no directions to move along from it.
    solve_done(a, pivotRow, m, w, n);
    if (freeCols.cap)
      w_free(freeCols.items, sizeof(int64_t) * freeCols.cap);
    Value triple[3] = {w_thread_empty(), w_thread_empty(), w_thread_empty()};
    Value none = w_twine_copy(triple, 3);
    return w_data("Gentled", 1, &none, 1);
  }

  // One direction per unknown nothing pinned down: set that one to a step big
  // enough to leave the others whole, and read the rest off the pivot rows.
  Buf dirs = {0};
  for (size_t f = 0; f < n; f++) {
    if (pivotRow[f] != m)
      continue;
    // The step is the least one that clears every pivot's denominator.
    int64_t step = 1;
    for (size_t c = 0; c < n; c++) {
      if (pivotRow[c] == m)
        continue;
      size_t r = pivotRow[c];
      if (a[r * w + f] == 0)
        continue;
      int64_t k = a[r * w + c];
      if (k < 0)
        k = -k;
      step = solve_mul(step / solve_gcd(step, k), k);
    }
    EBuf v = {0};
    for (size_t c = 0; c < n; c++) {
      if (c == f) {
        ebuf_push(&v, step);
      } else if (pivotRow[c] == m) {
        ebuf_push(&v, 0);
      } else {
        size_t r = pivotRow[c];
        ebuf_push(&v, -solve_mul(a[r * w + f], step) / a[r * w + c]);
      }
    }
    solve_reduce(v.items, v.len);
    buf_push(&dirs, ebuf_thread(&v, W_EARTH));
  }

  solve_done(a, pivotRow, m, w, n);
  Value triple[3] = {pointT, ebuf_thread(&freeCols, W_EARTH), buf_thread(&dirs)};
  Value both = w_twine_copy(triple, 3);
  return w_data("Gentled", 1, &both, 1);
}

static bool in_bounds(WPattern *p, Value k) {
  return k.knot.row >= 0 && k.knot.col >= 0 && (size_t)k.knot.row < p->rows &&
         (size_t)k.knot.col < p->cols;
}

// The grid producers the loop fuser generates rather than builds. The verbs
// below all walk the same two tables, and a fused loop walks them too, so they
// are named here once — the orthogonal four first, which is what lets `nb4`
// and `nb8` be the same loop with a different bound.
const int8_t w_grid_dr[8] = {-1, 1, 0, 0, -1, -1, 1, 1};
const int8_t w_grid_dc[8] = {0, 0, -1, 1, -1, 1, -1, 1};

size_t w_pattern_shape(Value g, size_t *rows, size_t *cols) {
  WPattern *p = pat_of(g);
  *rows = p->rows;
  *cols = p->cols;
  return p->rows * p->cols;
}

bool w_pattern_in(Value g, int64_t r, int64_t c) {
  WPattern *p = pat_of(g);
  return r >= 0 && c >= 0 && (size_t)r < p->rows && (size_t)c < p->cols;
}

Value w_pattern_cell(Value g, int64_t r, int64_t c) {
  WPattern *p = pat_of(g);
  return p->cells[(size_t)r * p->cols + (size_t)c];
}

Value wp_cell(Value g, Value k) {
  WPattern *p = pat_of(g);
  if (!in_bounds(p, k))
    return w_stilled();
  return w_held(p->cells[(size_t)k.knot.row * p->cols + (size_t)k.knot.col]);
}

// w_own_copy makes a private copy of a collection and marks it owned, so that a
// loop whose turns are released does its copying before the mark rather than on
// its first turn. See w_own in weave.h for why that matters.
//
// Thread and Pattern only, because they are the two whose updates never
// reallocate — which is the condition regions.go checks before it asks for
// this. Anything else is handed back untouched and the loop is not released.
Value w_own_copy(Value v) {
  if (v.tag == W_THREAD) {
    WThread *t = thr_of(v);
    Value out;
    if (t->elems == NULL) {
      // Packed, and it stays packed: unpacking here would double what the
      // loop holds and slow every read of it, for a copy made once.
      size_t n = t->len ? t->len : 1;
      int64_t *raw = (int64_t *)w_alloc(sizeof(int64_t) * n);
      if (t->len)
        memcpy(raw, t->raw, sizeof(int64_t) * t->len);
      out = w_thread_packed_fit(raw, t->len, n, t->obj.kind & W_THR_TAG);
    } else {
      out = w_thread_copy(t->elems, t->len);
    }
    out.obj->rc = W_OWNED;
    return out;
  }
  if (v.tag == W_PATTERN) {
    WPattern *p = pat_of(v);
    size_t n = p->rows * p->cols;
    Value *cells = (Value *)w_alloc(sizeof(Value) * (n ? n : 1));
    memcpy(cells, p->cells, sizeof(Value) * n);
    WPattern *q = (WPattern *)w_alloc(sizeof(WPattern));
    q->obj.rc = W_OWNED;
    q->obj.kind = W_PATTERN;
    q->rows = p->rows;
    q->cols = p->cols;
    q->cells = cells;
    Value out;
    out.tag = W_PATTERN;
    out.obj = (WObj *)q;
    return out;
  }
  return v;
}

Value wp_place(Value g, Value k, Value cell) {
  WPattern *p = pat_of(g);
  if (!in_bounds(p, k))
    return g;
  size_t n = p->rows * p->cols;
  Value *cells = (Value *)w_alloc(sizeof(Value) * (n ? n : 1));
  memcpy(cells, p->cells, sizeof(Value) * n);
  cells[(size_t)k.knot.row * p->cols + (size_t)k.knot.col] = cell;
  WPattern *q = (WPattern *)w_alloc(sizeof(WPattern));
  q->obj.rc = W_SHARED;
  q->obj.kind = W_PATTERN;
  q->rows = p->rows;
  q->cols = p->cols;
  q->cells = cells;
  Value v;
  v.tag = W_PATTERN;
  v.obj = &q->obj;
  return v;
}

// wp_place_owned is `place` for a grid the compiler has proved is not shared: it
// writes through instead of copying. See internal/codegen/inplace.go for the
// conditions, and SPEC.md section 13.
//
// The object header's rc field carries the one bit this needs. A grid arrives
// from `grid` marked shared, because the caller may still hold it, so the first
// update in a loop copies and marks the copy as owned; every later update in
// that loop writes through. That turns a loop of updates from quadratic into
// linear without the compiler having to reason about the caller.
Value wp_place_owned(Value g, Value k, Value cell) {
  WPattern *p = pat_of(g);
  if (!in_bounds(p, k))
    return g;
  if (p->obj.rc == W_OWNED) {
    p->cells[(size_t)k.knot.row * p->cols + (size_t)k.knot.col] = cell;
    return g;
  }
  Value copy = wp_place(g, k, cell);
  copy.obj->rc = W_OWNED;
  return copy;
}

Value wp_knots(Value g) {
  WPattern *p = pat_of(g);
  size_t n = p->rows * p->cols;
  Value *out = (Value *)w_alloc(sizeof(Value) * (n ? n : 1));
  for (size_t r = 0; r < p->rows; r++)
    for (size_t c = 0; c < p->cols; c++)
      out[r * p->cols + c] = w_knot_make((int64_t)r, (int64_t)c);
  return w_thread(out, n);
}

// cast walks a ray from a knot in a direction and answers the knots it crosses,
// stopping at the edge of the grid. The starting knot is not one of them: a ray
// is what you can see from where you are, and you are not in your own line of
// sight.
//
// It is guard patrols, antinodes and line of sight, all of which are otherwise
// a hand-written loop with an `inb` test in it — and a direction of (0, 0)
// would make that loop run for ever, so it answers nothing at all.
Value wp_cast(Value g, Value k, Value dir) {
  WPattern *p = pat_of(g);
  if (dir.knot.row == 0 && dir.knot.col == 0)
    return w_thread((Value *)w_alloc(sizeof(Value)), 0);
  // The ray is at most as long as the grid's longer side, since every step
  // moves at least one row or one column.
  size_t cap = p->rows > p->cols ? p->rows : p->cols;
  Value *out = (Value *)w_alloc(sizeof(Value) * (cap ? cap : 1));
  size_t n = 0;
  Value at = k;
  for (;;) {
    at = w_knot_make((int64_t)at.knot.row + dir.knot.row,
                     (int64_t)at.knot.col + dir.knot.col);
    if (!in_bounds(p, at) || n == cap)
      break;
    out[n++] = at;
  }
  return w_thread(out, n);
}

// patches is `windows` in two dimensions: every n by n square of a grid, in
// reading order, as a grid of grids. A convolution and a neighbourhood test are
// the same shape, and both are written by hand today with two nested spans and
// a `cell` call per offset.
//
// The answer is (rows - n + 1) by (cols - n + 1), which is empty when the grid
// is smaller than the patch — the same answer `windows` gives a Thread too
// short for one.
Value wp_patches(Value n, Value g) {
  WPattern *p = pat_of(g);
  int64_t k = n.earth;
  if (k <= 0 || (size_t)k > p->rows || (size_t)k > p->cols)
    return pattern_of(0, 0, (Value *)w_alloc(sizeof(Value)));
  size_t side = (size_t)k;
  size_t orows = p->rows - side + 1, ocols = p->cols - side + 1;
  Value *outer = (Value *)w_alloc(sizeof(Value) * orows * ocols);
  for (size_t r = 0; r < orows; r++)
    for (size_t c = 0; c < ocols; c++) {
      Value *cells = (Value *)w_alloc(sizeof(Value) * side * side);
      for (size_t i = 0; i < side; i++)
        for (size_t j = 0; j < side; j++)
          cells[i * side + j] = p->cells[(r + i) * p->cols + (c + j)];
      outer[r * ocols + c] = pattern_of(side, side, cells);
    }
  return pattern_of(orows, ocols, outer);
}

// sited and sites are the other way round from `cell`: where a value is rather
// than what is at a knot. Finding the start of a maze, or every antenna of one
// frequency, is otherwise `knots g | seek (k : eq v (cell g k | otherwise ...))`
// — which every grid program writes and which has to invent a default for a
// lookup that cannot fail.
//
// Both halves, as everywhere else: the first, and all of them. Reading order,
// so the answer does not depend on how the grid is stored.
Value wp_sited(Value g, Value v) {
  WPattern *p = pat_of(g);
  size_t n = p->rows * p->cols;
  for (size_t i = 0; i < n; i++)
    if (w_equal(p->cells[i], v))
      return w_held(w_knot_make((int64_t)(i / p->cols), (int64_t)(i % p->cols)));
  return w_stilled();
}

Value wp_sites(Value g, Value v) {
  WPattern *p = pat_of(g);
  size_t n = p->rows * p->cols;
  Buf b = {0};
  for (size_t i = 0; i < n; i++)
    if (w_equal(p->cells[i], v))
      buf_push(&b, w_knot_make((int64_t)(i / p->cols), (int64_t)(i % p->cols)));
  return buf_thread(&b);
}

Value wp_cells(Value g) {
  WPattern *p = pat_of(g);
  // The Thread shares the grid's buffer, so the grid can no longer be written
  // through: whoever holds the Thread would see the change.
  p->obj.rc = W_SHARED;
  return w_thread(p->cells, p->rows * p->cols);
}

static Value neighbors_of(Value g, Value k, bool diagonals) {
  static const int dr[8] = {-1, 1, 0, 0, -1, -1, 1, 1};
  static const int dc[8] = {0, 0, -1, 1, -1, 1, -1, 1};
  WPattern *p = pat_of(g);
  Buf b = {0};
  int n = diagonals ? 8 : 4;
  for (int i = 0; i < n; i++) {
    Value nk = w_knot_make(k.knot.row + dr[i], k.knot.col + dc[i]);
    if (in_bounds(p, nk))
      buf_push(&b, p->cells[(size_t)nk.knot.row * p->cols + (size_t)nk.knot.col]);
  }
  return buf_thread(&b);
}

Value wp_nb4(Value g, Value k) { return neighbors_of(g, k, false); }
Value wp_nb8(Value g, Value k) { return neighbors_of(g, k, true); }
Value wp_rows(Value g) { return w_earth((int64_t)pat_of(g)->rows); }
Value wp_cols(Value g) { return w_earth((int64_t)pat_of(g)->cols); }

Value wp_knot(Value r, Value c) { return w_knot_make(r.earth, c.earth); }
Value wp_row(Value k) { return w_earth(k.knot.row); }
Value wp_col(Value k) { return w_earth(k.knot.col); }

// -------------------------------------------------------------- collections

// A verb that builds a whole Web or Circle of its own owns it while it does, so
// it uses the in-place insert and hands back a map nobody has written into
// twice. `sealed` clears the ownership bit on the way out, so the value the
// program receives is an ordinary shared one — whoever adds to it next copies
// first, exactly as if it had been built the persistent way.
static Value sealed(Value m) {
  m.obj->rc = W_SHARED;
  return m;
}

Value wp_web(Value pairs) {
  WThread *t = thr_of(pairs);
  Value web = w_web_empty();
  for (size_t i = 0; i < t->len; i++)
    web = w_web_put_owned(web, w_twine_at(thr_at(t, i), 0), w_twine_at(thr_at(t, i), 1));
  return sealed(web);
}

Value wp_get(Value web, Value key) { return w_web_get(web, key); }
Value wp_put(Value web, Value key, Value val) { return w_web_put(web, key, val); }
Value wp_known(Value web, Value key) { return w_spirit(w_web_has(web, key)); }
Value wp_forget(Value web, Value key) { return w_web_forget(web, key); }
Value wp_keys(Value web) { return w_web_keys(web); }
Value wp_vals(Value web) { return w_web_vals(web); }
Value wp_items(Value web) { return w_web_pairs(web); }

// merge prefers the second Web where both hold a key, so `merge old new`
// reads as an update.
Value wp_merge(Value a, Value b) {
  Value ps = w_web_pairs(b);
  WThread *t = thr_of(ps);
  Value out = a;
  for (size_t i = 0; i < t->len; i++)
    out = w_web_put_owned(out, w_twine_at(thr_at(t, i), 0), w_twine_at(thr_at(t, i), 1));
  return sealed(out);
}

Value wp_freq(Value xs) {
  xs = elements(xs);
  WThread *t = thr_of(xs);
  Value web = w_web_empty();
  for (size_t i = 0; i < t->len; i++) {
    Value seen = w_web_get(web, thr_at(t, i));
    int64_t n = w_is_held(seen) ? w_hold_inner(seen).earth : 0;
    web = w_web_put_owned(web, thr_at(t, i), w_earth(n + 1));
  }
  return sealed(web);
}

Value wp_most(Value web) {
  Value ps = w_web_pairs(web);
  WThread *t = thr_of(ps);
  if (t->len == 0)
    return w_stilled();
  Value best = w_twine_at(thr_at(t, 0), 0);
  int64_t bestN = w_twine_at(thr_at(t, 0), 1).earth;
  for (size_t i = 1; i < t->len; i++) {
    int64_t n = w_twine_at(thr_at(t, i), 1).earth;
    if (n > bestN) {
      bestN = n;
      best = w_twine_at(thr_at(t, i), 0);
    }
  }
  return w_held(best);
}

Value wp_circle(Value xs) {
  WThread *t = thr_of(xs);
  Value c = w_circle_empty();
  for (size_t i = 0; i < t->len; i++)
    c = w_web_put_owned(c, thr_at(t, i), W_LIGHT);
  return sealed(c);
}

Value wp_member(Value circle, Value v) { return w_spirit(w_web_has(circle, v)); }
Value wp_insert(Value circle, Value v) { return w_web_put(circle, v, W_LIGHT); }

// The in-place forms, for a map or set the compiler has proved is threaded
// without ever being duplicated. See internal/codegen/inplace.go.
Value wp_put_owned(Value web, Value key, Value val) {
  return w_web_put_owned(web, key, val);
}

// tend is `put` with the new value worked out from the old one, which is what
// a count, a total or a register file wants: `tend w k 0 inc` rather than
// `put w k (inc (get w k else 0))`, with the key written once. A key that is
// not there starts from the value given. The compiler writes most calls out
// in place (see tendInline); these are for a `tend` handed round as a value.
Value wp_tend(Value web, Value key, Value start, Value f) {
  Value old;
  if (!w_web_find(web, key, &old))
    old = start;
  return w_web_put(web, key, call1(f, old));
}
Value wp_tend_owned(Value web, Value key, Value start, Value f) {
  Value old;
  if (!w_web_find(web, key, &old))
    old = start;
  return w_web_put_owned(web, key, call1(f, old));
}
Value wp_insert_owned(Value circle, Value v) {
  return w_web_put_owned(circle, v, W_LIGHT);
}
Value wp_remove(Value circle, Value v) { return w_web_forget(circle, v); }
Value wp_forget_owned(Value web, Value key) { return w_web_forget_owned(web, key); }
Value wp_remove_owned(Value circle, Value v) { return w_web_forget_owned(circle, v); }
Value wp_members(Value circle) { return w_web_keys(circle); }

// ------------------------------------------------------------------- links
//
// A Link is who is joined to whom, and it is the one question `clumps` cannot
// answer. `clumps` is asked once, of a finished graph; a Link is asked *while*
// the joining happens — after this connection, are these two in one circle yet,
// and how big has each circle grown? Advent of Code 2025 day 8 walks half a
// million pairs in order of distance and watches the circuits form, which is
// Kruskal's algorithm and is the shape every minimum-spanning-tree puzzle has.
//
// Disjoint sets, with the two usual tricks. Union by rank keeps the forest
// shallow; path halving flattens what it walks, and is a benign mutation — it
// changes which parent a node answers to but never which circle it is in, so a
// shared Link may do it and every holder still sees the same answer.
//
// Binding is not benign, so a shared Link copies first. Only `parent` and
// `rank` are copied: which values exist never changes, so `slots` and `nodes`
// are shared by every Link derived from one. That is eight bytes a node, which
// is what makes the copying path cheap enough that a program that forgets to
// thread its Link single-threadedly is slow rather than hopeless.

static WLink *link_of(Value v) { return (WLink *)v.obj; }

static Value link_value(WLink *l) {
  Value v;
  v.tag = W_LINK;
  v.obj = &l->obj;
  return v;
}

// find, with path halving: every second node on the way up is pointed at its
// grandparent, which flattens the tree without a second pass.
static int32_t link_find(WLink *l, int32_t i) {
  while (l->parent[i] != i) {
    l->parent[i] = l->parent[l->parent[i]];
    i = l->parent[i];
  }
  return i;
}

// The position of a value, or -1 when the Link was not built with it. A value
// it does not know cannot be bound to anything, which is the honest answer:
// `link` is given the nodes, and a node that was left out does not exist.
static int32_t link_slot(WLink *l, Value v) {
  Value at = w_web_get(l->slots, v);
  return w_is_held(at) ? (int32_t)w_hold_inner(at).earth : -1;
}

Value wp_link(Value nodes) {
  WThread *t = thr_of(nodes);
  Value slots = w_web_empty();
  slots.obj->rc = W_OWNED;

  Value *vals = (Value *)w_alloc(sizeof(Value) * (t->len ? t->len : 1));
  size_t n = 0;
  for (size_t i = 0; i < t->len; i++) {
    if (w_web_has(slots, thr_at(t, i)))
      continue; // a value given twice is one node
    slots = w_web_put_owned(slots, thr_at(t, i), w_earth((int64_t)n));
    vals[n++] = thr_at(t, i);
  }

  WLink *l = (WLink *)w_alloc(sizeof(WLink));
  l->obj.rc = W_SHARED;
  l->obj.kind = W_LINK;
  l->slots = w_disown(slots);
  l->nodes = vals;
  l->len = n;
  l->parent = (int32_t *)w_alloc(sizeof(int32_t) * (n ? n : 1));
  l->rank = (int32_t *)w_alloc(sizeof(int32_t) * (n ? n : 1));
  for (size_t i = 0; i < n; i++) {
    l->parent[i] = (int32_t)i;
    l->rank[i] = 0;
  }
  return link_value(l);
}

// A copy sharing everything that cannot change.
static WLink *link_copy(WLink *from) {
  WLink *l = (WLink *)w_alloc(sizeof(WLink));
  *l = *from;
  l->obj.rc = W_OWNED;
  size_t n = from->len ? from->len : 1;
  l->parent = (int32_t *)w_alloc(sizeof(int32_t) * n);
  l->rank = (int32_t *)w_alloc(sizeof(int32_t) * n);
  memcpy(l->parent, from->parent, sizeof(int32_t) * n);
  memcpy(l->rank, from->rank, sizeof(int32_t) * n);
  return l;
}

// Union by rank, on a Link the caller is free to write through.
static void link_join(WLink *l, Value a, Value b) {
  int32_t x = link_slot(l, a), y = link_slot(l, b);
  if (x < 0 || y < 0)
    return;
  x = link_find(l, x);
  y = link_find(l, y);
  if (x == y)
    return;
  if (l->rank[x] < l->rank[y]) {
    int32_t t = x;
    x = y;
    y = t;
  }
  l->parent[y] = x;
  if (l->rank[x] == l->rank[y])
    l->rank[x]++;
}

Value wp_bind(Value v, Value a, Value b) {
  WLink *l = link_copy(link_of(v));
  link_join(l, a, b);
  l->obj.rc = W_SHARED;
  return link_value(l);
}

// The in-place form, for a Link the compiler has proved is threaded without
// ever being duplicated. See internal/codegen/inplace.go.
Value wp_bind_owned(Value v, Value a, Value b) {
  if (v.obj->rc == W_OWNED) {
    link_join(link_of(v), a, b);
    return v;
  }
  WLink *l = link_copy(link_of(v));
  link_join(l, a, b);
  return link_value(l);
}

Value wp_bound(Value v, Value a, Value b) {
  WLink *l = link_of(v);
  int32_t x = link_slot(l, a), y = link_slot(l, b);
  if (x < 0 || y < 0)
    return w_spirit(w_equal(a, b));
  return w_spirit(link_find(l, x) == link_find(l, y));
}

// The circles, each once, in the order their first member was given. A node
// that was never bound to anything is a circle of one, which is what makes the
// sizes add up to however many nodes there were.
// Three passes rather than one, so that no circle is ever rebuilt as it grows:
// where each node's circle will go, then how long each circle is, then the
// nodes written straight into arrays already the right size.
Value wp_clumped(Value v) {
  WLink *l = link_of(v);
  size_t n = l->len ? l->len : 1;
  size_t bytes = sizeof(int32_t) * n;

  int32_t *at = (int32_t *)w_alloc(bytes);   // root -> which circle
  int32_t *size = (int32_t *)w_alloc(bytes); // circle -> how many
  int32_t *fill = (int32_t *)w_alloc(bytes); // circle -> how many written
  for (size_t i = 0; i < n; i++)
    at[i] = -1;

  size_t circles = 0;
  for (size_t i = 0; i < l->len; i++) {
    int32_t r = link_find(l, (int32_t)i);
    if (at[r] < 0) {
      at[r] = (int32_t)circles;
      size[circles] = 0;
      fill[circles] = 0;
      circles++;
    }
    size[at[r]]++;
  }

  Value *out = (Value *)w_alloc(sizeof(Value) * (circles ? circles : 1));
  Value **cells = (Value **)w_alloc(sizeof(Value *) * (circles ? circles : 1));
  for (size_t c = 0; c < circles; c++) {
    cells[c] = (Value *)w_alloc(sizeof(Value) * (size_t)size[c]);
    out[c] = w_thread(cells[c], (size_t)size[c]);
  }
  for (size_t i = 0; i < l->len; i++) {
    int32_t c = at[link_find(l, (int32_t)i)];
    cells[c][fill[c]++] = l->nodes[i];
  }

  w_free(at, bytes);
  w_free(size, bytes);
  w_free(fill, bytes);
  w_free(cells, sizeof(Value *) * (circles ? circles : 1));
  return w_thread(out, circles);
}

Value wp_taveren(Value xs) {
  WThread *t = thr_of(xs);
  Value h = w_taveren_empty();
  for (size_t i = 0; i < t->len; i++)
    h = w_taveren_push(h, thr_at(t, i));
  return h;
}

// reach is everything the step function can get to from here.
//
// It is the operation an Advent of Code grid asks for most — a region, a
// connected area, a flood fill — and every program that wanted it wrote the
// same hand-rolled frontier and seen-set. Breadth first, so a Thread is enough
// for the frontier and nothing needs a priority queue.
Value wp_reach(Value step, Value start) {
  Value seen = w_circle_empty();
  seen.obj->rc = W_OWNED;
  seen = w_web_put_owned(seen, start, W_LIGHT);

  Buf frontier = {0};
  buf_push(&frontier, start);
  while (frontier.len > 0) {
    Buf next = {0};
    for (size_t i = 0; i < frontier.len; i++) {
      Value out = w_call(step, &frontier.items[i], 1);
      size_t n = w_thread_len(out);
      for (size_t j = 0; j < n; j++) {
        Value node = w_thread_at(out, j);
        if (w_web_has(seen, node))
          continue;
        seen = w_web_put_owned(seen, node, W_LIGHT);
        buf_push(&next, node);
      }
    }
    frontier = next;
  }
  return w_disown(seen);
}

// The cheapest path from start to any node the test `done` accepts, found by
// A* when there is a guess and by Dijkstra when there is not. `waygate` and
// `foretell` are both this.
//
// A* spends its next step on whichever frontier node has the smallest *guessed
// total* — what it cost to get there plus an estimate of what is left — so a
// search that knows the goal is east stops walking west. The estimate has one
// rule and the answer depends on it: it must never overestimate what is left.
// Manhattan distance on a grid where every step costs one is the usual choice
// and is safe. A guess that is too big finds *a* path quickly and stops it
// being the cheapest one, which is a wrong answer rather than a slow one.
// With no guess every estimate is nought, and that is Dijkstra.
//
// The goal is asked about when a node is *settled* — popped as the cheapest
// thing on the frontier — and not when it is first seen. `waygate` used to stop
// at first sight and keep the first way it had come, which on a graph whose
// edges cost different amounts answered a path that was not the cheapest: from
// 0, a road straight to 9 costing 10 and one through 1 costing 2 answered the
// straight road.
static Value path_search(Value step, const Value *guess, Value start, Value done,
                         int64_t *total) {
  // The cheapest way known to each node, and which node that way came from.
  Value best = w_web_empty();
  best.obj->rc = W_OWNED;
  Value from = w_web_empty();
  from.obj->rc = W_OWNED;
  Value settled = w_circle_empty();
  settled.obj->rc = W_OWNED;

  // Entries are (guessed total, cost so far, node), so the queue's own ordering
  // pops the most promising one and the cost rides along with it.
  Value opening[3] = {guess ? w_call(*guess, &start, 1) : w_earth(0), w_earth(0), start};
  Value frontier = w_taveren_push(w_taveren_empty(), w_twine_copy(opening, 3));

  bool found = false;
  Value goal = start;
  while (!found) {
    Value taken = w_taveren_pop(frontier);
    if (!w_is_held(taken))
      break;
    Value pair = w_hold_inner(taken);
    Value entry = w_twine_at(pair, 0);
    frontier = w_twine_at(pair, 1);

    int64_t cost = w_twine_at(entry, 1).earth;
    Value node = w_twine_at(entry, 2);
    if (w_web_has(settled, node))
      continue;
    settled = w_web_put_owned(settled, node, W_LIGHT);
    if (w_call(done, &node, 1).spirit) {
      found = true;
      goal = node;
      *total = cost;
      break;
    }

    Value out = w_call(step, &node, 1);
    size_t n = w_thread_len(out);
    for (size_t i = 0; i < n; i++) {
      Value edge = w_thread_at(out, i);
      Value next = w_twine_at(edge, 1);
      if (w_web_has(settled, next))
        continue;
      int64_t ahead = cost + w_twine_at(edge, 0).earth;
      // A node can be reached again more cheaply before it is settled, so the
      // way kept to it is the cheapest one seen, not the first.
      Value seen;
      if (w_web_find(best, next, &seen) && seen.earth <= ahead)
        continue;
      best = w_web_put_owned(best, next, w_earth(ahead));
      from = w_web_put_owned(from, next, node);
      int64_t guessed = guess ? w_call(*guess, &next, 1).earth : 0;
      Value onward[3] = {w_earth(ahead + guessed), w_earth(ahead), next};
      frontier = w_taveren_push(frontier, w_twine_copy(onward, 3));
    }
  }
  if (!found)
    return w_stilled();

  // Walk the predecessors back, then turn the path the right way round.
  Buf back = {0};
  Value at = goal;
  for (;;) {
    buf_push(&back, at);
    if (w_equal(at, start))
      break;
    Value prev = w_web_get(from, at);
    if (!w_is_held(prev))
      return w_stilled();
    at = w_hold_inner(prev);
  }
  Buf path = {0};
  for (size_t i = back.len; i > 0; i--)
    buf_push(&path, back.items[i - 1]);
  return w_held(buf_thread(&path));
}

// waygate is the cheapest path when the path matters rather than the cost.
Value wp_waygate(Value step, Value start, Value done) {
  int64_t total = 0;
  return path_search(step, NULL, start, done, &total);
}

// foretell is the same search told which way the goal is, and it answers the
// cost as well as the path, because a guided search has the cost in its hand
// when it arrives and working it out again from the path means asking the step
// function for every edge a second time.
Value wp_foretell(Value step, Value guess, Value start, Value done) {
  int64_t total = 0;
  Value path = path_search(step, &guess, start, done, &total);
  if (!w_is_held(path))
    return path;
  Value answer[2] = {w_earth(total), w_hold_inner(path)};
  return w_held(w_twine_copy(answer, 2));
}

// unsnarl orders nodes so that every edge points forwards, or answers Stilled
// when a cycle makes that impossible. Kahn's algorithm, with the in-degrees
// counted from the step function.
Value wp_unsnarl(Value step, Value nodes) {
  WThread *t = thr_of(nodes);

  Value degree = w_web_empty();
  degree.obj->rc = W_OWNED;
  for (size_t i = 0; i < t->len; i++)
    if (!w_web_has(degree, thr_at(t, i)))
      degree = w_web_put_owned(degree, thr_at(t, i), w_earth(0));
  for (size_t i = 0; i < t->len; i++) {
    Value one = thr_at(t, i);
    Value out = w_call(step, &one, 1);
    size_t n = w_thread_len(out);
    for (size_t j = 0; j < n; j++) {
      Value to = w_thread_at(out, j);
      Value have = w_web_get(degree, to);
      int64_t d = w_is_held(have) ? w_hold_inner(have).earth : 0;
      degree = w_web_put_owned(degree, to, w_earth(d + 1));
    }
  }

  Buf ready = {0};
  for (size_t i = 0; i < t->len; i++) {
    Value have = w_web_get(degree, thr_at(t, i));
    if (w_is_held(have) && w_hold_inner(have).earth == 0)
      buf_push(&ready, thr_at(t, i));
  }

  Buf order = {0};
  size_t head = 0;
  while (head < ready.len) {
    Value node = ready.items[head++];
    buf_push(&order, node);
    Value out = w_call(step, &node, 1);
    size_t n = w_thread_len(out);
    for (size_t j = 0; j < n; j++) {
      Value to = w_thread_at(out, j);
      Value have = w_web_get(degree, to);
      if (!w_is_held(have))
        continue;
      int64_t d = w_hold_inner(have).earth - 1;
      degree = w_web_put_owned(degree, to, w_earth(d));
      if (d == 0)
        buf_push(&ready, to);
    }
  }
  if (order.len != w_web_size(degree))
    return w_stilled(); // a cycle: something never reached in-degree zero
  return w_held(buf_thread(&order));
}

// clumps is reach from every node rather than from one. Each node ends up in
// exactly one group — the nodes that can get to one another — and the groups
// come back in the order their first member appears.
//
// A program that wants this writes `reach` in a fold with a seen-set around it,
// which is what the runtime does here anyway; writing it out by hand is where
// the same mistake keeps happening, since the seen-set has to survive between
// the seeds and not just within one of them.
//
// Whatever the step function reaches is part of the group whether or not the
// Thread mentions it. That is what makes the grid case work: the nodes are the
// cells worth starting from, and the edges say what belongs with them.
Value wp_clumps(Value step, Value nodes) {
  WThread *t = thr_of(nodes);
  Value seen = w_circle_empty();
  seen.obj->rc = W_OWNED;

  Buf out = {0};
  for (size_t i = 0; i < t->len; i++) {
    if (w_web_has(seen, thr_at(t, i)))
      continue;
    seen = w_web_put_owned(seen, thr_at(t, i), W_LIGHT);

    // Breadth first from this seed, the group doubling as the frontier: every
    // entry past `head` is still to be stepped from.
    Buf group = {0};
    buf_push(&group, thr_at(t, i));
    for (size_t head = 0; head < group.len; head++) {
      Value here = group.items[head]; // a copy: the push below may move the array
      Value step_out = w_call(step, &here, 1);
      size_t n = w_thread_len(step_out);
      for (size_t j = 0; j < n; j++) {
        Value node = w_thread_at(step_out, j);
        if (w_web_has(seen, node))
          continue;
        seen = w_web_put_owned(seen, node, W_LIGHT);
        buf_push(&group, node);
      }
    }
    buf_push(&out, buf_thread(&group));
  }
  return buf_thread(&out);
}

// settle applies until nothing changes, and answers what nothing changed.
//
// It is the shape `flow` cannot express. `flow` is endless and the test for
// having arrived is about two elements rather than one, so saying it as
// `flow f x through pairs through seek ((a, b) gives eq a b)` walks an endless
// Thread that is never consumed. One loop here says it and stops.
//
// A step function that never settles never returns, exactly as a recursion that
// never bottoms out never returns. Nothing here can tell the two apart: the
// caller who is not sure is the one who should be counting rounds anyway.
Value wp_settle(Value f, Value x) {
  for (;;) {
    Value next = w_call(f, &x, 1);
    if (w_equal(x, next))
      return next;
    x = next;
  }
}

Value wp_push(Value heap, Value v) { return w_taveren_push(heap, v); }
Value wp_pop(Value heap) { return w_taveren_pop(heap); }

// -------------------------------------------------------- pairwise & deeper

// meld walks two Threads together, which is the thing `bond` then `bend`
// over a tuple was standing in for. It stops at the shorter of the two.
// cull is sift's other half: it keeps what the test turns down. Writing
// `sift (x : not (odd x))` says the same thing and reads like an apology.
Value wp_cull(Value p, Value xs) {
  WThread *t = thr_of(xs);
  Buf b = {0};
  for (size_t i = 0; i < t->len; i++)
    if (!call1(p, thr_at(t, i)).spirit)
      buf_push(&b, thr_at(t, i));
  return buf_thread(&b);
}

Value wp_meld(Value f, Value a, Value b) {
  WThread *x = thr_of(a), *y = thr_of(b);
  size_t n = x->len < y->len ? x->len : y->len;
  Value *out = (Value *)w_alloc(sizeof(Value) * (n ? n : 1));
  for (size_t i = 0; i < n; i++)
    out[i] = call2(f, thr_at(x, i), thr_at(y, i));
  return w_thread(out, n);
}

// bendr, siftr and bondr are the same three verbs one level further in, for a
// Thread of Threads — the shape a grid read as rows takes.
//
// rask's versions of these descend to whatever depth the data happens to have,
// which it can do because it is dynamically typed. Weave's types say how deep
// the data is, so these say exactly one level: `bendr f` is `bend (bend f)`,
// written once.
Value wp_bendr(Value f, Value xs) {
  WThread *t = thr_of(xs);
  Value *out = (Value *)w_alloc(sizeof(Value) * (t->len ? t->len : 1));
  for (size_t i = 0; i < t->len; i++)
    out[i] = wp_bend(f, thr_at(t, i));
  return w_thread(out, t->len);
}

Value wp_siftr(Value p, Value xs) {
  WThread *t = thr_of(xs);
  Value *out = (Value *)w_alloc(sizeof(Value) * (t->len ? t->len : 1));
  for (size_t i = 0; i < t->len; i++)
    out[i] = wp_sift(p, thr_at(t, i));
  return w_thread(out, t->len);
}

Value wp_bondr(Value f, Value a, Value b) {
  WThread *x = thr_of(a), *y = thr_of(b);
  size_t n = x->len < y->len ? x->len : y->len;
  Value *out = (Value *)w_alloc(sizeof(Value) * (n ? n : 1));
  for (size_t i = 0; i < n; i++)
    out[i] = wp_meld(f, thr_at(x, i), thr_at(y, i));
  return w_thread(out, n);
}

// sums and prods are the running totals: `sums [1 2 3]` is `[1 3 6]`. A prefix
// scan turns up in Advent of Code as often as the total does — the first point
// a cumulative frequency repeats, the first depth that goes negative.
static Value running(Value xs, bool product) {
  WThread *t = thr_of(xs);
  Value *out = (Value *)w_alloc(sizeof(Value) * (t->len ? t->len : 1));
  Value acc = w_earth(0);
  for (size_t i = 0; i < t->len; i++) {
    acc = i == 0 ? thr_at(t, i)
                 : (product ? wp_mul(acc, thr_at(t, i)) : wp_add(acc, thr_at(t, i)));
    out[i] = acc;
  }
  return w_thread(out, t->len);
}

Value wp_sums(Value xs) { return running(xs, false); }
Value wp_prods(Value xs) { return running(xs, true); }

// --------------------------------------------------- extra sequence & text

// numbers pulls every integer out of some text, sign included. Most Advent of
// Code inputs are a shape wrapped around a handful of numbers, so this saves
// writing a parser per day.
// spans reads the inclusive ranges out of some text: a run of digits, a dash,
// and another run of digits. It exists because `earths` cannot do this and
// should not try — `earths` has to read `x=-5` as a negative number, and the
// same dash between two digits is a separator. Rather than guess from context,
// the two readings get a verb each.
Value wp_spans(Value text) {
  WAir *a = air_of(text);
  Buf b = {0};
  size_t i = 0;
  while (i < a->len) {
    if (!isdigit((unsigned char)a->bytes[i])) {
      i++;
      continue;
    }
    int64_t lo = 0;
    while (i < a->len && isdigit((unsigned char)a->bytes[i]))
      lo = lo * 10 + (a->bytes[i++] - '0');
    // A dash straight after the digits, with digits straight after it, is what
    // makes this a range rather than a number that happens to be followed by a
    // subtraction.
    if (i + 1 >= a->len || a->bytes[i] != '-' ||
        !isdigit((unsigned char)a->bytes[i + 1]))
      continue;
    i++;
    int64_t hi = 0;
    while (i < a->len && isdigit((unsigned char)a->bytes[i]))
      hi = hi * 10 + (a->bytes[i++] - '0');
    Value pair[2] = {w_earth(lo), w_earth(hi)};
    buf_push(&b, w_twine_copy(pair, 2));
  }
  return buf_thread(&b);
}

// earths is the first verb to build a packed Thread, and it is the one that
// matters most: `Source | lines | glean earth` — or `earths` outright — is how
// nearly every Advent of Code program starts, and what it produces is millions
// of elements that all say W_EARTH.
Value wp_earths(Value text) {
  WAir *a = air_of(text);
  EBuf b = {0};
  size_t i = 0;
  while (i < a->len) {
    bool neg = false;
    size_t start = i;
    if ((a->bytes[i] == '-' || a->bytes[i] == '+') && i + 1 < a->len &&
        isdigit((unsigned char)a->bytes[i + 1])) {
      neg = a->bytes[i] == '-';
      i++;
    }
    if (!isdigit((unsigned char)a->bytes[i])) {
      i = start + 1;
      continue;
    }
    int64_t n = 0;
    while (i < a->len && isdigit((unsigned char)a->bytes[i])) {
      n = n * 10 + (a->bytes[i] - '0');
      i++;
    }
    ebuf_push(&b, neg ? -n : n);
  }
  return ebuf_thread(&b, W_EARTH);
}

// spell is the inverse of `fires`: the text a Thread of Fires spells.
//
// It was `xs as air through join ""`, which is three verbs and a magic empty
// separator for one idea — and `air` on its own renders a Thread of Fires as
// `['a' 'b']`, so the round trip needed the join to undo the rendering. This
// puts the characters back exactly as they came out.
Value wp_spell(Value xs) {
  WThread *t = thr_of(xs);
  // Four bytes is the widest a rune encodes to, so this never has to grow.
  size_t cap = t->len * 4;
  char *out = (char *)w_alloc(cap ? cap : 1);
  size_t n = 0;
  for (size_t i = 0; i < t->len; i++) {
    uint32_t r = thr_at(t, i).fire;
    if (r < 0x80) {
      out[n++] = (char)r;
    } else if (r < 0x800) {
      out[n++] = (char)(0xC0 | (r >> 6));
      out[n++] = (char)(0x80 | (r & 0x3F));
    } else if (r < 0x10000) {
      out[n++] = (char)(0xE0 | (r >> 12));
      out[n++] = (char)(0x80 | ((r >> 6) & 0x3F));
      out[n++] = (char)(0x80 | (r & 0x3F));
    } else {
      out[n++] = (char)(0xF0 | (r >> 18));
      out[n++] = (char)(0x80 | ((r >> 12) & 0x3F));
      out[n++] = (char)(0x80 | ((r >> 6) & 0x3F));
      out[n++] = (char)(0x80 | (r & 0x3F));
    }
  }
  return w_air(out, n);
}

// waters is the same sweep for Waters. A run of digits with no point is still
// a number, so `waters "1 2.5"` is `[1.0 2.5]` — the point is optional here in
// the way it is not in a literal, because this reads input rather than source.
Value wp_waters(Value text) {
  WAir *a = air_of(text);
  Buf b = {0};
  size_t i = 0;
  while (i < a->len) {
    size_t start = i;
    if (a->bytes[i] == '-' || a->bytes[i] == '+')
      i++;
    size_t digits = i;
    while (i < a->len && isdigit((unsigned char)a->bytes[i]))
      i++;
    if (i == digits) {
      i = start + 1;
      continue;
    }
    if (i < a->len && a->bytes[i] == '.') {
      i++;
      while (i < a->len && isdigit((unsigned char)a->bytes[i]))
        i++;
    }
    // An exponent counts only when it is complete: the `e` of `2e` is the
    // start of a word, not a malformed number, so the sweep stops before it.
    if (i < a->len && (a->bytes[i] == 'e' || a->bytes[i] == 'E')) {
      size_t exp = i + 1;
      if (exp < a->len && (a->bytes[exp] == '-' || a->bytes[exp] == '+'))
        exp++;
      size_t expDigits = exp;
      while (exp < a->len && isdigit((unsigned char)a->bytes[exp]))
        exp++;
      if (exp > expDigits)
        i = exp;
    }
    char tmp[64];
    size_t n = i - start;
    if (n >= sizeof(tmp))
      continue;
    memcpy(tmp, a->bytes + start, n);
    tmp[n] = 0;
    buf_push(&b, w_water(strtod(tmp, NULL)));
  }
  return buf_thread(&b);
}

Value wp_chunk(Value n, Value xs) {
  WThread *t = thr_of(xs);
  int64_t k = n.earth;
  if (k <= 0)
    return w_thread_empty();
  Buf b = {0};
  for (size_t i = 0; i < t->len; i += (size_t)k) {
    size_t len = t->len - i < (size_t)k ? t->len - i : (size_t)k;
    buf_push(&b, thr_window(t, i, len));
  }
  return buf_thread(&b);
}

Value wp_windows(Value n, Value xs) {
  WThread *t = thr_of(xs);
  int64_t k = n.earth;
  if (k <= 0 || (size_t)k > t->len)
    return w_thread_empty();
  Buf b = {0};
  for (size_t i = 0; i + (size_t)k <= t->len; i++)
    buf_push(&b, thr_window(t, i, (size_t)k));
  return buf_thread(&b);
}

// cleave cuts a Thread into runs, each headed by an element the predicate
// accepted — which is what an input made of sections with headers wants, and
// `blocks` is the same idea for text with blank lines between.
//
// Elements before the first accepted one are a run of their own rather than
// being dropped. Dropping them would be the shape that reads best in the common
// case and loses data silently in the other one, and a verb should not do that.
Value wp_cleave(Value p, Value xs) {
  WThread *t = thr_of(xs);
  Buf out = {0};
  PBuf run = {0};
  bool open = false;
  for (size_t i = 0; i < t->len; i++) {
    Value x = thr_at(t, i);
    if (call1(p, x).spirit) {
      if (open) {
        buf_push(&out, pbuf_thread(&run));
        run = (PBuf){0};
      }
      open = true;
    } else if (!open) {
      open = true; // the run before the first head, which has none
    }
    pbuf_push(&run, x);
  }
  if (open)
    buf_push(&out, pbuf_thread(&run));
  return buf_thread(&out);
}

Value wp_pivot(Value xss) {
  WThread *outer = thr_of(xss);
  size_t cols = 0;
  for (size_t i = 0; i < outer->len; i++) {
    size_t n = w_thread_len(thr_at(outer, i));
    if (n > cols)
      cols = n;
  }
  Buf out = {0};
  for (size_t c = 0; c < cols; c++) {
    // The rows pack; the Thread of them never can, since its elements are
    // Threads and a pointer is not a payload the layout can hold.
    PBuf row = {0};
    for (size_t r = 0; r < outer->len; r++) {
      WThread *line = thr_of(thr_at(outer, r));
      if (c < line->len)
        pbuf_push(&row, thr_at(line, c));
    }
    buf_push(&out, pbuf_thread(&row));
  }
  return buf_thread(&out);
}

// ------------------------------------------------------- binary search
//
// Both halves, the way every other pair here has both: where a value is, and
// where it would go.

// bidx is `idx` over a sorted Thread: where a value is, in log time rather than
// linear. `Stilled` when it is not there, which is what makes it `idx`'s twin
// rather than a different question — and what a program does with a miss is
// usually `bisect`, below.
//
// A Thread that is not sorted answers something, and what it answers is not
// useful. That is the bargain of every binary search in every language, and the
// name says which one this is.
Value wp_bidx(Value needle, Value xs) {
  WThread *t = thr_of(xs);
  size_t lo = 0, hi = t->len;
  while (lo < hi) {
    size_t mid = lo + (hi - lo) / 2;
    int c = w_compare(thr_at(t, mid), needle);
    if (c == 0)
      return w_held(w_earth((int64_t)mid));
    if (c < 0)
      lo = mid + 1;
    else
      hi = mid;
  }
  return w_stilled();
}

// bisect is where a value would be inserted to keep a Thread sorted: the number
// of elements below it, so it is an Earth rather than a Hold — there is always
// an answer, including at either end. It is what turns a sorted Thread into a
// lookup table: the count below a bound, the rank of a score, the slot a
// timestamp falls in.
//
// Ties go to the left, so `bisect x xs` on a Thread already holding x answers
// the position of the first one.
Value wp_bisect(Value needle, Value xs) {
  WThread *t = thr_of(xs);
  size_t lo = 0, hi = t->len;
  while (lo < hi) {
    size_t mid = lo + (hi - lo) / 2;
    if (w_compare(thr_at(t, mid), needle) < 0)
      lo = mid + 1;
    else
      hi = mid;
  }
  return w_earth((int64_t)lo);
}

// --------------------------------------------- the area a boundary encloses
//
// Two verbs because a puzzle asks two questions of the same loop of Knots, and
// the second is not the first: `area` is how much ground it covers, `enclose`
// is how many whole cells are strictly inside it.

// twice_area is the shoelace sum, kept doubled so it stays whole. The boundary
// is treated as closed: the last knot joins the first, since a trace that came
// back to where it started should not have to say so twice.
static int64_t twice_area(WThread *t) {
  int64_t acc = 0;
  for (size_t i = 0; i < t->len; i++) {
    Value a = thr_at(t, i);
    Value b = thr_at(t, (i + 1) % t->len);
    acc += (int64_t)a.knot.col * b.knot.row - (int64_t)b.knot.col * a.knot.row;
  }
  return acc < 0 ? -acc : acc;
}

// boundary is how many whole cells the edges pass through, which Pick's theorem
// needs and which is the gcd of each step's two components.
static int64_t boundary_cells(WThread *t) {
  int64_t acc = 0;
  for (size_t i = 0; i < t->len; i++) {
    Value a = thr_at(t, i);
    Value b = thr_at(t, (i + 1) % t->len);
    int64_t dr = (int64_t)b.knot.row - a.knot.row;
    int64_t dc = (int64_t)b.knot.col - a.knot.col;
    if (dr < 0)
      dr = -dr;
    if (dc < 0)
      dc = -dc;
    acc += (int64_t)wp_gcd(w_earth(dr), w_earth(dc)).earth;
  }
  return acc;
}

// area is the ground a closed loop of Knots covers, by the shoelace formula.
//
// It is an Earth and not a Water, because the answer is always a whole number
// or a half and the half only happens for a boundary no grid puzzle draws — so
// the sum is kept doubled through the arithmetic and halved once at the end,
// which is exact where a Water would not be.
Value wp_area(Value ks) {
  WThread *t = thr_of(ks);
  if (t->len < 3)
    return w_earth(0);
  return w_earth(twice_area(t) / 2);
}

// enclose is Pick's theorem: how many whole cells lie strictly inside a closed
// loop. Pick relates the area to the points — A = i + b/2 - 1 — so the inside
// is A - b/2 + 1, and the trace-the-boundary-and-count-the-inside puzzles are
// that line and nothing else.
//
// The two are separate verbs rather than one with a flag because a program
// usually wants `add (enclose ks) (len ks)` — inside plus the boundary itself —
// and having to remember which of two things a flag selected is the thing verbs
// are for.
Value wp_enclose(Value ks) {
  WThread *t = thr_of(ks);
  if (t->len < 3)
    return w_earth(0);
  int64_t twice = twice_area(t);
  int64_t b = boundary_cells(t);
  int64_t inside = (twice - b + 2) / 2;
  return w_earth(inside < 0 ? 0 : inside);
}

// ------------------------------------------------- modular arithmetic
//
// `mod`, `gcd` and `lcm` were here; everything that needs the extended
// Euclidean algorithm was not. It is error-prone to write under time pressure
// and identical every time, which is the whole case for a verb.

// egcd is the extended Euclidean algorithm: the greatest common divisor of a
// and b, and the x with a*x congruent to gcd modulo b. Iterative because the
// recursion is the part people get wrong, and it is the only part of this that
// is not arithmetic.
static int64_t egcd(int64_t a, int64_t b, int64_t *x) {
  int64_t old_r = a, r = b;
  int64_t old_s = 1, sc = 0;
  while (r != 0) {
    int64_t q = old_r / r;
    int64_t t = old_r - q * r;
    old_r = r;
    r = t;
    t = old_s - q * sc;
    old_s = sc;
    sc = t;
  }
  *x = old_s;
  return old_r;
}

// mulmod multiplies without overflowing an Earth on the way. A modulus that
// fits in 32 bits would not need this; the moduli these puzzles use do not, and
// `modpow` squares, so the product of two near-full Earths is the ordinary case
// rather than the extreme one. __int128 is what clang has and what this costs.
static int64_t mulmod(int64_t a, int64_t b, int64_t m) {
  return (int64_t)(((__int128)a * (__int128)b) % (__int128)m);
}

// A remainder that is never negative, which is what modular arithmetic means by
// one and what C's `%` does not give.
static int64_t pos_mod(int64_t a, int64_t m) {
  if (m == 0)
    return 0;
  int64_t r = a % m;
  return r < 0 ? r + (m < 0 ? -m : m) : r;
}

// modpow raises to a power under a modulus by squaring, which is the difference
// between an answer and an afternoon: `pow` on the numbers these puzzles use
// overflows long before it finishes.
//
// A negative exponent has no answer in whole numbers, so it answers 1 — the
// same thing `pow` does with one — and a modulus of zero answers zero, the rule
// `div` and `mod` already follow.
Value wp_modpow(Value base, Value exp, Value m) {
  int64_t mod = m.earth;
  if (mod == 0)
    return w_earth(0);
  if (mod < 0)
    mod = -mod;
  if (mod == 1)
    return w_earth(0);
  int64_t b = pos_mod(base.earth, mod), e = exp.earth, acc = 1;
  if (e < 0)
    return w_earth(1);
  while (e > 0) {
    if (e & 1)
      acc = mulmod(acc, b, mod);
    b = mulmod(b, b, mod);
    e >>= 1;
  }
  return w_earth(acc);
}

// minv is the modular inverse: the x with a*x congruent to 1 modulo m. It is a
// `Hold` because it genuinely may not exist — there is no inverse unless a and
// m share no factor — and that is a fact about the numbers rather than a
// mistake, so the caller is handed the question rather than a wrong answer.
Value wp_minv(Value a, Value m) {
  int64_t mod = m.earth < 0 ? -m.earth : m.earth;
  if (mod <= 1)
    return w_stilled();
  int64_t x = 0;
  if (egcd(pos_mod(a.earth, mod), mod, &x) != 1)
    return w_stilled();
  return w_held(w_earth(pos_mod(x, mod)));
}

// crt is the Chinese remainder theorem over a Thread of (remainder, modulus)
// pairs: the smallest number at or above zero leaving each remainder, together
// with the modulus it repeats on. `Stilled` when the pairs disagree, which is a
// real answer — two congruences with a common factor need not have a solution
// at all.
//
// The moduli are not required to be coprime, because the puzzles that need this
// do not supply coprime ones, and the general case is the same algorithm with
// one extra divisibility test.
Value wp_crt(Value pairs) {
  WThread *t = thr_of(pairs);
  int64_t r = 0, m = 1;
  for (size_t i = 0; i < t->len; i++) {
    Value pair = thr_at(t, i);
    int64_t ri = w_twine_at(pair, 0).earth;
    int64_t mi = w_twine_at(pair, 1).earth;
    if (mi < 0)
      mi = -mi;
    if (mi == 0)
      return w_stilled();
    int64_t x = 0;
    int64_t g = egcd(m, mi, &x);
    int64_t diff = pos_mod(ri, mi) - pos_mod(r, mi);
    if (diff % g != 0)
      return w_stilled();
    int64_t lcm = m / g * mi;
    // The step is (diff / g) * x modulo (mi / g), taken up to the new modulus.
    int64_t step = mulmod(pos_mod(diff / g, mi / g), pos_mod(x, mi / g), mi / g);
    r = pos_mod(r + mulmod(step, m, lcm), lcm);
    m = lcm;
  }
    Value pair0 = w_earth(r), pair1 = w_earth(m);
  return w_held(w_twine2(pair0, pair1));
}

// ------------------------------------------------------------------ primes
//
// Two problems that look alike and are not. Deciding one number is a test;
// producing every prime in order is a sieve. Neither is the other done
// differently, so they are written apart and share nothing but the small-prime
// table.

// Montgomery arithmetic, which is what makes the test fast.
//
// Miller-Rabin squares under a modulus, over and over, and a modulus is a
// division — the slowest instruction there is, and one the processor cannot
// pipeline. Montgomery form replaces every one of them with a multiply and a
// shift. The cost is getting in and out of the form, paid twice per test
// against a saving paid on every squaring.
typedef struct {
  uint64_t n;    // the modulus, odd
  uint64_t ninv; // -n^-1 mod 2^64
  uint64_t r2;   // (2^64)^2 mod n, for entering the form
} Mont;

static Mont mont_make(uint64_t n) {
  Mont m;
  m.n = n;
  // Newton's iteration doubles the correct bits each turn, so five turns take
  // three bits to sixty-four.
  uint64_t inv = n;
  for (int i = 0; i < 5; i++)
    inv *= 2 - n * inv;
  m.ninv = ~inv + 1;
  m.r2 = (uint64_t)((((__uint128_t)1 << 64) % n));
  m.r2 = (uint64_t)(((__uint128_t)m.r2 * m.r2) % n);
  return m;
}

// REDC: (t * 2^-64) mod n, for t below n * 2^64.
static uint64_t mont_redc(const Mont *m, __uint128_t t) {
  uint64_t q = (uint64_t)t * m->ninv;
  __uint128_t r = (t + (__uint128_t)q * m->n) >> 64;
  return (uint64_t)r >= m->n ? (uint64_t)r - m->n : (uint64_t)r;
}

static uint64_t mont_mul(const Mont *m, uint64_t a, uint64_t b) {
  return mont_redc(m, (__uint128_t)a * b);
}

static uint64_t mont_in(const Mont *m, uint64_t a) { return mont_mul(m, a, m->r2); }
static uint64_t mont_out(const Mont *m, uint64_t a) { return mont_redc(m, a); }

// One strong probable-prime round, with n - 1 = d * 2^s already worked out.
static bool mr_round(const Mont *m, uint64_t base, uint64_t d, int s, uint64_t one,
                     uint64_t minus_one) {
  uint64_t a = base % m->n;
  if (a == 0)
    return true;
  uint64_t x = one, b = mont_in(m, a), e = d;
  while (e) {
    if (e & 1)
      x = mont_mul(m, x, b);
    b = mont_mul(m, b, b);
    e >>= 1;
  }
  if (x == one || x == minus_one)
    return true;
  for (int i = 1; i < s; i++) {
    x = mont_mul(m, x, x);
    if (x == minus_one)
      return true;
  }
  return false;
}

// The primes a trial division worth doing gets through, and the base of the
// sieve below. Everything composite with a factor here is settled without a
// single modular exponentiation, which is most composites.
static const int SMALL_PRIMES[] = {2,  3,  5,  7,  11, 13, 17, 19, 23,
                                   29, 31, 37, 41, 43, 47, 53};
#define N_SMALL_PRIMES ((int)(sizeof(SMALL_PRIMES) / sizeof(SMALL_PRIMES[0])))

// isprime decides one number, and it is a decision rather than a guess.
//
// Trial division by the small primes first, which settles most composites for
// the price of sixteen remainders. What is left goes to Miller-Rabin in
// Montgomery form over a base set chosen by size: three bases decide everything
// below 4,759,123,141, and seven decide every number an Earth can hold — the
// Sorenson-Webster set, whose bound is past 10^24. Both are proved, so nothing
// here is probabilistic.
//
// The alternative, trial division to the square root, is 10^6 divisions for a
// number near 10^12 against seven exponentiations. It is not close.
Value wp_isprime(Value v) {
  int64_t n = v.earth;
  if (n < 2)
    return w_spirit(false);
  for (int i = 0; i < N_SMALL_PRIMES; i++) {
    if (n == SMALL_PRIMES[i])
      return w_spirit(true);
    if (n % SMALL_PRIMES[i] == 0)
      return w_spirit(false);
  }
  // 53 is the last small prime, so anything left below 59*59 is prime.
  if (n < 59 * 59)
    return w_spirit(true);

  uint64_t un = (uint64_t)n, d = un - 1;
  int s = 0;
  while ((d & 1) == 0) {
    d >>= 1;
    s++;
  }
  Mont m = mont_make(un);
  uint64_t one = mont_in(&m, 1), minus_one = mont_in(&m, un - 1);

  static const uint64_t few[] = {2, 7, 61};
  static const uint64_t many[] = {2,      325,     9375,      28178,
                                  450775, 9780504, 1795265022};
  const uint64_t *bases = many;
  size_t count = sizeof(many) / sizeof(many[0]);
  if (un < 4759123141ULL) {
    bases = few;
    count = sizeof(few) / sizeof(few[0]);
  }
  for (size_t i = 0; i < count; i++)
    if (!mr_round(&m, bases[i], d, s, one, minus_one))
      return w_spirit(false);
  return w_spirit(true);
}

// The endless sieve.
//
// `primes` yields 2, 3, 5, 7, ... for ever, and like `flow` and `wheel` it is
// never built: the loop that consumes one holds a single prime at a time and
// something downstream has to stop it.
//
// It is a *segmented* sieve rather than the incremental one, because the
// incremental sieve — a map from each composite to the prime that will strike
// it next — spends its whole life chasing pointers, and this spends it writing
// bytes in order. One block at a time keeps the working set inside the cache
// whatever height it reaches.
//
// Two arrays, and they are not the same array. `base` holds the primes needed
// to strike out a block, which is every prime up to the square root of the top
// of it; the block itself is a byte per odd number. Nothing keeps the primes it
// has already yielded, so walking to the millionth prime costs the block and
// the base rather than a million Earths.
#define W_SIEVE_BLOCK 65536

// mark_multiples strikes p's multiples out of a block covering [lo, lo + span),
// starting at the first one at or above lo.
static void mark_multiples(unsigned char *flags, int64_t lo, int64_t span, int64_t p) {
  int64_t start = p * p;
  if (start < lo) {
    int64_t rem = lo % p;
    start = rem == 0 ? lo : lo + (p - rem);
  }
  for (int64_t at = start; at < lo + span; at += p)
    flags[at - lo] = 0;
}

// grow_base extends the base primes to cover everything up to `want`, by plain
// sieving. It runs a handful of times over a whole program: the base only has
// to reach the square root of the highest block, so a walk to a trillion needs
// primes to a million.
static void grow_base(WPrimes *ps, int64_t want) {
  if (ps->blimit >= want)
    return;
  int64_t hi = ps->blimit < 1024 ? 1024 : ps->blimit;
  while (hi < want)
    hi *= 2;
  size_t len = (size_t)hi + 1;
  unsigned char *flags = (unsigned char *)w_alloc(len);
  for (size_t i = 0; i < len; i++)
    flags[i] = 1;
  flags[0] = flags[1] = 0;
  for (int64_t i = 2; i * i <= hi; i++)
    if (flags[i])
      for (int64_t j = i * i; j <= hi; j += i)
        flags[j] = 0;
  size_t count = 0;
  for (int64_t i = 2; i <= hi; i++)
    count += flags[i];
  int64_t *base = (int64_t *)w_alloc(sizeof(int64_t) * (count ? count : 1));
  size_t at = 0;
  for (int64_t i = 2; i <= hi; i++)
    if (flags[i])
      base[at++] = i;
  ps->base = base;
  ps->nbase = count;
  ps->blimit = hi;
}

// roll moves to the next block and sieves it.
static void roll(WPrimes *ps) {
  ps->lo += W_SIEVE_BLOCK;
  int64_t top = ps->lo + W_SIEVE_BLOCK;
  // Every prime that can strike this block is at or below its square root.
  int64_t need = 1;
  while (need * need < top)
    need++;
  grow_base(ps, need);
  for (int i = 0; i < W_SIEVE_BLOCK; i++)
    ps->flags[i] = 1;
  for (size_t i = 0; i < ps->nbase; i++) {
    int64_t p = ps->base[i];
    if (p * p >= top)
      break;
    mark_multiples(ps->flags, ps->lo, W_SIEVE_BLOCK, p);
  }
  ps->at = 0;
}

void w_primes_init(WPrimes *ps) {
  ps->base = NULL;
  ps->nbase = 0;
  ps->blimit = 0;
  ps->flags = (unsigned char *)w_alloc(W_SIEVE_BLOCK);
  ps->lo = 0;
  ps->at = 0;
  // The first block is sieved outright: below it there is no base to sieve
  // with, which is the one turn where the general rule does not apply.
  for (int i = 0; i < W_SIEVE_BLOCK; i++)
    ps->flags[i] = 1;
  ps->flags[0] = ps->flags[1] = 0;
  for (int64_t i = 2; i * i < W_SIEVE_BLOCK; i++)
    if (ps->flags[i])
      for (int64_t j = i * i; j < W_SIEVE_BLOCK; j += i)
        ps->flags[j] = 0;
  ps->at = 2;
}

int64_t w_primes_next(WPrimes *ps) {
  for (;;) {
    if (ps->at >= W_SIEVE_BLOCK)
      roll(ps);
    while (ps->at < W_SIEVE_BLOCK && !ps->flags[ps->at])
      ps->at++;
    if (ps->at < W_SIEVE_BLOCK)
      return ps->lo + ps->at++;
  }
}

Value wp_gcd(Value a, Value b) {
  int64_t x = a.earth < 0 ? -a.earth : a.earth;
  int64_t y = b.earth < 0 ? -b.earth : b.earth;
  while (y) {
    int64_t t = x % y;
    x = y;
    y = t;
  }
  return w_earth(x);
}

Value wp_lcm(Value a, Value b) {
  int64_t g = wp_gcd(a, b).earth;
  if (g == 0)
    return w_earth(0);
  int64_t x = a.earth / g * b.earth;
  return w_earth(x < 0 ? -x : x);
}

// sortBy orders by a derived key, which is how most Advent of Code sorting is
// actually phrased. The key is worked out once per element and then never
// again: that is the whole reason the verb exists rather than a comparison
// function, and it is what lets the sort below never call back into the
// program.
typedef struct {
  Value key;
  Value item;
} Keyed;

#define W_KEYED_BEFORE(x, y) (w_compare((x).key, (y).key) < 0)
W_MERGE_SORT(sort_keyed, Keyed, W_KEYED_BEFORE)

// An Earth key — a distance, a count, a position — is nearly every key anyone
// sorts by, and it needs neither the tag nor the second Value: twenty-four
// bytes an element instead of thirty-two, and a comparison that is a load and
// a branch.
typedef struct {
  int64_t ord;
  Value item;
} Ordered;

#define W_ORDERED_BEFORE(x, y) ((x).ord < (y).ord)
W_MERGE_SORT(sort_ordered, Ordered, W_ORDERED_BEFORE)

#define W_ORDERED_RANK(x) w_rank((x).ord)
W_RADIX_SORT(radix_ordered, Ordered, W_ORDERED_RANK)

Value wp_sortby(Value key, Value xs) {
  WThread *t = thr_of(xs);
  size_t n = t->len;
  // The answer's layout is the source's, because a sort only reorders: a packed
  // Thread of Earths sorted by a key is still a packed Thread of Earths. The
  // buffer works that out per element rather than being told, which costs a
  // predictable branch against a sort that has already touched every element
  // several times.
  PBuf out = {0};
  pbuf_reserve(&out, n);
  if (n < 2) {
    // One element or none. Nothing is unpacked to leave a Thread in the order
    // it was already in, which would be the worst possible reason to do it.
    for (size_t i = 0; i < n; i++)
      pbuf_push(&out, thr_at(t, i));
    return pbuf_thread(&out);
  }

  // The keys go straight into the unboxed form, because that is what nearly
  // every one of them turns out to be. A key that is not an Earth sends the
  // whole thing down the general path, which works the keys out again: they are
  // pure, so asking twice is only slower, and it keeps the common case to two
  // arrays rather than three.
  Ordered *a = (Ordered *)w_alloc(sizeof(Ordered) * n);
  bool earths = true;
  for (size_t i = 0; i < n; i++) {
    Value k = call1(key, thr_at(t, i));
    earths = earths && k.tag == W_EARTH;
    a[i].ord = k.earth;
    a[i].item = thr_at(t, i);
  }

  if (earths) {
    Ordered *tmp = (Ordered *)w_alloc(sizeof(Ordered) * n);
    if (n >= W_RADIX_MIN)
      radix_ordered(a, tmp, n);
    else
      sort_ordered(a, tmp, n);
    for (size_t i = 0; i < n; i++)
      pbuf_push(&out, a[i].item);
    w_free(tmp, sizeof(Ordered) * n);
    w_free(a, sizeof(Ordered) * n);
    return pbuf_thread(&out);
  }

  w_free(a, sizeof(Ordered) * n);
  Keyed *keyed = (Keyed *)w_alloc(sizeof(Keyed) * n);
  Keyed *tmp = (Keyed *)w_alloc(sizeof(Keyed) * n);
  for (size_t i = 0; i < n; i++) {
    keyed[i].key = call1(key, thr_at(t, i));
    keyed[i].item = thr_at(t, i);
  }
  sort_keyed(keyed, tmp, n);
  for (size_t i = 0; i < n; i++)
    pbuf_push(&out, keyed[i].item);
  w_free(tmp, sizeof(Keyed) * n);
  w_free(keyed, sizeof(Keyed) * n);
  return pbuf_thread(&out);
}

// groupBy collects elements sharing a derived key into a Web of Threads.
Value wp_group(Value key, Value xs) {
  WThread *t = thr_of(xs);
  Value web = w_web_empty();
  for (size_t i = 0; i < t->len; i++) {
    Value k = call1(key, thr_at(t, i));
    Value seen = w_web_get(web, k);
    Buf b = {0};
    if (w_is_held(seen)) {
      WThread *prev = thr_of(w_hold_inner(seen));
      for (size_t j = 0; j < prev->len; j++)
        buf_push(&b, thr_at(prev, j));
    }
    buf_push(&b, thr_at(t, i));
    web = w_web_put_owned(web, k, buf_thread(&b));
  }
  return sealed(web);
}

Value wp_idx(Value needle, Value xs) {
  WThread *t = thr_of(xs);
  for (size_t i = 0; i < t->len; i++)
    if (w_equal(thr_at(t, i), needle))
      return w_held(w_earth((int64_t)i));
  return w_stilled();
}

// nth is how an element is taken out of a Thread by position. A Thread is a
// strict array, so this is one load — but it is out of bounds for most indices
// most of the time, so it answers with a Hold rather than a value.
Value wp_nth(Value n, Value xs) {
  if (xs.tag == W_AIR) {
    WAir *a = air_of(xs);
    if (n.earth < 0)
      return w_stilled();
    size_t at = air_at(a, n.earth);
    // air_at answers the whole length when the text runs out first, which is
    // exactly the position that has no rune at it.
    if (at >= a->len)
      return w_stilled();
    return w_held(w_fire(air_rune(a, at)));
  }
  WThread *t = thr_of(xs);
  if (n.earth < 0 || (size_t)n.earth >= t->len)
    return w_stilled();
  return w_held(thr_at(t, n.earth));
}

Value wp_has(Value needle, Value xs) {
  WThread *t = thr_of(xs);
  for (size_t i = 0; i < t->len; i++)
    if (w_equal(thr_at(t, i), needle))
      return W_LIGHT;
  return W_SHADOW;
}

// glean is bend and heal in one pass: the elements a function could turn
// into something, with the ones it could not dropped. It is what converting a
// Thread of text into a Thread of Earths looks like — `lines | glean earth`.
Value wp_glean(Value f, Value xs) {
  WThread *t = thr_of(xs);
  Buf b = {0};
  for (size_t i = 0; i < t->len; i++) {
    Value h = call1(f, thr_at(t, i));
    if (w_is_held(h))
      buf_push(&b, w_hold_inner(h));
  }
  return buf_thread(&b);
}

// harvest is glean when a failure means the input was wrong rather than
// uninteresting: everything converted, or the first element that would not.
//
// `lines Source | glean earth` quietly skips a malformed line, which is right
// for scraping numbers out of prose and wrong for reading a file that is
// supposed to be all numbers. This one says which line.
Value wp_harvest(Value f, Value xs) {
  WThread *t = thr_of(xs);
  Buf b = {0};
  for (size_t i = 0; i < t->len; i++) {
    Value h = call1(f, thr_at(t, i));
    if (!w_is_held(h)) {
      Value one = thr_at(t, i);
      return w_data("Gentled", 1, &one, 1);
    }
    buf_push(&b, w_hold_inner(h));
  }
  Value woven = buf_thread(&b);
  return w_data("Woven", 0, &woven, 1);
}

// perms is every ordering of a Thread, in lexicographic order of position, by
// the usual swap-and-recurse. It is only ever called on something small — the
// count is n!, which passes ten million at eleven elements.
static void perms_into(Buf *out, Value *work, size_t n, size_t k) {
  if (k == n) {
    buf_push(out, w_thread_copy(work, n));
    return;
  }
  for (size_t i = k; i < n; i++) {
    Value t = work[k];
    work[k] = work[i];
    work[i] = t;
    perms_into(out, work, n, k + 1);
    t = work[k];
    work[k] = work[i];
    work[i] = t;
  }
}

Value wp_perms(Value xs) {
  WThread *t = thr_of(xs);
  Buf b = {0};
  if (t->len == 0) {
    buf_push(&b, w_thread_empty());
    return buf_thread(&b);
  }
  Value *work = (Value *)w_alloc(sizeof(Value) * t->len);
  for (size_t i = 0; i < t->len; i++)
    work[i] = thr_at(t, i);
  perms_into(&b, work, t->len, 0);
  return buf_thread(&b);
}

Value wp_contains(Value needle, Value text) {
  WAir *n = air_of(needle), *h = air_of(text);
  if (n->len == 0)
    return W_LIGHT;
  if (n->len > h->len)
    return W_SHADOW;
  for (size_t i = 0; i + n->len <= h->len; i++)
    if (memcmp(h->bytes + i, n->bytes, n->len) == 0)
      return W_LIGHT;
  return W_SHADOW;
}

// mark, marks and allmarks answer *where* a run of text begins, where
// `contains` answers only whether it does. Positions are counted in runes and
// not in bytes, so the answer can be handed straight to `take` and `drop`,
// which slice the same way.
//
// The three differ only in what happens after a match is found. `mark` stops
// with the first. `marks` resumes past the one it found, so matches never
// overlap — which is what `split` and `replace` already do, and what makes
// `marks n t | len` the count of how many of a run a text holds. `allmarks`
// resumes one rune along, so every place the run *sits* is reported whether or
// not an earlier match covered it: `allmarks "aa" "aaaa"` is `[0 1 2]` where
// `marks "aa" "aaaa"` is `[0 2]`.
//
// Which of the two you want is not a matter of taste. Counting how many times
// something appears in a line wants `marks`; finding every window that could
// start a match — a repeated run inside a longer one, a palindrome scan —
// wants `allmarks`, and would silently miss half of them with the other.
//
// An empty run marks nothing, in all three. `contains "" t` is vacuously
// Light, and this is a different question: these say where to cut, and there
// is nowhere to cut nothing. Answering "everywhere" would make a needle that
// came out of the input empty by accident into a Thread as long as the text.
typedef enum { MARK_FIRST, MARK_APART, MARK_ALL } MarkMode;

static void marks_into(PBuf *b, Value needle, Value text, MarkMode mode) {
  WAir *n = air_of(needle), *h = air_of(text);
  if (n->len == 0 || n->len > h->len)
    return;
  size_t i = 0;
  int64_t rune = 0; // the rune index of byte offset i, which is always a start
  while (i + n->len <= h->len) {
    size_t stop = i + 1;
    if (memcmp(h->bytes + i, n->bytes, n->len) == 0) {
      pbuf_push(b, w_earth(rune));
      if (mode == MARK_FIRST)
        return;
      if (mode == MARK_APART)
        stop = i + n->len;
    }
    // Step to the next rune boundary at or after stop, counting as it goes.
    while (i < stop) {
      i++;
      while (i < h->len && ((unsigned char)h->bytes[i] & 0xC0) == 0x80)
        i++;
      rune++;
    }
  }
}

Value wp_mark(Value needle, Value text) {
  PBuf b = {0};
  marks_into(&b, needle, text, MARK_FIRST);
  Value found = pbuf_thread(&b);
  return w_thread_len(found) == 0 ? w_stilled() : w_held(w_thread_at(found, 0));
}

Value wp_marks(Value needle, Value text) {
  PBuf b = {0};
  marks_into(&b, needle, text, MARK_APART);
  return pbuf_thread(&b);
}

Value wp_allmarks(Value needle, Value text) {
  PBuf b = {0};
  marks_into(&b, needle, text, MARK_ALL);
  return pbuf_thread(&b);
}

// ------------------------------------------------------------ regular expressions
//
// The machine only. Nothing here parses a pattern: `internal/regex` does that
// at compile time, when the pattern is still a literal in someone's source and
// a mistake in it can be pointed at. What arrives here is a program — a packed
// Thread of Earths — so a regex cannot fail at runtime the way it does
// everywhere else, because by the time it runs there is no syntax left in it.
//
// It is a backtracking machine, which is what captures want: `run` walks the
// program and the text together and calls itself at each `split`. That has the
// usual cost — a pattern built to make it backtrack will — and it is the right
// trade for input parsing, which is what this is for.

enum {
  RE_CHAR = 1, RE_ANY = 2, RE_CLASS = 3, RE_SPLIT = 4, RE_JMP = 5,
  RE_SAVE = 6, RE_MATCH = 7, RE_BOL = 8, RE_EOL = 9, RE_MARK = 10,
  RE_GUARD = 11,
};

// The header the compiler puts in front of the instructions: how many capture
// groups, and how many mark slots the loop guards need.
#define RE_HEADER 2

typedef struct {
  const int64_t *code;
  size_t codeLen;
  const WAir *text;
  size_t *save;  // 2 per group, plus 2 for the whole match
  size_t nsave;
  size_t *mark;
  int fuel;      // a ceiling on backtracking, so a pathological pattern stops
} ReRun;

// re_step is the byte width of the rune at i, and re_rune decodes it. Text is
// walked by rune so that `.` and a class mean one character rather than one
// byte, and so the positions handed back are the ones `take` and `drop` use.
static size_t re_step(const WAir *a, size_t i) {
  size_t n = 1;
  while (i + n < a->len && ((unsigned char)a->bytes[i + n] & 0xC0) == 0x80)
    n++;
  return n;
}

static uint32_t re_rune(const WAir *a, size_t i) {
  unsigned char c = (unsigned char)a->bytes[i];
  size_t n = re_step(a, i);
  uint32_t r = c;
  if (n == 2) r = c & 0x1F;
  else if (n == 3) r = c & 0x0F;
  else if (n == 4) r = c & 0x07;
  for (size_t k = 1; k < n; k++)
    r = (r << 6) | ((unsigned char)a->bytes[i + k] & 0x3F);
  return r;
}

static bool re_run(ReRun *m, size_t pc, size_t sp);

// re_class tests one rune against the ranges an instruction carries, and
// answers where the instruction ends.
static bool re_class(const int64_t *code, size_t pc, uint32_t r, size_t *next) {
  bool neg = code[pc + 1] != 0;
  int64_t pairs = code[pc + 2];
  bool in = false;
  for (int64_t i = 0; i < pairs; i++) {
    int64_t lo = code[pc + 3 + 2 * i], hi = code[pc + 4 + 2 * i];
    if ((int64_t)r >= lo && (int64_t)r <= hi) {
      in = true;
      break;
    }
  }
  *next = pc + 3 + 2 * (size_t)pairs;
  return in != neg;
}

static bool re_run(ReRun *m, size_t pc, size_t sp) {
  for (;;) {
    if (m->fuel-- <= 0)
      return false;
    switch (m->code[pc]) {
    case RE_CHAR:
      if (sp >= m->text->len || (int64_t)re_rune(m->text, sp) != m->code[pc + 1])
        return false;
      sp += re_step(m->text, sp);
      pc += 2;
      break;
    case RE_ANY:
      if (sp >= m->text->len || m->text->bytes[sp] == '\n')
        return false;
      sp += re_step(m->text, sp);
      pc += 1;
      break;
    case RE_CLASS: {
      if (sp >= m->text->len)
        return false;
      size_t next;
      if (!re_class(m->code, pc, re_rune(m->text, sp), &next))
        return false;
      sp += re_step(m->text, sp);
      pc = next;
      break;
    }
    case RE_SPLIT: {
      // The first branch is tried to the end before the second is touched,
      // which is what makes the machine greedy or lazy according to the order
      // the compiler put them in.
      if (re_run(m, (size_t)m->code[pc + 1], sp))
        return true;
      pc = (size_t)m->code[pc + 2];
      break;
    }
    case RE_JMP:
      pc = (size_t)m->code[pc + 1];
      break;
    case RE_SAVE: {
      // Restored on the way out, so a branch that fails leaves no trace of the
      // groups it had begun to fill.
      size_t slot = (size_t)m->code[pc + 1];
      size_t was = m->save[slot];
      m->save[slot] = sp;
      if (re_run(m, pc + 2, sp))
        return true;
      m->save[slot] = was;
      return false;
    }
    case RE_MARK: {
      size_t slot = (size_t)m->code[pc + 1];
      size_t was = m->mark[slot];
      m->mark[slot] = sp;
      if (re_run(m, pc + 2, sp))
        return true;
      m->mark[slot] = was;
      return false;
    }
    case RE_GUARD:
      // A repetition whose body matched nothing would go round for ever.
      if (sp == m->mark[(size_t)m->code[pc + 1]])
        return false;
      pc += 2;
      break;
    case RE_BOL:
      if (sp != 0)
        return false;
      pc += 1;
      break;
    case RE_EOL:
      if (sp != m->text->len)
        return false;
      pc += 1;
      break;
    case RE_MATCH:
      return true;
    default:
      return false;
    }
  }
}

// re_fuel is the ceiling on how many instructions one attempt may run. A
// backtracking machine has no other bound, and a program that stops answering
// is worse than one that answers no.
#define RE_FUEL 2000000

// re_first finds the leftmost match at or after `from`, filling in the saves.
// It answers the byte offset the match starts at, or SIZE_MAX for none.
static size_t re_first(const int64_t *code, size_t codeLen, const WAir *text,
                       size_t from, size_t *save, size_t nsave, size_t *mark) {
  for (size_t start = from;; start += re_step(text, start)) {
    for (size_t i = 0; i < nsave; i++)
      save[i] = SIZE_MAX;
    ReRun m = {code, codeLen, text, save, nsave, mark, RE_FUEL};
    if (re_run(&m, RE_HEADER, start))
      return save[0];
    if (start >= text->len)
      return SIZE_MAX;
  }
}

// re_groups turns the saved offsets into what a match answers: the whole match
// when the pattern captures nothing or once, and a Twine of that width when it
// captures more. The shape is decided at compile time from the same pattern, so
// this only has to agree with it.
static Value re_groups(const WAir *text, const size_t *save, int64_t groups) {
  if (groups == 0)
    return w_air(text->bytes + save[0], save[1] - save[0]);

  Value *out = (Value *)w_alloc(sizeof(Value) * (size_t)groups);
  for (int64_t g = 1; g <= groups; g++) {
    size_t lo = save[2 * g], hi = save[2 * g + 1];
    // A group inside a repetition that went round zero times never matched, and
    // answers the empty text rather than nothing: a Twine has no absent half.
    if (lo == SIZE_MAX || hi == SIZE_MAX || hi < lo)
      out[g - 1] = w_air("", 0);
    else
      out[g - 1] = w_air(text->bytes + lo, hi - lo);
  }
  if (groups == 1)
    return out[0];
  return w_twine_copy(out, (size_t)groups);
}

// re_open unpacks the program a call was given.
static const int64_t *re_open(Value prog, size_t *len, int64_t *groups, int64_t *marks) {
  WThread *t = thr_of(prog);
  static int64_t empty[RE_HEADER + 1] = {0, 0, RE_MATCH};
  if (t->len < RE_HEADER + 1 || !thr_is_packed(t)) {
    *len = RE_HEADER + 1;
    *groups = 0;
    *marks = 0;
    return empty;
  }
  *groups = t->raw[0];
  *marks = t->raw[1];
  *len = t->len;
  return t->raw;
}

Value wp_like(Value prog, Value text) {
  size_t codeLen;
  int64_t groups, marks;
  const int64_t *code = re_open(prog, &codeLen, &groups, &marks);
  WAir *a = air_of(text);
  size_t nsave = 2 * ((size_t)groups + 1);
  size_t *save = (size_t *)w_alloc(sizeof(size_t) * nsave);
  size_t *mark = (size_t *)w_alloc(sizeof(size_t) * ((size_t)marks + 1));
  return re_first(code, codeLen, a, 0, save, nsave, mark) == SIZE_MAX ? W_SHADOW : W_LIGHT;
}

Value wp_snare(Value prog, Value text) {
  size_t codeLen;
  int64_t groups, marks;
  const int64_t *code = re_open(prog, &codeLen, &groups, &marks);
  WAir *a = air_of(text);
  size_t nsave = 2 * ((size_t)groups + 1);
  size_t *save = (size_t *)w_alloc(sizeof(size_t) * nsave);
  size_t *mark = (size_t *)w_alloc(sizeof(size_t) * ((size_t)marks + 1));
  if (re_first(code, codeLen, a, 0, save, nsave, mark) == SIZE_MAX)
    return w_stilled();
  return w_held(re_groups(a, save, groups));
}

Value wp_snares(Value prog, Value text) {
  size_t codeLen;
  int64_t groups, marks;
  const int64_t *code = re_open(prog, &codeLen, &groups, &marks);
  WAir *a = air_of(text);
  size_t nsave = 2 * ((size_t)groups + 1);
  size_t *save = (size_t *)w_alloc(sizeof(size_t) * nsave);
  size_t *mark = (size_t *)w_alloc(sizeof(size_t) * ((size_t)marks + 1));

  Buf out = {0};
  size_t from = 0;
  while (from <= a->len) {
    if (re_first(code, codeLen, a, from, save, nsave, mark) == SIZE_MAX)
      break;
    buf_push(&out, re_groups(a, save, groups));
    // Past the match, and never nowhere: a pattern that matched nothing would
    // otherwise be found at the same place for ever.
    from = save[1] > save[0] ? save[1] : save[0] + (save[0] < a->len ? re_step(a, save[0]) : 1);
  }
  return buf_thread(&out);
}

// ------------------------------------------------- more sequence verbs


Value wp_second(Value xs) {
  WThread *t = thr_of(xs);
  return t->len > 1 ? w_held(thr_at(t, 1)) : w_stilled();
}

Value wp_none(Value p, Value xs) {
  WThread *t = thr_of(xs);
  for (size_t i = 0; i < t->len; i++)
    if (call1(p, thr_at(t, i)).spirit)
      return W_SHADOW;
  return W_LIGHT;
}

// enum pairs each element with its position, which is how most indexed loops
// are written without an index.
Value wp_enum(Value xs) {
  xs = elements(xs);
  WThread *t = thr_of(xs);
  Value *out = (Value *)w_alloc(sizeof(Value) * (t->len ? t->len : 1));
  for (size_t i = 0; i < t->len; i++) {
        Value pair0 = w_earth((int64_t)i), pair1 = thr_at(t, i);
    out[i] = w_twine2(pair0, pair1);
  }
  return w_thread(out, t->len);
}

// scan is braid keeping every intermediate, for running totals.
// scan is braid keeping every running total: one total per element, so it is
// a bend with a memory and composes as a pipeline stage does. The seed is
// where the running starts, not a total of its own, which is what makes
// `sums` exactly `scan add 0`.
Value wp_scan(Value f, Value seed, Value xs) {
  WThread *t = thr_of(xs);
  Buf b = {0};
  Value acc = seed;
  for (size_t i = 0; i < t->len; i++) {
    acc = call2(f, acc, thr_at(t, i));
    buf_push(&b, acc);
  }
  return buf_thread(&b);
}

// priors is scan with the starting value kept, so the result is one longer
// than the Thread. That is the shape a prefix sum wants: with the seed in
// front, the total over positions i..j is one subtraction, and the empty range
// needs no special case. `scan` leaves it out because running totals — `sums`,
// `prods` — want one per element.
Value wp_priors(Value f, Value seed, Value xs) {
  WThread *t = thr_of(xs);
  Buf b = {0};
  Value acc = seed;
  buf_push(&b, acc);
  for (size_t i = 0; i < t->len; i++) {
    acc = call2(f, acc, thr_at(t, i));
    buf_push(&b, acc);
  }
  return buf_thread(&b);
}

// dupe is the first element that has been seen before. It is a `seek` with a
// memory: the test is not about the element on its own, so no predicate can
// express it, and every Advent of Code cycle-detection puzzle wants it.
// dupe answers where the first repeat is, where that value was seen before,
// and what it is.
//
// The second position is free. The seen-set was a Circle, and a Circle is a Web
// whose values are all `Light`: the flat table's cell is two int64s either way,
// so the slot holding that constant can hold the position instead at no cost in
// memory and no extra probe. What it buys is the length of the cycle, which is
// what a program that detects one is nearly always after and which used to cost
// a second pass over a Thread this verb exists to walk once.
Value wp_dupe(Value xs) {
  WThread *t = thr_of(xs);
  Value seen = w_web_empty();
  for (size_t i = 0; i < t->len; i++) {
    Value x = thr_at(t, i), first;
    if (w_web_find(seen, x, &first)) {
      Value found[3] = {w_earth((int64_t)i), first, x};
      return w_held(w_twine_copy(found, 3));
    }
    seen = w_web_put_owned(seen, x, w_earth((int64_t)i));
  }
  return w_stilled();
}

// gentle is a braid that can stop. The step answers `Woven acc` to carry on
// or `Gentled answer` to end the fold there and then, and the fold answers
// whichever it ended on — `Woven` with the final accumulator if the Thread
// simply ran out.
Value wp_gentle(Value f, Value seed, Value xs) {
  WThread *t = thr_of(xs);
  Value acc = seed;
  for (size_t i = 0; i < t->len; i++) {
    Value step = call2(f, acc, thr_at(t, i));
    if (w_data_index(step) != 0)
      return step;
    acc = w_data_field(step, 0);
  }
  return w_data("Woven", 0, &acc, 1);
}

Value wp_top(Value n, Value xs) {
  Value sorted = wp_unwind(wp_sort(xs));
  return wp_take(n, sorted);
}

Value wp_bot(Value n, Value xs) { return wp_take(n, wp_sort(xs)); }

// pairs walks adjacent elements, which is what most "compare each line with
// the next" puzzles want.
Value wp_pairs(Value xs) {
  WThread *t = thr_of(xs);
  Buf b = {0};
  for (size_t i = 0; i + 1 < t->len; i++) {
        Value pair0 = thr_at(t, i), pair1 = thr_at(t, i + 1);
    buf_push(&b, w_twine2(pair0, pair1));
  }
  return buf_thread(&b);
}

// couples is every element with every element after it — the all-pairs both of
// Advent of Code 2025's two slowest programs wrote out longhand as a `span`
// inside a `spill`, because `combos 2` answers Threads where `pairs` and
// `cross` answer Twines and neither reached across the difference.
//
// A Twine is what the callers want: it destructures, and `former`/`latter`
// reach into it.
Value wp_couples(Value xs) {
  WThread *t = thr_of(xs);
  Buf b = {0};
  for (size_t i = 0; i + 1 < t->len; i++)
    for (size_t j = i + 1; j < t->len; j++) {
      Value pair[2] = {thr_at(t, i), thr_at(t, j)};
      buf_push(&b, w_twine_copy(pair, 2));
    }
  return buf_thread(&b);
}

// cross is the cartesian product of two Threads.
Value wp_cross(Value as, Value bs) {
  WThread *x = thr_of(as), *y = thr_of(bs);
  Buf b = {0};
  for (size_t i = 0; i < x->len; i++)
    for (size_t j = 0; j < y->len; j++) {
            Value pair0 = thr_at(x, i), pair1 = thr_at(y, j);
      buf_push(&b, w_twine2(pair0, pair1));
    }
  return buf_thread(&b);
}

// combos yields every n-element combination, in order.
static void combos_into(Buf *out, WThread *t, size_t n, size_t start, Buf *cur) {
  if (cur->len == n) {
    buf_push(out, w_thread_copy(cur->items, cur->len));
    return;
  }
  for (size_t i = start; i < t->len; i++) {
    Buf next = {0};
    for (size_t j = 0; j < cur->len; j++)
      buf_push(&next, cur->items[j]);
    buf_push(&next, thr_at(t, i));
    combos_into(out, t, n, i + 1, &next);
  }
}

Value wp_combos(Value n, Value xs) {
  WThread *t = thr_of(xs);
  int64_t k = n.earth;
  Buf out = {0};
  if (k < 0 || (size_t)k > t->len)
    return buf_thread(&out);
  Buf cur = {0};
  combos_into(&out, t, (size_t)k, 0, &cur);
  return buf_thread(&out);
}

// heal drops the Stilled entries and unwraps the rest, which is the usual
// shape after parsing a column of text.
Value wp_heal(Value xs) {
  WThread *t = thr_of(xs);
  Buf b = {0};
  for (size_t i = 0; i < t->len; i++)
    if (w_is_held(thr_at(t, i)))
      buf_push(&b, w_hold_inner(thr_at(t, i)));
  return buf_thread(&b);
}

Value wp_takewhile(Value p, Value xs) {
  WThread *t = thr_of(xs);
  size_t n = 0;
  while (n < t->len && call1(p, thr_at(t, n)).spirit)
    n++;
  return thr_window(t, 0, n);
}

Value wp_dropwhile(Value p, Value xs) {
  WThread *t = thr_of(xs);
  size_t n = 0;
  while (n < t->len && call1(p, thr_at(t, n)).spirit)
    n++;
  return thr_window(t, n, t->len - n);
}

// spill maps then flattens, for a step that yields several results.
Value wp_spill(Value f, Value xs) { return wp_unravel(wp_bend(f, xs)); }

// col takes one column out of a Thread of Threads.
static Value extreme_by(Value key, Value xs, int want) {
  WThread *t = thr_of(xs);
  if (t->len == 0)
    return w_stilled();
  Value best = thr_at(t, 0), bestKey = call1(key, best);
  for (size_t i = 1; i < t->len; i++) {
    Value k = call1(key, thr_at(t, i));
    if (w_compare(k, bestKey) * want > 0) {
      best = thr_at(t, i);
      bestKey = k;
    }
  }
  return w_held(best);
}

Value wp_maxby(Value key, Value xs) { return extreme_by(key, xs, 1); }
Value wp_minby(Value key, Value xs) { return extreme_by(key, xs, -1); }

// high and low are maxby and minby with the element as its own key, which is
// what anyone means nine times in ten. wantIdx asks for the position instead
// of the element: `maxby` then `idx` is two passes and answers the wrong one
// when the value repeats.
static Value extreme(Value xs, int want, bool wantIdx) {
  WThread *t = thr_of(xs);
  if (t->len == 0)
    return w_stilled();
  size_t at = 0;
  for (size_t i = 1; i < t->len; i++)
    if (w_compare(thr_at(t, i), thr_at(t, at)) * want > 0)
      at = i;
  return w_held(wantIdx ? w_earth((int64_t)at) : thr_at(t, at));
}

Value wp_high(Value xs) { return extreme(xs, 1, false); }
Value wp_low(Value xs) { return extreme(xs, -1, false); }
Value wp_highidx(Value xs) { return extreme(xs, 1, true); }
Value wp_lowidx(Value xs) { return extreme(xs, -1, true); }

// seekidx answers where `seek` would have found something. The test alone
// cannot say where it matched, and hunting for the value afterwards needs Eq
// and finds the wrong one when it repeats.
Value wp_seekidx(Value p, Value xs) {
  WThread *t = thr_of(xs);
  for (size_t i = 0; i < t->len; i++)
    if (call1(p, thr_at(t, i)).spirit)
      return w_held(w_earth((int64_t)i));
  return w_stilled();
}

// siftidx and idxs are the all-of-them twins of seekidx and idx. `seek` and
// `sift` are the only pair the language had both halves of; asking where
// rather than what left only the first half, and `enum` then `sift` then
// taking the former of each pair is three passes and a Twine per element for
// something one loop answers.
Value wp_siftidx(Value p, Value xs) {
  WThread *t = thr_of(xs);
  Buf b = {0};
  for (size_t i = 0; i < t->len; i++)
    if (call1(p, thr_at(t, i)).spirit)
      buf_push(&b, w_earth((int64_t)i));
  return buf_thread(&b);
}

Value wp_idxs(Value v, Value xs) {
  WThread *t = thr_of(xs);
  Buf b = {0};
  for (size_t i = 0; i < t->len; i++)
    if (w_equal(v, thr_at(t, i)))
      buf_push(&b, w_earth((int64_t)i));
  return buf_thread(&b);
}

// twist is mend for a value that depends on what is already there, which is
// most of them: `twist i inc counts` rather than reading, adding and writing
// back.
Value wp_twist(Value at, Value f, Value xs) {
  WThread *t = thr_of(xs);
  if (at.earth < 0 || (size_t)at.earth >= t->len)
    return xs;
  return wp_mend(at, call1(f, thr_at(t, at.earth)), xs);
}

// wp_twist_owned is twist on a Thread the compiler has proved is not shared;
// see wp_mend_owned.
Value wp_twist_owned(Value at, Value f, Value xs) {
  WThread *t = thr_of(xs);
  if (at.earth < 0 || (size_t)at.earth >= t->len)
    return xs;
  return wp_mend_owned(at, call1(f, thr_at(t, at.earth)), xs);
}

// ------------------------------------------------------------------ ranges
//
// A range is a Twine, inclusive at both ends, because that is how every input
// carrying one writes it: `2-4`, `6-8`. Nothing here is Earth-only except
// `width`, so a range of Waters — or of Fires, which is a range of letters —
// works the same way.

static Value range_lo(Value r) { return w_twine_at(r, 0); }
static Value range_hi(Value r) { return w_twine_at(r, 1); }

static Value make_range(Value lo, Value hi) {
  Value pair[2] = {lo, hi};
  return w_twine_copy(pair, 2);
}

static Value larger(Value a, Value b) { return w_compare(a, b) >= 0 ? a : b; }
static Value smaller(Value a, Value b) { return w_compare(a, b) <= 0 ? a : b; }

// Two inclusive ranges meet when neither ends before the other begins.
Value wp_overlaps(Value a, Value b) {
  return w_spirit(w_compare(range_lo(a), range_hi(b)) <= 0 &&
                  w_compare(range_lo(b), range_hi(a)) <= 0);
}

// The shared range, or Stilled — which is the whole reason both verbs exist,
// since a Twine cannot say "empty" and `overlaps` cannot say "how much".
Value wp_overlapping(Value a, Value b) {
  Value lo = larger(range_lo(a), range_lo(b));
  Value hi = smaller(range_hi(a), range_hi(b));
  if (w_compare(lo, hi) > 0)
    return w_stilled();
  return w_held(make_range(lo, hi));
}

Value wp_within(Value outer, Value inner) {
  return w_spirit(w_compare(range_lo(outer), range_lo(inner)) <= 0 &&
                  w_compare(range_hi(inner), range_hi(outer)) <= 0);
}

// The smallest range holding both. Gaps included: two ranges that do not meet
// still have one range around them, which is what a bounding box is.
Value wp_spanning(Value a, Value b) {
  return make_range(smaller(range_lo(a), range_lo(b)),
                    larger(range_hi(a), range_hi(b)));
}

Value wp_holding(Value r, Value v) {
  return w_spirit(w_compare(range_lo(r), v) <= 0 &&
                  w_compare(v, range_hi(r)) <= 0);
}

Value wp_width(Value r) {
  int64_t lo = range_lo(r).earth, hi = range_hi(r).earth;
  return w_earth(hi < lo ? 0 : hi - lo + 1);
}

// mesh is what the other range verbs could not say: they all take two ranges,
// and the thing every puzzle actually has is a Thread of them that overlap.
//
// Sorted by where they start, a range either reaches past the one being built —
// and extends it — or begins a new one. Ranges that merely touch are joined:
// these are Earths, so 1-3 and 4-6 leave nothing between them, and a caller who
// wanted them kept apart would not have asked for them merged.
// A range that ends before it begins holds nothing — `width` already says so —
// and is dropped rather than merged, which would spread it over its neighbours.
static int range_cmp(const void *a, const void *b) {
  int64_t la = range_lo(*(const Value *)a).earth;
  int64_t lb = range_lo(*(const Value *)b).earth;
  return la < lb ? -1 : la > lb ? 1 : 0;
}

Value wp_mesh(Value ranges) {
  WThread *t = thr_of(ranges);

  Buf live = {0};
  for (size_t i = 0; i < t->len; i++)
    if (range_lo(thr_at(t, i)).earth <= range_hi(thr_at(t, i)).earth)
      buf_push(&live, thr_at(t, i));
  if (live.len == 0)
    return buf_thread(&live);
  qsort(live.items, live.len, sizeof(Value), range_cmp);

  Buf out = {0};
  int64_t lo = range_lo(live.items[0]).earth;
  int64_t hi = range_hi(live.items[0]).earth;
  for (size_t i = 1; i < live.len; i++) {
    int64_t l = range_lo(live.items[i]).earth;
    int64_t h = range_hi(live.items[i]).earth;
    if (l > hi + 1) {
      buf_push(&out, make_range(w_earth(lo), w_earth(hi)));
      lo = l;
      hi = h;
    } else if (h > hi) {
      hi = h;
    }
  }
  buf_push(&out, make_range(w_earth(lo), w_earth(hi)));
  return buf_thread(&out);
}

// --------------------------------------------------------- more text verbs

// blocks splits on blank lines, which is how paragraph-shaped inputs arrive.
Value wp_blocks(Value text) {
  WAir *a = air_of(text);
  Buf b = {0};
  size_t start = 0;
  for (size_t i = 0; i + 1 < a->len; i++) {
    if (a->bytes[i] == '\n' && a->bytes[i + 1] == '\n') {
      buf_push(&b, w_air(a->bytes + start, i - start));
      i++;
      while (i + 1 < a->len && a->bytes[i + 1] == '\n')
        i++;
      start = i + 1;
    }
  }
  size_t end = a->len;
  while (end > start && a->bytes[end - 1] == '\n')
    end--;
  if (end > start)
    buf_push(&b, w_air(a->bytes + start, end - start));
  return buf_thread(&b);
}

static Value map_case(Value text, int upper) {
  WAir *a = air_of(text);
  char *out = (char *)w_alloc(a->len ? a->len : 1);
  for (size_t i = 0; i < a->len; i++) {
    unsigned char c = (unsigned char)a->bytes[i];
    out[i] = (char)(upper ? toupper(c) : tolower(c));
  }
  return w_air(out, a->len);
}

Value wp_upper(Value text) { return map_case(text, 1); }
Value wp_lower(Value text) { return map_case(text, 0); }

static Value pad(Value width, Value fill, Value text, int left) {
  WAir *a = air_of(text);
  int64_t want = width.earth;
  if (want <= 0 || (size_t)want <= a->len)
    return text;
  size_t extra = (size_t)want - a->len;
  char *out = (char *)w_alloc((size_t)want);
  if (left) {
    memset(out, (int)fill.fire, extra);
    memcpy(out + extra, a->bytes, a->len);
  } else {
    memcpy(out, a->bytes, a->len);
    memset(out + a->len, (int)fill.fire, extra);
  }
  return w_air(out, (size_t)want);
}

Value wp_padl(Value width, Value fill, Value text) { return pad(width, fill, text, 1); }
Value wp_padr(Value width, Value fill, Value text) { return pad(width, fill, text, 0); }

Value wp_starts(Value prefix, Value text) {
  WAir *p = air_of(prefix), *t = air_of(text);
  return w_spirit(p->len <= t->len && memcmp(t->bytes, p->bytes, p->len) == 0);
}

Value wp_ends(Value suffix, Value text) {
  WAir *s = air_of(suffix), *t = air_of(text);
  return w_spirit(s->len <= t->len &&
                  memcmp(t->bytes + t->len - s->len, s->bytes, s->len) == 0);
}

Value wp_cutstart(Value prefix, Value text) {
  if (!wp_starts(prefix, text).spirit)
    return text;
  WAir *p = air_of(prefix), *t = air_of(text);
  return w_air(t->bytes + p->len, t->len - p->len);
}

Value wp_cutend(Value suffix, Value text) {
  if (!wp_ends(suffix, text).spirit)
    return text;
  WAir *s = air_of(suffix), *t = air_of(text);
  return w_air(t->bytes, t->len - s->len);
}

Value wp_replace(Value needle, Value with, Value text) {
  WAir *n = air_of(needle), *w = air_of(with), *t = air_of(text);
  if (n->len == 0)
    return text;
  Buf parts = {0};
  size_t start = 0;
  for (size_t i = 0; i + n->len <= t->len;) {
    if (memcmp(t->bytes + i, n->bytes, n->len) == 0) {
      buf_push(&parts, w_air(t->bytes + start, i - start));
      buf_push(&parts, w_air(w->bytes, w->len));
      i += n->len;
      start = i;
    } else {
      i++;
    }
  }
  buf_push(&parts, w_air(t->bytes + start, t->len - start));
  return wp_join(w_air("", 0), buf_thread(&parts));
}

// delve takes a line apart against a shape.
//
// `{}` stands for a run to keep and everything else has to match exactly, so
// `delve "Game {}: {}" line` answers `Held ["11", "3 blue, 4 red"]` — or
// `Stilled`, because a line that does not have the shape you said is a thing
// worth noticing rather than a thing to guess at.
//
// A run stops at the first place the text after it appears, and the shape has
// to account for the whole line: a trailing `{}` is how you say "and the rest".
// That leaves one thing unsayable, a literal `{}` in the input, which no Advent
// of Code line has ever contained, and it buys a shape with nothing to escape.

// hole reports whether the shape has `{}` at i.
static bool hole_at(const char *p, size_t n, size_t i) {
  return i + 1 < n && p[i] == '{' && p[i + 1] == '}';
}

// find_from is the first place needle appears in text at or after from.
static bool find_from(const char *s, size_t sn, size_t from, const char *needle,
                      size_t nn, size_t *at) {
  if (nn == 0) {
    *at = from;
    return true;
  }
  for (size_t i = from; i + nn <= sn; i++) {
    if (memcmp(s + i, needle, nn) == 0) {
      *at = i;
      return true;
    }
  }
  return false;
}

Value wp_delve(Value shape, Value text) {
  WAir *sh = air_of(shape), *t = air_of(text);
  const char *p = sh->bytes, *s = t->bytes;
  size_t pn = sh->len, sn = t->len;

  Buf out = {0};
  size_t pi = 0, si = 0, start = 0;
  bool waiting = false; // a run has begun and is looking for its end

  while (pi < pn) {
    if (hole_at(p, pn, pi)) {
      // Two runs with nothing between them: the first can only be empty.
      if (waiting)
        buf_push(&out, w_air(s + start, 0));
      waiting = true;
      start = si;
      pi += 2;
      continue;
    }

    size_t lit = pi;
    while (pi < pn && !hole_at(p, pn, pi))
      pi++;
    size_t litn = pi - lit;

    if (!waiting) {
      // No run is open, so this has to match where we stand.
      if (sn - si < litn || memcmp(s + si, p + lit, litn) != 0)
        return w_stilled();
      si += litn;
      continue;
    }

    size_t at;
    if (pi == pn) {
      // The shape ends here, so this literal has to be the end of the line
      // too, and the run is everything before it.
      if (sn - si < litn || memcmp(s + sn - litn, p + lit, litn) != 0)
        return w_stilled();
      at = sn - litn;
    } else if (!find_from(s, sn, si, p + lit, litn, &at)) {
      return w_stilled();
    }
    buf_push(&out, w_air(s + start, at - start));
    si = at + litn;
    waiting = false;
  }

  if (waiting) {
    buf_push(&out, w_air(s + start, sn - start));
    si = sn;
  }
  if (si != sn)
    return w_stilled(); // the shape ran out before the line did
  return w_held(buf_thread(&out));
}

Value wp_ord(Value c) { return w_earth((int64_t)c.fire); }
Value wp_spark(Value n) { return w_fire((uint32_t)n.earth); }

// digit is the value of a decimal Fire, which is what a grid of numbers or a
// run of digits needs. `ord c | sub _ 48` is the same thing written out, and
// wrong for everything that is not a digit.
Value wp_digit(Value c) {
  if (c.fire < '0' || c.fire > '9')
    return w_stilled();
  return w_held(w_earth((int64_t)(c.fire - '0')));
}

// repeat lays a Thread or some text end to end n times. `copies` is the other
// question — n of the same *element* — and `copies n xs | unravel` was how this
// had to be written for a Thread, which builds the outer Thread only to throw
// it away.
Value wp_repeat(Value n, Value xs) {
  int64_t k = n.earth < 0 ? 0 : n.earth;
  if (xs.tag == W_AIR) {
    WAir *a = air_of(xs);
    size_t total = a->len * (size_t)k;
    char *out = (char *)w_alloc(total ? total : 1);
    for (int64_t i = 0; i < k; i++)
      memcpy(out + a->len * (size_t)i, a->bytes, a->len);
    return w_air(out, total);
  }
  WThread *t = thr_of(xs);
  size_t total = t->len * (size_t)k;
  Value *out = (Value *)w_alloc(sizeof(Value) * (total ? total : 1));
  Value *elems = thr_boxed(t);
  for (int64_t i = 0; i < k; i++)
    memcpy(out + t->len * (size_t)i, elems, sizeof(Value) * t->len);
  return w_thread(out, total);
}

// -------------------------------------------------------- more number verbs

Value wp_sign(Value n) {
  if (n.tag == W_WATER)
    return w_earth(n.water < 0 ? -1 : (n.water > 0 ? 1 : 0));
  return w_earth(n.earth < 0 ? -1 : (n.earth > 0 ? 1 : 0));
}

Value wp_sqrt(Value n) { return w_water(sqrt(as_d(n))); }
Value wp_cbrt(Value n) { return w_water(cbrt(as_d(n))); }
Value wp_ceil(Value n) { return w_earth((int64_t)ceil(as_d(n))); }
Value wp_floor(Value n) { return w_earth((int64_t)floor(as_d(n))); }
Value wp_round(Value n) { return w_earth((int64_t)llround(as_d(n))); }

Value wp_clamp(Value lo, Value hi, Value x) {
  if (w_compare(x, lo) < 0)
    return lo;
  if (w_compare(x, hi) > 0)
    return hi;
  return x;
}

Value wp_pow(Value base, Value exp) {
  if (base.tag == W_WATER || exp.tag == W_WATER)
    return w_water(pow(as_d(base), as_d(exp)));
  int64_t r = 1, b = base.earth, e = exp.earth;
  if (e < 0)
    return w_water(pow((double)b, (double)e));
  while (e) {
    if (e & 1)
      r *= b;
    b *= b;
    e >>= 1;
  }
  return w_earth(r);
}

Value wp_bor(Value a, Value b) { return w_earth(a.earth | b.earth); }
Value wp_band(Value a, Value b) { return w_earth(a.earth & b.earth); }
Value wp_bxor(Value a, Value b) { return w_earth(a.earth ^ b.earth); }
Value wp_bnot(Value a) { return w_earth(~a.earth); }
Value wp_shl(Value n, Value x) { return w_earth(x.earth << n.earth); }
Value wp_shr(Value n, Value x) { return w_earth(x.earth >> n.earth); }

// base and unbase are the two halves of writing a number in something other
// than ten. This used to be `bin`, which wrote base two and had no reading half
// at all — so a puzzle that handed you binary could print it and never read it
// back. Neither half is harder to write for any base than for two.
//
// Digits above nine are lower-case letters, and `unbase` accepts either case.
// A base outside 2..36 answers "0" and Stilled rather than guessing.
static const char base_digits[] = "0123456789abcdefghijklmnopqrstuvwxyz";

Value wp_base(Value b, Value n) {
  int64_t radix = b.earth;
  if (radix < 2 || radix > 36)
    return w_air_cstr("0");

  char tmp[66];
  int i = 65;
  bool negative = n.earth < 0;
  // Read as unsigned so that the most negative Earth does not overflow when
  // its sign is taken off.
  uint64_t v = negative ? (uint64_t)(-(n.earth + 1)) + 1 : (uint64_t)n.earth;
  if (v == 0)
    return w_air_cstr("0");
  while (v) {
    tmp[--i] = base_digits[v % (uint64_t)radix];
    v /= (uint64_t)radix;
  }
  if (negative)
    tmp[--i] = '-';

  size_t len = (size_t)(65 - i);
  char *out = (char *)w_alloc(len);
  memcpy(out, tmp + i, len);
  return w_air(out, len);
}

Value wp_unbase(Value b, Value text) {
  int64_t radix = b.earth;
  if (radix < 2 || radix > 36)
    return w_stilled();

  WAir *a = air_of(text);
  size_t i = 0;
  while (i < a->len && isspace((unsigned char)a->bytes[i]))
    i++;
  bool negative = i < a->len && a->bytes[i] == '-';
  if (negative || (i < a->len && a->bytes[i] == '+'))
    i++;

  int64_t acc = 0;
  size_t digits = 0;
  for (; i < a->len; i++) {
    unsigned char c = (unsigned char)a->bytes[i];
    int d;
    if (c >= '0' && c <= '9')
      d = c - '0';
    else if (c >= 'a' && c <= 'z')
      d = c - 'a' + 10;
    else if (c >= 'A' && c <= 'Z')
      d = c - 'A' + 10;
    else
      return w_stilled(); // anything that is not a digit at all
    if (d >= radix)
      return w_stilled(); // a digit this base does not have
    acc = acc * radix + d;
    digits++;
  }
  if (digits == 0)
    return w_stilled();
  return w_held(w_earth(negative ? -acc : acc));
}

// ------------------------------------------------------------- Knot vectors
//
// A Knot is a pair of numbers and a program treats it as a vector, but until
// now there was no way to say so: adding a step to a position meant taking both
// Knots apart, adding the halves and building a third, which is four names for
// one idea and the most-written boilerplate in any grid program.

// shift adds one Knot to another. `shift d k` is k moved by d, so `dirs4 |
// bend (shift _ here)` is the four neighbours of a place whether or not they
// are on the grid — which is the half `around4` does not answer.
Value wp_shift(Value d, Value k) {
  return w_knot_make((int64_t)k.knot.row + d.knot.row,
                     (int64_t)k.knot.col + d.knot.col);
}

// kscale multiplies a Knot by a number, which is what turns a direction into a
// distance: `kscale 3 dir | shift _ here` is three steps that way, and the
// antinode puzzles are that and nothing else.
Value wp_kscale(Value n, Value k) {
  return w_knot_make(n.earth * k.knot.row, n.earth * k.knot.col);
}

// extent is the bounding box of a sparse set of Knots, top-left and
// bottom-right, or Stilled when there are none.
//
// It is the bridge back to a `Pattern`. A world that grows in every direction
// cannot be a Pattern, which is dense and bounded, so it is kept as a
// `Circle Knot` — and then loses `nb8`, `around8` and every other verb that
// wants a grid. `extent` says how big the grid would have to be, which is what
// `warp` needs to build one.
Value wp_extent(Value ks) {
  WThread *t = thr_of(ks);
  if (t->len == 0)
    return w_stilled();
  Value first = thr_at(t, 0);
  int64_t lor = first.knot.row, hir = first.knot.row;
  int64_t loc = first.knot.col, hic = first.knot.col;
  for (size_t i = 1; i < t->len; i++) {
    Value k = thr_at(t, i);
    if (k.knot.row < lor)
      lor = k.knot.row;
    if (k.knot.row > hir)
      hir = k.knot.row;
    if (k.knot.col < loc)
      loc = k.knot.col;
    if (k.knot.col > hic)
      hic = k.knot.col;
  }
    Value pair0 = w_knot_make(lor, loc), pair1 = w_knot_make(hir, hic);
  return w_held(w_twine2(pair0, pair1));
}

// turns hands back every way a sparse shape can be set down: the four rotations
// and their mirrors, each slid so its first cell in reading order sits on the
// origin, with the repeats dropped. A shape with a symmetry therefore answers
// with fewer than eight, and each of them is a canonical form, so two shapes
// are the same shape exactly when their `turns` share a member.
//
// `spin` and `mirror` do this for a Pattern. This is the sparse case, where a
// shape is a handful of cells and the rectangle around it would be mostly
// holes — a present, a tile, a polyomino.
//
// Anchoring on the first cell in reading order rather than on the bounding box
// is what makes a placement a single offset: the cell the shape is laid against
// is the cell it starts at. Columns to the left of that one come back negative,
// which is the caller's business and not a thing the verb should hide.
static Value turn_knot(Value k, int t) {
  int64_t r = k.knot.row, c = k.knot.col;
  if (t & 4)
    c = -c; // mirrored left to right, then turned like the rest
  switch (t & 3) {
  case 0:
    return w_knot_make(r, c);
  case 1:
    return w_knot_make(c, -r); // a quarter turn clockwise
  case 2:
    return w_knot_make(-r, -c);
  default:
    return w_knot_make(-c, r);
  }
}

// Reading order, spelled out rather than left to Ord, since it is the whole
// definition of where a shape's first cell is.
static int knot_reading(const void *a, const void *b) {
  const Value *x = (const Value *)a, *y = (const Value *)b;
  if (x->knot.row != y->knot.row)
    return x->knot.row < y->knot.row ? -1 : 1;
  if (x->knot.col != y->knot.col)
    return x->knot.col < y->knot.col ? -1 : 1;
  return 0;
}

Value wp_turns(Value ks) {
  WThread *t = thr_of(ks);
  size_t n = t->len;
  size_t sz = sizeof(Value) * (n ? n : 1);
  Value *kept[8];
  size_t nkept = 0;
  for (int turn = 0; turn < 8; turn++) {
    Value *cur = (Value *)w_alloc(sz);
    for (size_t i = 0; i < n; i++)
      cur[i] = turn_knot(thr_at(t, i), turn);
    if (n) {
      qsort(cur, n, sizeof(Value), knot_reading);
      int64_t br = cur[0].knot.row, bc = cur[0].knot.col;
      for (size_t i = 0; i < n; i++)
        cur[i] = w_knot_make(cur[i].knot.row - br, cur[i].knot.col - bc);
    }
    bool seen = false;
    for (size_t j = 0; j < nkept && !seen; j++) {
      seen = true;
      for (size_t i = 0; i < n && seen; i++)
        seen = kept[j][i].knot.row == cur[i].knot.row &&
               kept[j][i].knot.col == cur[i].knot.col;
    }
    if (seen)
      w_free(cur, sz);
    else
      kept[nkept++] = cur;
  }
  Buf out = {0};
  for (size_t j = 0; j < nkept; j++)
    buf_push(&out, w_thread(kept[j], n));
  return buf_thread(&out);
}

// mdist is the Manhattan distance, the metric most grid puzzles measure in.
Value wp_mdist(Value a, Value b) {
  int64_t dr = (int64_t)a.knot.row - b.knot.row;
  int64_t dc = (int64_t)a.knot.col - b.knot.col;
  return w_earth((dr < 0 ? -dr : dr) + (dc < 0 ? -dc : dc));
}

// ---------------------------------------------------------- more grid verbs

Value wp_inb(Value g, Value k) { return w_spirit(in_bounds(pat_of(g), k)); }

Value wp_shape(Value g) {
  WPattern *p = pat_of(g);
    Value pair0 = w_earth((int64_t)p->rows), pair1 = w_earth((int64_t)p->cols);
  return w_twine2(pair0, pair1);
}

static Value dirs(bool diagonals) {
  static const int dr[8] = {-1, 1, 0, 0, -1, -1, 1, 1};
  static const int dc[8] = {0, 0, -1, 1, -1, 1, -1, 1};
  int n = diagonals ? 8 : 4;
  Value *out = (Value *)w_alloc(sizeof(Value) * (size_t)n);
  for (int i = 0; i < n; i++)
    out[i] = w_knot_make(dr[i], dc[i]);
  return w_thread(out, (size_t)n);
}

Value wp_dirs4(void) { return dirs(false); }
Value wp_dirs8(void) { return dirs(true); }

// around gives the neighbouring coordinates rather than their contents, which
// is what a search needs.
static Value around(Value g, Value k, bool diagonals) {
  static const int dr[8] = {-1, 1, 0, 0, -1, -1, 1, 1};
  static const int dc[8] = {0, 0, -1, 1, -1, 1, -1, 1};
  WPattern *p = pat_of(g);
  Buf b = {0};
  int n = diagonals ? 8 : 4;
  for (int i = 0; i < n; i++) {
    Value nk = w_knot_make(k.knot.row + dr[i], k.knot.col + dc[i]);
    if (in_bounds(p, nk))
      buf_push(&b, nk);
  }
  return buf_thread(&b);
}

Value wp_around4(Value g, Value k) { return around(g, k, false); }
Value wp_around8(Value g, Value k) { return around(g, k, true); }

// ----------------------------------------------------- more Web/Circle verbs

Value wp_mapvals(Value f, Value web) {
  Value ps = w_web_pairs(web);
  WThread *t = thr_of(ps);
  Value out = w_web_empty();
  for (size_t i = 0; i < t->len; i++)
    out = w_web_put_owned(out, w_twine_at(thr_at(t, i), 0), call1(f, w_twine_at(thr_at(t, i), 1)));
  return sealed(out);
}

Value wp_union(Value a, Value b) {
  Value ks = w_web_keys(b);
  WThread *t = thr_of(ks);
  Value out = a;
  for (size_t i = 0; i < t->len; i++)
    out = w_web_put_owned(out, thr_at(t, i), W_LIGHT);
  return sealed(out);
}

Value wp_inter(Value a, Value b) {
  Value ks = w_web_keys(a);
  WThread *t = thr_of(ks);
  Value out = w_circle_empty();
  for (size_t i = 0; i < t->len; i++)
    if (w_web_has(b, thr_at(t, i)))
      out = w_web_put_owned(out, thr_at(t, i), W_LIGHT);
  return sealed(out);
}

Value wp_diff(Value a, Value b) {
  Value ks = w_web_keys(a);
  WThread *t = thr_of(ks);
  Value out = w_circle_empty();
  for (size_t i = 0; i < t->len; i++)
    if (!w_web_has(b, thr_at(t, i)))
      out = w_web_put_owned(out, thr_at(t, i), W_LIGHT);
  return sealed(out);
}

// covers is the containment `union`, `inter` and `diff` were missing. The
// ranges have `within`; the sets had three ways to combine two Circles and no
// way to ask whether one already held the other.
Value wp_covers(Value outer, Value inner) {
  Value ks = w_web_keys(inner);
  WThread *t = thr_of(ks);
  for (size_t i = 0; i < t->len; i++)
    if (!w_web_has(outer, thr_at(t, i)))
      return W_SHADOW;
  return W_LIGHT;
}

Value wp_pi(void) { return w_water(3.14159265358979323846); }
Value wp_e(void) { return w_water(2.71828182845904523536); }
Value wp_inf(void) { return w_water(INFINITY); }

// The Water that is not a number, and the two questions about it.
//
// `isnan` exists because a comparison cannot ask: NaN is the one value that is
// not equal to itself, so `eq nan x` is Shadow even when x *is* nan. Every
// other "is it this value" question in the language is `eq`, and this is the
// one place that does not work — which is exactly why the verb has to be there.
//
// NaN arrives from IEEE rather than from a mistake: `div 0.0 0.0`, `sqrt` of a
// negative, `log` of a negative. Dividing an Earth by zero answers zero (§12.1)
// and a Water follows IEEE, so these are the values that reach a program.
Value wp_nan(void) { return w_water(NAN); }
Value wp_isnan(Value n) { return w_spirit(isnan(n.water)); }
Value wp_isinf(Value n) { return w_spirit(isinf(n.water) != 0); }

// The logarithms. `log` is natural; `log2` and `log10` are the two that answer
// a question anyone actually has — how many bits, how many digits — and are
// computed directly rather than by dividing, which is both faster and exact at
// the powers.
//
// Zero answers -inf and a negative answers nan, which is IEEE and is why
// `isnan` is next door.
Value wp_log(Value n) { return w_water(log(as_d(n))); }
Value wp_log2(Value n) { return w_water(log2(as_d(n))); }
Value wp_log10(Value n) { return w_water(log10(as_d(n))); }

// -------------------------------------------------- running another language
//
// `rask`, `crust` and `domain` hand a program written in one of the author's
// other languages to that language's own interpreter and answer what it
// printed. They exist because those three already solve the puzzles Weave is
// for, and reaching one from the other beats porting a solution twice.
//
// None of the three binaries is shipped with Weave and none is looked for at
// build time: a program that calls one of these is a program that says the
// tool is installed, and the answer when it is not is a `Gentled` saying so
// rather than a compile error on a machine that was never going to run it.
//
// All three read a *file*, not standard input, and dispatch on its extension —
// so the source is written to a temporary directory of its own, along with the
// input to feed it and a place for whatever it says on stderr. The directory
// goes away whatever happens, including when the tool fails.
//
// This is the first thing in the runtime that leaves the process, and it is a
// deliberate hole in the purity everything else rests on: two calls with the
// same argument may answer differently, because the program on the other end is
// somebody else's.
//
// What that means in practice was measured rather than assumed. Two separate
// calls really do run the tool twice — nothing folds them together. But a
// *top-level value* is a memoised accessor, so `answer is rask src Source` read
// three times runs the tool once; and `remember` over a function that calls one
// of these caches it exactly as it caches anything else, three calls to one run.
// Neither is a special case for these verbs, and neither is worth forbidding:
// running an expensive solver once and keeping the answer is the reason someone
// reaches for either. It is only worth knowing, which is why it is written down
// here and in the verb notes.

// lang_temp_dir makes a directory for one run. The caller frees the path.
static char *lang_temp_dir(void) {
  const char *base = getenv("TMPDIR");
  if (!base || !*base)
    base = "/tmp";
  size_t n = strlen(base) + 32;
  char *dir = (char *)malloc(n);
  if (!dir)
    return NULL;
  snprintf(dir, n, "%s/weave-lang-XXXXXX", base);
  if (!mkdtemp(dir)) {
    free(dir);
    return NULL;
  }
  return dir;
}

// lang_write puts one Air in a file, and reports whether it got there whole.
static bool lang_write(const char *path, Value text) {
  WAir *a = air_of(text);
  FILE *f = fopen(path, "wb");
  if (!f)
    return false;
  bool ok = a->len == 0 || fwrite(a->bytes, 1, a->len, f) == a->len;
  return fclose(f) == 0 && ok;
}

// lang_slurp reads a whole file into a freshly allocated buffer. It answers
// NULL only when the file cannot be opened; an empty file is an empty string.
static char *lang_slurp(const char *path, size_t *len) {
  FILE *f = fopen(path, "rb");
  if (!f)
    return NULL;
  size_t cap = 4096, n = 0;
  char *buf = (char *)malloc(cap);
  if (!buf) {
    fclose(f);
    return NULL;
  }
  for (;;) {
    if (n == cap) {
      size_t grown = cap * 2;
      char *bigger = (char *)realloc(buf, grown);
      if (!bigger) {
        free(buf);
        fclose(f);
        return NULL;
      }
      buf = bigger;
      cap = grown;
    }
    size_t got = fread(buf + n, 1, cap - n, f);
    n += got;
    if (got == 0)
      break;
  }
  fclose(f);
  *len = n;
  return buf;
}

// lang_gentle is the failure answer: a Weaving carrying one line of why.
//
// The message is malloc'd rather than built on the stack because `w_air` takes
// the pointer it is given and does not copy — the same contract `w_source`
// relies on. A stack buffer here handed back an Air pointing at a dead frame,
// which read as whatever the next call left behind.
static Value lang_gentle(const char *fmt, ...) {
  size_t cap = 1024;
  char *msg = (char *)malloc(cap);
  if (!msg)
    w_fail("out of memory reporting why another language could not be run");
  va_list ap;
  va_start(ap, fmt);
  int n = vsnprintf(msg, cap, fmt, ap);
  va_end(ap);
  size_t len = n < 0 ? 0 : ((size_t)n < cap ? (size_t)n : cap - 1);
  Value one = w_air(msg, len);
  return w_data("Gentled", 1, &one, 1);
}

// lang_run is the whole of the three verbs below. `argv0` is the binary and
// `verb` the subcommand it wants before the file, or "" when it takes the file
// bare; `ext` is the extension it dispatches on.
static Value lang_run(const char *argv0, const char *verb, const char *ext,
                      Value src, Value input) {
  char *dir = lang_temp_dir();
  if (!dir)
    return lang_gentle("could not make a temporary directory to run `%s` in", argv0);

  size_t n = strlen(dir) + 32;
  char *prog = (char *)malloc(n), *in = (char *)malloc(n), *err = (char *)malloc(n);
  char *cmd = (char *)malloc(strlen(dir) * 3 + 128);
  Value out;
  if (!prog || !in || !err || !cmd) {
    out = lang_gentle("out of memory preparing to run `%s`", argv0);
    goto done;
  }
  snprintf(prog, n, "%s/program.%s", dir, ext);
  snprintf(in, n, "%s/input", dir);
  snprintf(err, n, "%s/stderr", dir);

  if (!lang_write(prog, src) || !lang_write(in, input)) {
    out = lang_gentle("could not write the program to run `%s` on", argv0);
    goto done;
  }

  // Every path here was made by mkdtemp and holds no quote or space, so the
  // single quotes below are enough. Nothing the Weave program wrote reaches
  // the shell — the source went into a file.
  if (*verb)
    sprintf(cmd, "%s %s '%s' < '%s' 2> '%s'", argv0, verb, prog, in, err);
  else
    sprintf(cmd, "%s '%s' < '%s' 2> '%s'", argv0, prog, in, err);

  FILE *pipe = popen(cmd, "r");
  if (!pipe) {
    out = lang_gentle("could not start a shell to run `%s`", argv0);
    goto done;
  }
  size_t cap = 4096, got = 0;
  char *buf = (char *)malloc(cap);
  if (!buf) {
    pclose(pipe);
    out = lang_gentle("out of memory reading what `%s` printed", argv0);
    goto done;
  }
  for (;;) {
    if (got == cap) {
      size_t grown = cap * 2;
      char *bigger = (char *)realloc(buf, grown);
      if (!bigger) {
        free(buf);
        pclose(pipe);
        out = lang_gentle("out of memory reading what `%s` printed", argv0);
        goto done;
      }
      buf = bigger;
      cap = grown;
    }
    size_t r = fread(buf + got, 1, cap - got, pipe);
    got += r;
    if (r == 0)
      break;
  }
  int status = pclose(pipe);

  if (status != 0) {
    size_t elen = 0;
    char *emsg = lang_slurp(err, &elen);
    // 127 is what a shell answers for a command it could not find, and it is
    // the one failure worth naming: the tool is not installed, which is a
    // different problem from the program being wrong.
    if (WIFEXITED(status) && WEXITSTATUS(status) == 127) {
      out = lang_gentle("`%s` is not installed, or is not on PATH", argv0);
    } else if (emsg && elen > 0) {
      // Trimmed to one screenful: a compiler's whole output is not a reason.
      if (elen > 600)
        elen = 600;
      out = lang_gentle("`%s` failed: %.*s", argv0, (int)elen, emsg);
    } else {
      out = lang_gentle("`%s` failed, and said nothing about why", argv0);
    }
    free(emsg);
    free(buf);
    goto done;
  }

  // w_air takes the buffer, exactly as w_source does with the one it read
  // stdin into, so it is not freed here.
  Value one = w_air(buf, got);
  out = w_data("Woven", 0, &one, 1);

done:
  if (prog)
    remove(prog);
  if (in)
    remove(in);
  if (err)
    remove(err);
  rmdir(dir);
  free(prog);
  free(in);
  free(err);
  free(cmd);
  free(dir);
  return out;
}

Value wp_rask(Value src, Value input) {
  return lang_run("rask", "", "rask", src, input);
}

Value wp_crust(Value src, Value input) {
  return lang_run("crust", "run", "crust", src, input);
}

Value wp_domain(Value src, Value input) {
  return lang_run("domain", "run", "domain", src, input);
}

// ------------------------------------------------------ verbs from 2015
//
// Each of these was written out by hand in an Advent of Code 2015 solution
// before it was a verb, which is the test a verb has to pass here.

// empty is `eq 0 (len xs)` for anything with a length.
Value wp_empty(Value xs) { return w_spirit(wp_len(xs).earth == 0); }

// same is the function that changes nothing, for a verb that wants a function
// when nothing should change: `strands same digits`.
Value wp_same(Value x) { return x; }

// choices is every way to take one element from each Thread, the first
// Thread's choice varying slowest. One Thread is its elements each alone; no
// Threads is the one empty choice.
Value wp_choices(Value xss) {
  WThread *outer = thr_of(xss);
  Buf acc = {0};
  buf_push(&acc, w_thread_empty());
  for (size_t k = 0; k < outer->len; k++) {
    WThread *options = thr_of(thr_at(outer, k));
    Buf next = {0};
    for (size_t i = 0; i < acc.len; i++) {
      WThread *so_far = thr_of(acc.items[i]);
      for (size_t j = 0; j < options->len; j++) {
        Value *items = (Value *)w_alloc(sizeof(Value) * (so_far->len + 1));
        for (size_t m = 0; m < so_far->len; m++)
          items[m] = thr_at(so_far, m);
        items[so_far->len] = thr_at(options, j);
        buf_push(&next, w_thread(items, so_far->len + 1));
      }
    }
    acc = next;
  }
  return buf_thread(&acc);
}

// factors is a number's prime factors, smallest first, each as often as it
// divides. Below 2 there are none. Trial division by 2 and then the odd
// numbers, which stops at the square root of what is left.
static size_t factor_into(int64_t n, int64_t *out) {
  size_t k = 0;
  if (n < 2)
    return 0;
  while (n % 2 == 0) {
    out[k++] = 2;
    n /= 2;
  }
  for (int64_t d = 3; d <= n / d; d += 2) {
    while (n % d == 0) {
      out[k++] = d;
      n /= d;
    }
  }
  if (n > 1)
    out[k++] = n;
  return k;
}

Value wp_factors(Value v) {
  int64_t fs[64];
  size_t k = factor_into(v.earth, fs);
  Buf b = {0};
  for (size_t i = 0; i < k; i++)
    buf_push(&b, w_earth(fs[i]));
  return buf_thread(&b);
}

static int cmp_i64(const void *a, const void *b) {
  int64_t x = *(const int64_t *)a, y = *(const int64_t *)b;
  return (x > y) - (x < y);
}

// divisors is every number that divides n, smallest first, built from the
// prime factors: a run of k equal factors p offers 1, p, ... p^k, and each
// divisor takes one power from every run. Below 1 there are none.
Value wp_divisors(Value v) {
  Buf b = {0};
  if (v.earth < 1)
    return buf_thread(&b);
  int64_t fs[64];
  size_t k = factor_into(v.earth, fs);
  size_t cap = 1, len = 1;
  int64_t *ds = (int64_t *)malloc(sizeof(int64_t) * 4096);
  cap = 4096;
  ds[0] = 1;
  for (size_t i = 0; i < k;) {
    int64_t p = fs[i];
    size_t run = 0;
    while (i < k && fs[i] == p) {
      run++;
      i++;
    }
    size_t base = len;
    int64_t power = 1;
    for (size_t r = 0; r < run; r++) {
      power *= p;
      for (size_t j = 0; j < base; j++) {
        if (len == cap) {
          cap *= 2;
          ds = (int64_t *)realloc(ds, sizeof(int64_t) * cap);
        }
        ds[len++] = ds[j] * power;
      }
    }
  }
  qsort(ds, len, sizeof(int64_t), cmp_i64);
  for (size_t i = 0; i < len; i++)
    buf_push(&b, w_earth(ds[i]));
  free(ds);
  return buf_thread(&b);
}

Value wp_sin(Value x) { return w_water(sin(as_d(x))); }
Value wp_cos(Value x) { return w_water(cos(as_d(x))); }
Value wp_tan(Value x) { return w_water(tan(as_d(x))); }

// md5 is RFC 1321, over the text's bytes, answered as 32 lower-case hex
// digits. Advent of Code asks for it in four puzzles across 2015 and 2016, and
// written in Weave it ran at a hundred and fifty thousand hashes a second.
static const uint32_t MD5_K[64] = {
    0xd76aa478, 0xe8c7b756, 0x242070db, 0xc1bdceee, 0xf57c0faf, 0x4787c62a, 0xa8304613, 0xfd469501,
    0x698098d8, 0x8b44f7af, 0xffff5bb1, 0x895cd7be, 0x6b901122, 0xfd987193, 0xa679438e, 0x49b40821,
    0xf61e2562, 0xc040b340, 0x265e5a51, 0xe9b6c7aa, 0xd62f105d, 0x02441453, 0xd8a1e681, 0xe7d3fbc8,
    0x21e1cde6, 0xc33707d6, 0xf4d50d87, 0x455a14ed, 0xa9e3e905, 0xfcefa3f8, 0x676f02d9, 0x8d2a4c8a,
    0xfffa3942, 0x8771f681, 0x6d9d6122, 0xfde5380c, 0xa4beea44, 0x4bdecfa9, 0xf6bb4b60, 0xbebfbc70,
    0x289b7ec6, 0xeaa127fa, 0xd4ef3085, 0x04881d05, 0xd9d4d039, 0xe6db99e5, 0x1fa27cf8, 0xc4ac5665,
    0xf4292244, 0x432aff97, 0xab9423a7, 0xfc93a039, 0x655b59c3, 0x8f0ccc92, 0xffeff47d, 0x85845dd1,
    0x6fa87e4f, 0xfe2ce6e0, 0xa3014314, 0x4e0811a1, 0xf7537e82, 0xbd3af235, 0x2ad7d2bb, 0xeb86d391};
static const uint8_t MD5_R[64] = {7, 12, 17, 22, 7, 12, 17, 22, 7, 12, 17, 22, 7, 12, 17, 22,
                                  5, 9,  14, 20, 5, 9,  14, 20, 5, 9,  14, 20, 5, 9,  14, 20,
                                  4, 11, 16, 23, 4, 11, 16, 23, 4, 11, 16, 23, 4, 11, 16, 23,
                                  6, 10, 15, 21, 6, 10, 15, 21, 6, 10, 15, 21, 6, 10, 15, 21};

static void md5_block(uint32_t h[4], const uint8_t *p) {
  uint32_t w[16];
  for (int i = 0; i < 16; i++)
    w[i] = (uint32_t)p[4 * i] | (uint32_t)p[4 * i + 1] << 8 | (uint32_t)p[4 * i + 2] << 16 |
           (uint32_t)p[4 * i + 3] << 24;
  uint32_t a = h[0], b = h[1], c = h[2], d = h[3];
  for (int i = 0; i < 64; i++) {
    uint32_t f;
    int g;
    if (i < 16) {
      f = (b & c) | (~b & d);
      g = i;
    } else if (i < 32) {
      f = (d & b) | (~d & c);
      g = (5 * i + 1) % 16;
    } else if (i < 48) {
      f = b ^ c ^ d;
      g = (3 * i + 5) % 16;
    } else {
      f = c ^ (b | ~d);
      g = (7 * i) % 16;
    }
    uint32_t t = d;
    d = c;
    c = b;
    uint32_t x = a + f + MD5_K[i] + w[g];
    b = b + ((x << MD5_R[i]) | (x >> (32 - MD5_R[i])));
    a = t;
  }
  h[0] += a;
  h[1] += b;
  h[2] += c;
  h[3] += d;
}

Value wp_md5(Value text) {
  WAir *s = (WAir *)text.obj;
  const uint8_t *msg = (const uint8_t *)s->bytes;
  size_t n = s->len;
  uint32_t h[4] = {0x67452301, 0xefcdab89, 0x98badcfe, 0x10325476};
  size_t whole = n / 64;
  for (size_t i = 0; i < whole; i++)
    md5_block(h, msg + 64 * i);
  // The tail: what is left, a one bit, zeros, and the length in bits.
  uint8_t tail[128] = {0};
  size_t left = n - 64 * whole;
  memcpy(tail, msg + 64 * whole, left);
  tail[left] = 0x80;
  size_t blocks = left + 1 + 8 <= 64 ? 1 : 2;
  uint64_t bits = (uint64_t)n * 8;
  for (int i = 0; i < 8; i++)
    tail[64 * blocks - 8 + i] = (uint8_t)(bits >> (8 * i));
  for (size_t i = 0; i < blocks; i++)
    md5_block(h, tail + 64 * i);
  static const char hex[] = "0123456789abcdef";
  char *out = (char *)w_alloc(33);
  for (int i = 0; i < 16; i++) {
    uint8_t byte = (uint8_t)(h[i / 4] >> (8 * (i % 4)));
    out[2 * i] = hex[byte >> 4];
    out[2 * i + 1] = hex[byte & 15];
  }
  out[32] = 0;
  return w_air(out, 32);
}
