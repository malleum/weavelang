// weave.h — the runtime for compiled Weave programs.
//
// Values are 16 bytes: a tag plus either an immediate (the unboxed Powers —
// Earth, Water, Fire, Spirit) or a pointer to a heap object. Heap objects are
// immutable once built, which is what lets the generated code share them
// freely.
//
// Memory: this runtime bump-allocates from an arena and does not collect.
// Weave programs are batch jobs over one input, so an arena is both the fastest
// thing available and by far the simplest thing to get right. What it does do
// is reuse: the places that *know* a block is dead — a buffer that has just
// outgrown its array, a trie node an owned insert has just replaced, a hash
// table a grow has just rehashed out of — hand it back with w_free, and the
// next allocation of that size takes it. See the free lists in weave.c.

#ifndef WEAVE_H
#define WEAVE_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

// ------------------------------------------------------------------- values

typedef enum {
  W_EARTH = 0, // int64
  W_WATER,     // double
  W_FIRE,      // rune
  W_SPIRIT,    // bool
  W_AIR,       // text
  W_THREAD,    // sequence
  W_HOLD,      // Held x / Stilled
  W_TWINE,
  W_CLOSURE,
  W_PATTERN, // grid
  W_KNOT,    // grid coordinate
  W_WEB,     // map
  W_CIRCLE,  // set
  W_TAVEREN, // priority queue
  W_LINK,    // disjoint sets: who is joined to whom
  W_DATA,    // a constructor of a declared sum type
} WTag;

typedef struct WObj WObj;

// A tag, four bytes that used to be padding, and eight bytes of payload.
//
// The middle four are what `Hold` is built on. A `Held` of an immediate keeps
// the value where it stands and puts the inner tag in `aux`, so `cell g k |
// otherwise 0` — which is most of how Advent of Code reads a grid — allocates
// nothing at all. Only a `Held` of something already on the heap needs a WHold.
// Nothing else reads `aux`, and the struct is the same sixteen bytes it was.
typedef struct {
  uint32_t tag;
  uint32_t aux;
  union {
    int64_t earth;
    double water;
    uint32_t fire;
    bool spirit;
    WObj *obj;
    struct {
      int32_t row, col;
    } knot;
  };
} Value;

// The two values of `aux` that are not an inner tag.
#define W_HOLD_NONE 0xFFFFFFFFu  // Stilled
#define W_HOLD_BOXED 0xFFFFFFFEu // Held, and the inner value is in a WHold

// Object header. `rc` currently records only whether an object is uniquely
// owned, which is what in-place updates need; a full reference count fits the
// same field when the allocator grows one.
struct WObj {
  uint32_t rc;
  uint32_t kind;
};

// The two states of WObj.rc.
#define W_SHARED 0
#define W_OWNED 1

typedef struct {
  WObj obj;
  size_t len;
  const char *bytes;
  // A digest of the bytes, worked out the first time the text is hashed and 0
  // until then. Text never changes once made, so it never goes stale. See
  // hash_value in collections.c.
  uint64_t hash;
} WAir;

// A Thread has two layouts, and thr_at is what makes that invisible.
//
// The ordinary one is an array of Values: sixteen bytes an element, a tag and a
// payload apiece, which is what a Thread of anything at all needs. The packed
// one drops the tags — every element of a `Thread Earth` has the same one — and
// keeps the payloads alone, eight bytes each, with the tag they share held in
// `obj.kind`. A parsed Advent of Code input is millions of Earths, and half of
// what it costs is the same four bytes written over and over.
//
// `elems == NULL` is what says which: a packed Thread has `raw` instead. The
// header pays nothing for the second pointer — twenty-four bytes rounded up to
// the allocator's thirty-two left eight going spare — and `obj.kind` was
// written in a dozen places and read in none.
//
// Everything reads one element through thr_at and writes one through thr_put.
// The field is `elems` and not `items` for exactly one reason: so that the C
// compiler finds any place that forgets. The handful of verbs that want the
// whole array at once — a weld, a sort, a rotate — ask thr_boxed for it, which
// unpacks the Thread in place and leaves it ordinary from then on.
typedef struct {
  WObj obj;
  size_t len;
  Value *elems; // NULL when packed
  int64_t *raw; // the shared-tag payloads, when packed
} WThread;

// What a packed Thread keeps in obj.kind: the tag its elements share, and
// whether the payloads are its own or another Thread's. `take`, `drop` and the
// rest hand back a window on their source's storage rather than copying it, so
// a packed Thread is not always the one that allocated what it points at.
#define W_THR_TAG 0xFFu
#define W_THR_BORROWED 0x100u

// thr_is_packed and thr_tag are how a verb asks which layout it was handed
// without reaching into the header itself. A verb that can build its answer
// packed asks these first and takes the other branch; one that cannot asks
// thr_boxed and forgets there were ever two.
static inline bool thr_is_packed(const WThread *t) { return t->elems == NULL; }
static inline uint32_t thr_tag(const WThread *t) { return t->obj.kind & W_THR_TAG; }

// thr_boxed hands back a Thread's elements as an ordinary array, unpacking it
// first if it has to. The unpack is once per Thread and not once per call: it
// replaces the packed storage, so a Thread that meets a bulk verb goes back to
// being what it would have been all along.
Value *thr_boxed(WThread *t);

// thr_window is a Thread over part of another one's storage, in whichever
// layout that one has. It is what keeps a packed Thread packed through the
// verbs that only ever narrow it: unpacking to take a window would undo the
// producer's work and cost half again as much as never packing at all.
Value thr_window(WThread *t, size_t at, size_t len);

// A Twine keeps its elements inline, and packs them when it can.
//
// It used to be a header and a pointer to an array, which is two allocations
// and 64 bytes for a pair: 32 for the header once the allocator rounds it up,
// and 32 more for two Values. Inline it is one allocation of 48; packed, when
// both halves are Earths, it is 32. Advent of Code 2024 day 22 is nineteen
// million of them.
//
// The elements follow the header. `obj.kind` says in which form:
//
//   W_TWINE                  `len` Values follow
//   W_TWINE | W_TWN_PACKED   `len` payloads follow, every one an Earth
//
// The same bargain the Thread makes, against a different header, and read the
// same way — through w_twine_at and nothing else.
typedef struct {
  WObj obj;
  size_t len;
} WTwine;

#define W_TWN_PACKED 0x100u

static inline Value w_twine_at(Value v, size_t i) {
  WTwine *t = (WTwine *)v.obj;
  if (t->obj.kind & W_TWN_PACKED) {
    Value e;
    e.tag = W_EARTH;
    e.aux = 0;
    e.earth = ((const int64_t *)(t + 1))[i];
    return e;
  }
  return ((const Value *)(t + 1))[i];
}

static inline size_t w_twine_len(Value v) { return ((WTwine *)v.obj)->len; }

// w_twine2 is the pair, which is nearly every Twine there is: two arguments
// rather than an array the caller had to allocate first.
Value w_twine2(Value a, Value b);

typedef struct {
  WObj obj;
  Value inner;
} WHold;

// WData is a value of a sum type the program declares. `index` is the
// constructor's position in its declaration, which is what patterns test and
// what gives the type its ordering; `name` points at a string literal in the
// generated code, so rendering costs nothing to carry.
typedef struct {
  WObj obj;
  const char *name;
  uint32_t index;
  uint32_t nfields;
  Value *fields;
} WData;

typedef struct {
  WObj obj;
  size_t rows, cols;
  Value *cells; // row-major, rows*cols entries
} WPattern;

// WLink is who is joined to whom: a disjoint-set forest over the values it was
// built from. `slots` and `nodes` are fixed once and shared by every Link
// derived from this one, because binding never changes which values exist —
// only `parent` and `rank` are copied when a shared Link is bound.
typedef struct {
  WObj obj;
  Value slots;     // Web from a node to its position, built once
  Value *nodes;    // the distinct nodes, in the order they were given
  int32_t *parent; // position -> the position it answers to
  int32_t *rank;
  size_t len;
} WLink;

typedef struct WClosure WClosure;
typedef Value (*WFn)(Value *env, Value *args);

struct WClosure {
  WObj obj;
  WFn fn;
  int32_t arity; // how many arguments fn needs
  int32_t nargs; // how many have been supplied so far
  int32_t nenv;  // captured values, stored before the arguments
  Value *slots;  // nenv captures, then arity argument slots
};

// thr_at reads one element. It is the only way anything reads one.
//
// The branch is the whole cost of the packed layout, and it is the cheapest
// kind there is: every read of a given Thread takes the same arm, so a loop
// over one predicts perfectly after the first turn.
static inline Value thr_at(const WThread *t, size_t i) {
  if (t->elems != NULL)
    return t->elems[i];
  Value v;
  v.tag = t->obj.kind & W_THR_TAG;
  v.aux = 0;
  v.earth = t->raw[i];
  return v;
}

// thr_put writes one, which only a builder does — a Thread is immutable to the
// program, and the places that call this are filling an array they have just
// allocated or writing through one they own.
//
// A packed Thread can only hold the one tag, so a write of anything else has to
// unpack it first. That is `mend`ing a Text into a Thread of Earths, which is
// not a thing a typed program does; the check is here because thr_put must be
// safe rather than because it is ever taken.
static inline void thr_put(WThread *t, size_t i, Value v) {
  if (t->elems == NULL) {
    if (v.tag == (t->obj.kind & W_THR_TAG)) {
      t->raw[i] = v.earth;
      return;
    }
    thr_boxed(t);
  }
  t->elems[i] = v;
}

// ---------------------------------------------------------------- immediates

static inline Value w_earth(int64_t n) {
  Value v;
  v.tag = W_EARTH;
  v.earth = n;
  return v;
}
static inline Value w_water(double d) {
  Value v;
  v.tag = W_WATER;
  v.water = d;
  return v;
}
static inline Value w_fire(uint32_t r) {
  Value v;
  v.tag = W_FIRE;
  v.fire = r;
  return v;
}
static inline Value w_spirit(bool b) {
  Value v;
  v.tag = W_SPIRIT;
  v.spirit = b;
  return v;
}
static inline Value w_knot_make(int64_t row, int64_t col) {
  Value v;
  v.tag = W_KNOT;
  v.knot.row = (int32_t)row;
  v.knot.col = (int32_t)col;
  return v;
}

#define W_LIGHT w_spirit(true)
#define W_SHADOW w_spirit(false)

// ------------------------------------------------------------------ memory

// Allocation is a bump pointer with free lists in front of it, and the whole
// fast path is here rather than in weave.c: it is a handful of instructions,
// and a program that allocates per element spends more on the call than on the
// work. See weave.c for what happens when neither has room.
#define W_SMALL_CLASSES 512
extern void *w_small[W_SMALL_CLASSES];
extern char *w_bump, *w_bump_end;
// The serial the arena is up to, bumped once per chunk taken from the OS. A
// region whose turn took no chunk needs none of w_release_slow's work; see
// w_release below.
extern uint64_t w_serial, w_frees;
void *w_alloc_slow(size_t bytes);

static inline void *w_alloc_impl(size_t bytes) {
  bytes = (bytes + 15) & ~(size_t)15; // keep 16-byte alignment
  if (bytes == 0)
    bytes = 16;
  size_t words = bytes >> 4;
  if (words < W_SMALL_CLASSES) {
    void *p = w_small[words];
    if (p) {
      w_small[words] = *(void **)p;
      return p;
    }
    if ((size_t)(w_bump_end - w_bump) >= bytes) {
      void *p = w_bump;
      w_bump += bytes;
      return p;
    }
  }
  return w_alloc_slow(bytes);
}

// A place the arena had got to, and everything needed to put it back there.
// Handing the storage of a whole loop turn back at once is what lets a
// backtracking search forget the branches it abandons; see w_release in
// weave.c, and regions.go in the compiler for when that is allowed.
typedef struct {
  struct Chunk *chunk;
  char *bump, *bump_end;
  uint64_t serial, frees;
} WMark;

extern struct Chunk *w_chunk;
void w_release_slow(WMark m);

// Five loads and a struct return, taken once per turn. Out of line it cost more
// than the loop body of a search that allocates on few of its turns, so both
// halves of a region live here.
static inline WMark w_mark(void) {
  WMark m;
  m.chunk = w_chunk;
  m.bump = w_bump;
  m.bump_end = w_bump_end;
  m.serial = w_serial;
  m.frees = w_frees;
  return m;
}

// w_release puts the bump pointer back where the mark found it.
//
// The fast path is the one a loop takes almost every turn: if no chunk has been
// taken from the OS since the mark, no chunk can need giving back, and if
// nothing has been freed the size-class lists cannot hold anything inside the
// region. Both are a counter compare, and what is left is two stores.
//
// This matters more than it looks. The slow path walks the whole chunk list,
// which on a large heap is long, and a search calls this once per node — day 12
// releases fifteen million times and allocates on almost none of them.
static inline void w_release(WMark m) {
  if (w_serial == m.serial && w_frees == m.frees) {
    w_bump = m.bump;
    w_bump_end = m.bump_end;
    return;
  }
  w_release_slow(m);
}

// ------------------------------------------------------------ evacuation
//
// A region can only forget a turn when nothing the turn built survives it, and
// a loop that carries a collection breaks that by definition: the Thread the
// next turn reads is one this turn built. Evacuation is what lets such a loop
// forget its turns anyway. At a jump, what the loop is about to carry is copied
// out of the region into a staging block of its own; then the region is
// released, and the block the previous copy lived in is freed. Only what is
// actually carried survives, and it is copied only as far as it is new: a
// pointer into storage older than the loop is kept as it is, so a persistent
// Web updated each turn copies the few nodes the turn made, not the map.
//
// Copying is not free, so it is amortised the way a copying collector is: a
// loop evacuates only once its region has grown to twice what the last copy
// came to, and so copies no more than a constant times what it allocates. See
// regions.go in the compiler for which loops are compiled this way.
typedef struct WEvacBlock {
  struct WEvacBlock *next;
  size_t cap, used;
  char *data;
} WEvacBlock;

typedef struct {
  WEvacBlock *gen; // where the copies of the value now carried live
  WEvacBlock *old; // the generation being copied out of, freed after
  // The region's storage for this evacuation, as sorted address spans.
  char **lo, **hi;
  size_t nspans, capspans;
  // Forwarding: what has already been copied, and where to.
  const void **from;
  void **to;
  size_t fwdcap, fwdlen;
  size_t base;   // what the arena held from the OS when the last copy ended
  size_t copied; // what the last copy came to
  size_t staged; // bytes in the current generation
} WEvac;

void w_evac_init(WEvac *e);
bool w_evac_due(WEvac *e);
void w_evac_begin(WEvac *e, WMark m);
Value w_evac(WEvac *e, Value v);
void w_evac_end(WEvac *e);
// For the collections, whose layouts live in collections.c.
bool w_evac_moves(WEvac *e, const void *p);
void *w_evac_alloc(WEvac *e, size_t bytes);
void *w_evac_seen(WEvac *e, const void *p);
void w_evac_note(WEvac *e, const void *from, void *to);
Value w_evac_map(WEvac *e, Value v);
Value w_evac_heap(WEvac *e, Value v);

// w_free hands a block back for the next allocation of the same size to reuse.
// Only call it where nothing else can reach the block. See weave.c.
void w_free_impl(void *p, size_t bytes);
void w_init(void);

// Accounting. The arena bump-allocates out of megabyte chunks, so a heap
// profiler sees one `malloc` charged to whichever call happened to exhaust the
// previous chunk and nothing at all about what went in it. `weave build -tally`
// compiles a build that keeps its own books instead: every live block is
// recorded against the source line that asked for it, and the breakdown at the
// high-water mark is printed to stderr when the program ends. It is a debugging
// build — the bookkeeping costs more than the allocation does. See tally.c.
//
// Redirecting the two entry points here is what makes it free when it is off,
// and is why the real ones are named `_impl`.
// A few things are too big or too long-lived to want the arena's free lists and
// go straight to malloc — the flat tables behind a Web, a memo's slots. They
// carry a size at the free so the tally can see them too.
#ifdef WEAVE_TALLY
void *w_alloc_at(const char *where, size_t bytes);
void w_free_at(const char *where, void *p, size_t bytes);
void *w_raw_alloc_at(const char *where, size_t bytes);
void w_raw_free_at(void *p, size_t bytes);
void w_tally_shrink(void *p, size_t from, size_t to);
void w_tally_chunk(size_t bytes);
void w_tally_start(void);
#define W_AT__(f, l) f ":" #l
#define W_AT_(f, l) W_AT__(f, l)
#define w_alloc(bytes) w_alloc_at(W_AT_(__FILE__, __LINE__), (bytes))
#define w_free(p, bytes) w_free_at(W_AT_(__FILE__, __LINE__), (p), (bytes))
#define w_raw_alloc(bytes) w_raw_alloc_at(W_AT_(__FILE__, __LINE__), (bytes))
#define w_raw_free(p, bytes) w_raw_free_at((p), (bytes))
#else
#define w_alloc(bytes) w_alloc_impl(bytes)
#define w_free(p, bytes) w_free_impl((p), (bytes))
#define w_raw_alloc(bytes) malloc(bytes)
#define w_raw_free(p, bytes) ((void)(bytes), free(p))
#endif

// -------------------------------------------------------------------- text

Value w_air(const char *bytes, size_t len);
Value w_air_cstr(const char *s);
Value w_source(void); // the program input, read from stdin

// ------------------------------------------------------------------ threads

// w_thread adopts items: the caller must have allocated them with w_alloc, and
// the Thread then shares that memory. Generated code holds its literals in C
// locals instead, so it uses w_thread_copy, which takes its own arena copy and
// is safe once the frame is gone.
Value w_thread(Value *items, size_t len);
Value w_thread_copy(const Value *items, size_t len);

// w_thread_packed adopts an array of payloads that all carry the tag `elem` —
// one of the Powers that lives in the Value itself, W_THR_BORROWED added when
// the payloads belong to another Thread. It is how a verb that knows what it is
// producing — `earths` reading an input, above all — builds a Thread at eight
// bytes to the element.
Value w_thread_packed(int64_t *raw, size_t len, uint32_t elem);
// w_thread_packed_fit is w_thread_fit for one of those: it hands the doubling
// slack back before sealing the buffer.
Value w_thread_packed_fit(int64_t *raw, size_t len, size_t cap, uint32_t elem);

// w_regrow reallocates an arena buffer, copying the first n values across, and
// hands the old one back to the free list. A fused loop over an endless `flow`
// has no length to size against, so it collects into a buffer that doubles.
Value *w_regrow(Value *items, size_t n, size_t cap);
// w_regrow_packed is the same for a fused loop collecting into a packed Thread.
int64_t *w_regrow_packed(int64_t *raw, size_t n, size_t cap);

// w_thread_fit adopts a buffer that has room to spare, handing the unused tail
// back to the allocator at its own size so a later request can match it.
Value w_thread_fit(Value *items, size_t len, size_t cap);

Value w_thread_empty(void);
// w_thread_release gives a Thread's storage back. Generated code calls it where
// the compiler has proved the Thread cannot outlive the call that built it; the
// elements are left alone, since they may.
void w_thread_release(Value t);

// Reading a Thread is a load, and a fused loop does it once or twice per
// element, so it has to be inline: left as calls these were 6% of one
// benchmark, all of it call overhead around a single dereference.
static inline size_t w_thread_len(Value t) { return ((WThread *)t.obj)->len; }
static inline Value w_thread_at(Value t, size_t i) {
  return thr_at(((WThread *)t.obj), i);
}

// --------------------------------------------------------------------- hold

// A Held keeps its value where it stands, with the inner tag moved aside into
// `aux`. The payload is eight bytes either way — an `int64` or a pointer — so
// what fits is not a question of size, and `aux` is read by nothing but the
// Hold machinery itself.
//
// There is exactly one thing that cannot be flattened: a Held of a Held. The
// inner one is already using `aux` for *its* inner tag, and there is only one
// such field, so that case keeps a WHold and everything else does not. That
// includes every heap value — a Thread, a Web, some text — which is what makes
// `nth i xs else 0` free: `nth` used to allocate a WHold per element read out
// of a Thread of Threads, six million of them in Advent of Code 2025 day 8.
//
// Both forms are read back through w_hold_inner, and neither is distinguishable
// from inside the language.
static inline bool w_hold_fits(uint32_t tag) { return tag != W_HOLD; }

Value w_held_boxed(Value inner); // the WHold case, out of line

static inline Value w_held(Value inner) {
  if (w_hold_fits(inner.tag)) {
    Value v = inner;
    v.aux = inner.tag;
    v.tag = W_HOLD;
    return v;
  }
  return w_held_boxed(inner);
}

static inline Value w_stilled(void) {
  Value v;
  v.tag = W_HOLD;
  v.aux = W_HOLD_NONE;
  v.obj = NULL;
  return v;
}

static inline bool w_is_held(Value v) { return v.aux != W_HOLD_NONE; }

// w_is_immediate reports whether a value is carried entirely in the Value, with
// no pointer into the heap: an Earth, a Water, a Fire, a Spirit or a Knot. A
// loop whose parameter has a type variable for a type asks this at every jump,
// since only the value can say what it is. See regions.go.
static inline bool w_is_immediate(Value v) {
  return v.tag <= W_SPIRIT || v.tag == W_KNOT;
}

Value w_hold_inner(Value v);

// --------------------------------------------------------------------- data

// w_data takes its own copy of fields, so generated code can pass a C local.
Value w_data(const char *name, uint32_t index, const Value *fields, size_t n);

static inline uint32_t w_data_index(Value v) { return ((WData *)v.obj)->index; }
static inline Value w_data_field(Value v, size_t i) {
  return ((WData *)v.obj)->fields[i];
}

// -------------------------------------------------------------------- tuple

// w_twine_copy is the general one: it copies into the Twine's own storage, so
// the caller keeps whatever array it was building in.
Value w_twine_copy(const Value *items, size_t len);

// ------------------------------------------------------------------ closure

Value w_closure(WFn fn, int arity, Value *env, int nenv);
// w_closure_value wraps a statically built closure. A function that captures
// nothing makes the same closure every time, and `w_apply` copies before it
// writes, so generated code declares one at file scope and points at it rather
// than allocating a fresh pair of blocks per call.
static inline Value w_closure_value(WClosure *c) {
  Value v;
  v.tag = W_CLOSURE;
  v.obj = &c->obj;
  return v;
}
// w_thread_value wraps a statically built Thread the same way, which is how a
// compiled regular expression reaches the runtime: the program is an array of
// instructions at file scope, and the Thread around it is a header pointing at
// it. Nothing ever writes through one — it is W_SHARED, so an update copies —
// and nothing allocates per call.
static inline Value w_thread_value(WThread *t) {
  Value v;
  v.tag = W_THREAD;
  v.obj = &t->obj;
  return v;
}

void w_closure_env(Value v, const Value *env, int nenv);
Value w_apply(Value f, Value arg);
Value w_call(Value f, Value *args, int n);

// w_call1 and w_call2 are the shapes fused loops need. They inline the
// saturated-closure fast path so a call inside a loop is an indirect jump with
// no allocation, falling back to w_call for partially applied functions.
static inline Value w_call1(Value f, Value a) {
  if (f.tag == W_CLOSURE) {
    WClosure *c = (WClosure *)f.obj;
    if (c->nargs == 0 && c->arity == 1)
      return c->fn(c->slots, &a);
  }
  return w_call(f, &a, 1);
}

static inline Value w_call2(Value f, Value a, Value b) {
  Value args[2];
  args[0] = a;
  args[1] = b;
  if (f.tag == W_CLOSURE) {
    WClosure *c = (WClosure *)f.obj;
    if (c->nargs == 0 && c->arity == 2)
      return c->fn(c->slots, args);
  }
  return w_call(f, args, 2);
}

// -------------------------------------------------------------- collections

// Web and Circle are hash array mapped tries; Taveren is a leftist heap. See
// collections.c. A Circle is a Web whose values are ignored, so the two share
// one implementation.
uint64_t w_hash(Value v);

Value w_web_empty(void);
Value w_circle_empty(void);
Value w_web_put(Value web, Value key, Value val);
// See collections.c: `put` for a map the compiler has proved is not shared.
Value w_web_put_owned(Value web, Value key, Value val);
// w_web_reserve gives an empty map room for n entries and hands it back owned,
// so a fold that knows its length does not rehash its way up from sixteen.
Value w_web_reserve(Value web, size_t n);
Value w_web_forget(Value web, Value key);
Value w_web_forget_owned(Value web, Value key);
Value w_web_get(Value web, Value key);
bool w_web_has(Value web, Value key);
// w_web_find is w_web_has that also hands over what it found, for a caller that
// wants the value and has no use for the Hold w_web_get would wrap it in.
bool w_web_find(Value web, Value key, Value *out);
size_t w_web_size(Value web);
Value w_web_keys(Value web);
Value w_web_vals(Value web);
Value w_web_pairs(Value web);
bool w_web_equal(Value a, Value b);
// w_web_entries is `items` for a fused loop: the keys and the values as two
// parallel arrays in the same order, so no Twine is built for a pair that is
// about to be taken apart. Returns how many there are.
size_t w_web_entries(Value web, Value **keys, Value **vals);

// The table behind `remember`: private to one definition, never copied, never
// pruned, so it is a plain open-addressed table probed from the argument array
// rather than a Web. See collections.c.
typedef struct WMemo WMemo;
WMemo *w_memo_new(int arity);
bool w_memo_get(WMemo *m, const Value *args, Value *out);
void w_memo_put(WMemo *m, const Value *args, Value result);

Value w_taveren_empty(void);
Value w_taveren_push(Value heap, Value item);
Value w_taveren_pop(Value heap);
size_t w_taveren_size(Value heap);

// ------------------------------------------------------------------ prelude

// Comparison and equality work structurally across every type.
bool w_equal(Value a, Value b);
int w_compare(Value a, Value b);

// Output. w_render writes a value's text into a freshly allocated buffer,
// which both printing and `say` are built on, so there is exactly one
// definition of how each type looks.
char *w_render(Value v, size_t *len);
void w_show(Value v);
void w_print_result(Value v);

// Tracing: one tab-separated record per definition, for `weave trace`.
void w_trace(int64_t line, const char *name, Value v);
void w_trace_text(int64_t line, const char *name, const char *text);

// Watching one function's calls, for `weave trace -watch`. w_watch_enter starts
// a call and w_watch records what one of its names held; w_watch_flush writes
// the count and whatever the ring still holds when the program stops.
int64_t w_watch_enter(void);
void w_watch(int64_t call, int64_t line, const char *name, Value v);
void w_watch_flush(void);

// Errors abort with a message; they signal a bug in the compiler or a
// genuinely impossible situation, never ordinary program failure.
_Noreturn void w_fail(const char *msg);

// What a program exits with when WEAVE_MEM_CAP is set and it has gone past the
// ceiling. It is its own code so that `weave trace` can tell "this definition
// wants more memory than I am willing to give it" apart from a program that
// stopped for a reason of its own — the first is reported the same way running
// out of time is, and the second is not.
#define W_EXIT_OVER_MEMORY 9


// ------------------------------------------------------- prelude verbs
//
// These mirror the signatures declared in internal/prelude/prelude.go, in the
// same argument order. Generated code calls them directly when a call is
// saturated, and through a closure wrapper otherwise.

Value wp_abs(Value a);
Value wp_inc(Value a);
Value wp_dec(Value a);
Value wp_cells(Value a);
Value wp_col(Value a);
Value wp_cols(Value a);
Value wp_even(Value a);
Value wp_first(Value a);
Value wp_unravel(Value a);
Value wp_pattern(Value a);
Value wp_holds(Value a);
Value wp_isalpha(Value a);
Value wp_isdigit(Value a);
Value wp_isspace(Value a);
Value wp_knots(Value a);
Value wp_tallies(Value g);
Value wp_tallied(Value g, Value a, Value b);
Value wp_carve(Value seps, Value text);
Value wp_link(Value nodes);
Value wp_under(Value n);
Value wp_copies(Value n, Value v);
Value wp_woven(Value w);
Value wp_covers(Value outer, Value inner);
Value wp_warp(Value f, Value rows, Value cols);
Value wp_sited(Value g, Value v);
Value wp_sites(Value g, Value v);
Value wp_bind(Value l, Value a, Value b);
Value wp_bind_owned(Value l, Value a, Value b);
Value wp_bound(Value l, Value a, Value b);
Value wp_clumped(Value l);

// What a fused grid loop needs to walk a Pattern without building a Thread.
extern const int8_t w_grid_dr[8];
extern const int8_t w_grid_dc[8];
size_t w_pattern_shape(Value g, size_t *rows, size_t *cols);
bool w_pattern_in(Value g, int64_t r, int64_t c);
Value w_pattern_cell(Value g, int64_t r, int64_t c);

// daemar, the game module. See games.c: everything impure a Weave game does
// happens in these, and the two loops are the only place it happens at all.
// `tidy` says whether the loop may hand back what a turn's drawing allocated.
// The compiler works it out — see internal/codegen/codegen.go, gameLoop.
Value wg_play(Value fps, Value step, Value draw, Value world, Value tidy);
Value wg_parley(Value step, Value draw, Value world, Value tidy);
Value wg_blank(Value rows, Value cols, Value g);
Value wg_paint(Value fire, Value hue);
Value wg_glyph(Value fire, Value fg, Value bg);
Value wg_screen(Value text, Value hue);
Value wg_sense(Value k, Value at);
Value wg_key(Value s);
Value wg_tick(Value s);
Value wg_beat(Value every, Value s);
Value wg_down(Value k, Value s);
Value wg_loosed(Value k, Value s);
Value wg_noise(Value seed, Value n);
Value wg_wide(void);
Value wg_tall(void);
Value wp_last(Value a);
Value wp_lines(Value a);
Value wp_neg(Value a);
Value wp_not(Value a);
Value wp_odd(Value a);
Value wp_earth(Value a);
Value wp_fire(Value a);
Value wp_water(Value a);
Value wp_prod(Value a);
Value wp_unwind(Value a);
Value wp_row(Value a);
Value wp_rows(Value a);
Value wp_fires(Value a);
Value wp_air(Value a);
Value wp_len(Value a);
Value wp_sort(Value a);
Value wp_sum(Value a);
Value wp_scour(Value a);
Value wp_uniq(Value a);
Value wp_words(Value a);
Value wp_add(Value a, Value b);
Value wp_all(Value a, Value b);
Value wp_and(Value a, Value b);
Value wp_any(Value a, Value b);
Value wp_cell(Value a, Value b);
Value wp_bend(Value a, Value b);
Value wp_count(Value a, Value b);
Value wp_div(Value a, Value b);
Value wp_divby(Value a, Value b);
Value wp_drop(Value a, Value b);
Value wp_eq(Value a, Value b);
Value wp_gt(Value a, Value b);
Value wp_gte(Value a, Value b);
Value wp_knot(Value a, Value b);
Value wp_lt(Value a, Value b);
Value wp_lte(Value a, Value b);
Value wp_max(Value a, Value b);
Value wp_min(Value a, Value b);
Value wp_mod(Value a, Value b);
Value wp_mul(Value a, Value b);
Value wp_nb4(Value a, Value b);
Value wp_nb8(Value a, Value b);
Value wp_neq(Value a, Value b);
Value wp_or(Value a, Value b);
Value wp_otherwise(Value a, Value b);
Value wp_rescue(Value a, Value b);
Value wp_snag(Value a, Value b);
Value wp_skim(Value a, Value b);
Value wp_reach(Value step, Value start);
Value wp_clumps(Value step, Value nodes);
Value wp_settle(Value f, Value x);
Value wp_couples(Value xs);
Value wp_index(Value xs);
Value wp_squeeze(Value vs);
Value wp_mesh(Value ranges);
Value wp_waygate(Value step, Value start, Value goal);
Value wp_unsnarl(Value step, Value nodes);
Value wp_cellwise(Value a, Value b);
Value wp_meld(Value a, Value b, Value c);
// Building and editing a Thread, which until these existed could be read every
// way there is and built no way at all.
Value wp_thread(Value tw);
Value wp_weld(Value extra, Value xs);
Value wp_mend(Value at, Value v, Value xs);
Value wp_wind(Value at, Value v, Value xs);
Value wp_wind_owned(Value at, Value v, Value xs);
Value wp_mend_owned(Value at, Value v, Value xs);
Value wp_sever(Value n, Value xs);
Value wp_strands(Value key, Value xs);
Value wp_plait(Value as, Value bs);
Value wp_cull(Value p, Value xs);
Value wp_bendr(Value a, Value b);
Value wp_siftr(Value a, Value b);
Value wp_bondr(Value a, Value b, Value c);
Value wp_sums(Value a);
Value wp_prods(Value a);
Value wp_seek(Value a, Value b);
Value wp_sift(Value a, Value b);
Value wp_span(Value a, Value b);
Value wp_split(Value a, Value b);
Value wp_join(Value a, Value b);
Value wp_sub(Value a, Value b);
Value wp_take(Value a, Value b);
Value wp_bond(Value a, Value b);
Value wp_braid(Value a, Value b, Value c);
Value wp_pick(Value a, Value b, Value c);
Value wp_place(Value a, Value b, Value c);
Value wp_place_owned(Value a, Value b, Value c);
Value wp_put_owned(Value a, Value b, Value c);
Value wp_tend(Value web, Value key, Value start, Value f);
Value wp_tend_owned(Value web, Value key, Value start, Value f);
Value wp_insert_owned(Value a, Value b);
Value wp_forget_owned(Value web, Value key);
Value wp_remove_owned(Value circle, Value v);


// Collections.
Value wp_web(Value pairs);
Value wp_get(Value web, Value key);
Value wp_put(Value web, Value key, Value val);
Value wp_known(Value web, Value key);
Value wp_forget(Value web, Value key);
Value wp_keys(Value web);
Value wp_vals(Value web);
Value wp_items(Value web);
Value wp_merge(Value a, Value b);
Value wp_freq(Value xs);
Value wp_most(Value web);
Value wp_circle(Value xs);
Value wp_member(Value circle, Value v);
Value wp_insert(Value circle, Value v);
Value wp_remove(Value circle, Value v);
Value wp_members(Value circle);
Value wp_taveren(Value xs);
Value wp_push(Value heap, Value v);
Value wp_pop(Value heap);

// Extra sequence and text verbs.
Value wp_earths(Value text);
Value wp_spans(Value text);
Value wp_waters(Value text);
Value wp_chunk(Value n, Value xs);
Value wp_windows(Value n, Value xs);
Value wp_cleave(Value p, Value xs);
Value wp_pivot(Value xss);
Value wp_gcd(Value a, Value b);
// wp_solve reads a Pattern of Earths as an augmented matrix and answers with a
// Weaving: Woven with the one whole-number solution, or Gentled with a point
// and the directions the solution set runs in. See prelude.c.
Value wp_solve(Value grid);
// wp_foretell is wp_waygate guided by an estimate of what is left. See prelude.c.
Value wp_foretell(Value step, Value guess, Value start, Value goal);
Value wp_spell(Value xs);
Value wp_tuck(Value at, Value v, Value xs);
Value wp_pluck(Value at, Value xs);
Value wp_isuniq(Value xs);
Value wp_empty(Value xs);
Value wp_same(Value x);
Value wp_choices(Value xss);
Value wp_factors(Value n);
Value wp_divisors(Value n);
Value wp_sin(Value x);
Value wp_cos(Value x);
Value wp_tan(Value x);
Value wp_md5(Value text);
Value wp_lcm(Value a, Value b);
Value wp_sortby(Value key, Value xs);
Value wp_group(Value key, Value xs);
Value wp_idx(Value needle, Value xs);
Value wp_nth(Value n, Value xs);
// What a `[…]` pattern over text compiles to: a count that stops at cap, and a
// rune read out without the Hold. See prelude.c.
int64_t w_air_runes_upto(Value text, int64_t cap);
Value w_air_rune_at(Value text, int64_t n);
Value wp_has(Value needle, Value xs);
Value wp_glean(Value f, Value xs);
Value wp_harvest(Value f, Value xs);
Value wp_weft(Value fill, Value rows);
Value wp_spin(Value g);
Value wp_mirror(Value g);
Value wp_perms(Value xs);
Value wp_contains(Value needle, Value text);
Value wp_mark(Value needle, Value text);
Value wp_marks(Value needle, Value text);
Value wp_allmarks(Value needle, Value text);
Value wp_like(Value prog, Value text);
Value wp_snare(Value prog, Value text);
Value wp_snares(Value prog, Value text);
Value wp_turn(Value n, Value xs);
Value wp_wrap(Value at, Value xs);


// w_disown marks an object shared again. The compiler emits it where a
// collection a loop owns escapes to its caller, since the caller may keep it.
//
// Every type that can be owned has to be here, and this list must equal the
// `ownables` table in internal/codegen/inplace.go. `W_THREAD` was missing from
// the day Threads gained in-place updating, and it was a wrong answer: an owned
// Thread escaped still writable, so a second loop over one wrote through the
// first loop's result. It hid because the shape that shows it has to read the
// older value *after* the later loop has run, and the natural way to write that
// test reads it before.
static inline Value w_disown(Value v) {
  if (v.obj && (v.tag == W_PATTERN || v.tag == W_WEB || v.tag == W_CIRCLE ||
                v.tag == W_LINK || v.tag == W_THREAD))
    v.obj->rc = W_SHARED;
  return v;
}

// w_own is w_disown's counterpart, and it exists for one caller: a loop whose
// turns are released has to do its copying *before* the mark is taken.
//
// The owned update verbs copy when what they are handed is shared, and mark the
// copy owned — so a loop that is given a shared collection copies it on its
// first turn and writes through on every turn after. That copy is made inside
// the region, and the release at the end of the first turn would take it back
// while every later turn is still writing to it. Forcing the copy up front puts
// the buffer outside the region, where the loop's own storage belongs.
//
// The list of tags must equal the one in w_disown, and both must equal the
// `ownables` table in internal/codegen/inplace.go.
Value w_own_copy(Value v);

static inline Value w_own(Value v) {
  if (!v.obj)
    return v;
  if (v.tag != W_PATTERN && v.tag != W_WEB && v.tag != W_CIRCLE &&
      v.tag != W_LINK && v.tag != W_THREAD)
    return v;
  if (v.obj->rc == W_OWNED)
    return v;
  return w_own_copy(v);
}

// ------------------------------------------------- typed primitive operations
//
// The checker knows the type of every expression, so the code generator can
// call these instead of the tag-dispatching verbs in prelude.c. That removes a
// branch per arithmetic operation and, for comparisons, replaces an
// out-of-line call to w_compare with a machine instruction. They are the same
// operations, specialised: `add` at Earth is w_add_e.
//
// Argument order matches the prelude, so the comparisons read `gt bound value`
// and answer "is value greater than bound".

// An Earth is an int64, and int64 arithmetic wraps. Advent of Code produces
// numbers in the 10^14 range often enough that a wrapped answer is a real
// hazard — and a wrong answer that looks like an answer is the worst outcome
// there is. `weave build -overflow` compiles these with a check, which turns
// a silently wrong result into a stopped program that says which verb did it.
//
// It is off by default because it is not free: measured on the benchmark
// suite, a tight arithmetic loop pays 30-75% and a program that also touches
// memory pays under 5%. See TODO.md.
#ifdef WEAVE_CHECK_OVERFLOW
static inline Value w_add_e(Value a, Value b) {
  int64_t r;
  if (__builtin_add_overflow(a.earth, b.earth, &r))
    w_fail("`add` overflowed: an Earth holds numbers up to 9223372036854775807");
  return w_earth(r);
}
static inline Value w_sub_e(Value a, Value b) {
  int64_t r;
  if (__builtin_sub_overflow(a.earth, b.earth, &r))
    w_fail("`sub` overflowed: an Earth holds numbers down to -9223372036854775808");
  return w_earth(r);
}
static inline Value w_mul_e(Value a, Value b) {
  int64_t r;
  if (__builtin_mul_overflow(a.earth, b.earth, &r))
    w_fail("`mul` overflowed: an Earth holds numbers up to 9223372036854775807");
  return w_earth(r);
}
#else
static inline Value w_add_e(Value a, Value b) { return w_earth(a.earth + b.earth); }
static inline Value w_sub_e(Value a, Value b) { return w_earth(a.earth - b.earth); }
static inline Value w_mul_e(Value a, Value b) { return w_earth(a.earth * b.earth); }
#endif
static inline Value w_neg_e(Value a) { return w_earth(-a.earth); }
static inline Value w_abs_e(Value a) { return w_earth(a.earth < 0 ? -a.earth : a.earth); }

// Division rounds *down* and the remainder takes the sign of the divisor, which
// is Python's rule rather than C's. See wp_div in prelude.c for why, and for
// why dividing by zero answers zero rather than failing.
//
// These two are the whole of it, and everything else calls them: `w_floordiv`
// and `w_floormod` on int64s, so the inline forms here and the general verbs in
// prelude.c cannot drift apart.
static inline int64_t w_floordiv(int64_t a, int64_t b) {
  if (b == 0)
    return 0;
  // The hardware traps on INT64_MIN / -1, and a trap is the one outcome the
  // arithmetic here is not allowed to have. Negating is the same answer
  // wherever there is one, and wraps where there is not.
  if (b == -1)
    return -a;
  int64_t q = a / b;
  if ((a % b != 0) && ((a < 0) != (b < 0)))
    q--;
  return q;
}

static inline int64_t w_floormod(int64_t a, int64_t b) {
  if (b == 0 || b == -1)
    return 0;
  int64_t r = a % b;
  if (r != 0 && ((r < 0) != (b < 0)))
    r += b;
  return r;
}

static inline Value w_div_e(Value a, Value b) {
  return w_earth(w_floordiv(a.earth, b.earth));
}

static inline Value w_mod_e(Value a, Value b) {
  return w_earth(w_floormod(a.earth, b.earth));
}

static inline Value w_even_e(Value a) { return w_spirit(a.earth % 2 == 0); }
static inline Value w_odd_e(Value a) { return w_spirit(a.earth % 2 != 0); }

// Not zero: with `mod n 0` answering zero, "is the remainder zero" would call
// every number divisible by zero. See wp_divby in prelude.c.
static inline Value w_divby_e(Value d, Value n) {
  if (d.earth == 0)
    return w_spirit(n.earth == 0);
  return w_spirit(n.earth % d.earth == 0);
}

static inline Value w_add_w(Value a, Value b) { return w_water(a.water + b.water); }
static inline Value w_sub_w(Value a, Value b) { return w_water(a.water - b.water); }
static inline Value w_mul_w(Value a, Value b) { return w_water(a.water * b.water); }
static inline Value w_div_w(Value a, Value b) { return w_water(a.water / b.water); }
static inline Value w_neg_w(Value a) { return w_water(-a.water); }
static inline Value w_abs_w(Value a) { return w_water(a.water < 0 ? -a.water : a.water); }

static inline Value w_min_e(Value a, Value b) { return a.earth <= b.earth ? a : b; }
static inline Value w_max_e(Value a, Value b) { return a.earth >= b.earth ? a : b; }
static inline Value w_min_w(Value a, Value b) { return a.water <= b.water ? a : b; }
static inline Value w_max_w(Value a, Value b) { return a.water >= b.water ? a : b; }

static inline Value w_eq_e(Value a, Value b) { return w_spirit(a.earth == b.earth); }
static inline Value w_neq_e(Value a, Value b) { return w_spirit(a.earth != b.earth); }
static inline Value w_lt_e(Value b, Value a) { return w_spirit(a.earth < b.earth); }
static inline Value w_lte_e(Value b, Value a) { return w_spirit(a.earth <= b.earth); }
static inline Value w_gt_e(Value b, Value a) { return w_spirit(a.earth > b.earth); }
static inline Value w_gte_e(Value b, Value a) { return w_spirit(a.earth >= b.earth); }

static inline Value w_eq_w(Value a, Value b) { return w_spirit(a.water == b.water); }
static inline Value w_neq_w(Value a, Value b) { return w_spirit(a.water != b.water); }
static inline Value w_lt_w(Value b, Value a) { return w_spirit(a.water < b.water); }
static inline Value w_lte_w(Value b, Value a) { return w_spirit(a.water <= b.water); }
static inline Value w_gt_w(Value b, Value a) { return w_spirit(a.water > b.water); }
static inline Value w_gte_w(Value b, Value a) { return w_spirit(a.water >= b.water); }

static inline Value w_eq_f(Value a, Value b) { return w_spirit(a.fire == b.fire); }
static inline Value w_neq_f(Value a, Value b) { return w_spirit(a.fire != b.fire); }
static inline Value w_lt_f(Value b, Value a) { return w_spirit(a.fire < b.fire); }
static inline Value w_lte_f(Value b, Value a) { return w_spirit(a.fire <= b.fire); }
static inline Value w_gt_f(Value b, Value a) { return w_spirit(a.fire > b.fire); }
static inline Value w_gte_f(Value b, Value a) { return w_spirit(a.fire >= b.fire); }

static inline Value w_eq_s(Value a, Value b) { return w_spirit(a.spirit == b.spirit); }
static inline Value w_neq_s(Value a, Value b) { return w_spirit(a.spirit != b.spirit); }

static inline Value w_and_s(Value a, Value b) { return w_spirit(a.spirit && b.spirit); }
static inline Value w_or_s(Value a, Value b) { return w_spirit(a.spirit || b.spirit); }
static inline Value w_not_s(Value a) { return w_spirit(!a.spirit); }


// Verbs added alongside the rask-aligned naming pass.

Value wp_base(Value b, Value n);
Value wp_unbase(Value b, Value text);
Value wp_blocks(Value a);
Value wp_bnot(Value a);
Value wp_cbrt(Value a);
Value wp_ceil(Value a);
Value wp_spark(Value a);
Value wp_digit(Value a);
Value wp_heal(Value a);
Value wp_enum(Value a);
Value wp_floor(Value a);
Value wp_lower(Value a);
Value wp_ord(Value a);
Value wp_pairs(Value a);
Value wp_round(Value a);
Value wp_second(Value a);
Value wp_shape(Value a);
Value wp_sign(Value a);
Value wp_sqrt(Value a);
Value wp_upper(Value a);
Value wp_around4(Value a, Value b);
Value wp_around8(Value a, Value b);
Value wp_band(Value a, Value b);
Value wp_bor(Value a, Value b);
Value wp_bot(Value a, Value b);
Value wp_bxor(Value a, Value b);

Value wp_combos(Value a, Value b);
Value wp_cross(Value a, Value b);
Value wp_cutend(Value a, Value b);
Value wp_cutstart(Value a, Value b);
Value wp_diff(Value a, Value b);
Value wp_dropwhile(Value a, Value b);
Value wp_ends(Value a, Value b);
Value wp_inb(Value a, Value b);
Value wp_inter(Value a, Value b);
Value wp_spill(Value a, Value b);
Value wp_mapvals(Value a, Value b);
Value wp_maxby(Value a, Value b);
Value wp_mdist(Value a, Value b);
// Knot vectors, the bounding box of a sparse set, and the two grid verbs that
// wanted them: a ray, and `windows` in two dimensions.
Value wp_shift(Value d, Value k);
Value wp_kscale(Value n, Value k);
Value wp_extent(Value ks);
Value wp_turns(Value ks);
Value wp_rask(Value src, Value input);
Value wp_crust(Value src, Value input);
Value wp_domain(Value src, Value input);
Value wp_cast(Value g, Value k, Value dir);
Value wp_patches(Value n, Value g);
// Binary search over a sorted Thread: where a value is, and where it would go.
Value wp_bidx(Value needle, Value xs);
Value wp_bisect(Value needle, Value xs);
// The area a closed loop of Knots covers, and the whole cells strictly inside
// it — shoelace, and Pick's theorem.
Value wp_area(Value ks);
Value wp_enclose(Value ks);
// Everything that needs the extended Euclidean algorithm, plus the two prime
// verbs.
Value wp_modpow(Value base, Value exp, Value m);
Value wp_minv(Value a, Value m);
Value wp_crt(Value pairs);
Value wp_isprime(Value n);

// The endless sieve's state, which a fused loop holds in a local. `primes` is
// never built for the same reason `flow` and `wheel` are not: the loop holds
// one prime at a time, so it must be created and consumed in one pipeline.
//
// `base` is the primes needed to strike out a block — everything up to the
// square root of its top — and `flags` is the block, a byte per number. The
// primes already yielded are not kept, so walking to the millionth prime costs
// the block and the base rather than a million Earths. See prelude.c.
typedef struct {
  int64_t *base;
  size_t nbase;
  int64_t blimit; // base covers every prime up to here
  unsigned char *flags;
  int64_t lo; // the block covers [lo, lo + W_SIEVE_BLOCK)
  int at;     // cursor within the block
} WPrimes;

void w_primes_init(WPrimes *ps);
int64_t w_primes_next(WPrimes *ps);
Value wp_minby(Value a, Value b);
Value wp_none(Value a, Value b);
Value wp_pow(Value a, Value b);
Value wp_repeat(Value a, Value b);
Value wp_shl(Value a, Value b);
Value wp_shr(Value a, Value b);
Value wp_starts(Value a, Value b);
Value wp_takewhile(Value a, Value b);
Value wp_top(Value a, Value b);
Value wp_union(Value a, Value b);
Value wp_clamp(Value a, Value b, Value c);
Value wp_padl(Value a, Value b, Value c);
Value wp_padr(Value a, Value b, Value c);
Value wp_replace(Value a, Value b, Value c);
// delve takes a line apart against a shape: `{}` is a run to keep, everything
// else has to match exactly, and the shape has to account for the whole line.
Value wp_delve(Value shape, Value text);
Value wp_scan(Value a, Value b, Value c);
Value wp_priors(Value a, Value b, Value c);
Value wp_dupe(Value xs);
Value wp_high(Value xs);
Value wp_low(Value xs);
Value wp_highidx(Value xs);
Value wp_lowidx(Value xs);
Value wp_seekidx(Value p, Value xs);
Value wp_siftidx(Value p, Value xs);
Value wp_idxs(Value v, Value xs);
Value wp_twist(Value at, Value f, Value xs);
Value wp_twist_owned(Value at, Value f, Value xs);
Value wp_overlaps(Value a, Value b);
Value wp_overlapping(Value a, Value b);
Value wp_within(Value outer, Value inner);
Value wp_spanning(Value a, Value b);
Value wp_holding(Value r, Value v);
Value wp_width(Value r);
Value wp_gentle(Value f, Value seed, Value xs);
Value wp_dirs4(void);
Value wp_dirs8(void);
Value wp_e(void);
Value wp_inf(void);
Value wp_nan(void);
Value wp_isnan(Value n);
Value wp_isinf(Value n);
Value wp_log(Value n);
Value wp_log2(Value n);
Value wp_log10(Value n);
Value wp_pi(void);
#endif // WEAVE_H
