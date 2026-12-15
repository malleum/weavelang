// collections.c — Web, Circle and Taveren.
//
// Web and Circle have two representations behind one set of verbs. By default
// they are hash array mapped tries: 32-way branching on successive 5-bit slices
// of a key's hash, with path copying on insert. That keeps them genuinely
// immutable while an insert touches only log32(n) nodes — about four for a
// million entries — so building a map inside a fold stays linear instead of
// degrading to the quadratic copying a flat table would cost.
//
// A map the compiler has proved unshared, with immediate keys, is instead a
// flat open-addressed table, which is faster and smaller and needs none of what
// the trie buys. It turns back into a trie the moment it is used persistently.
// See the flat table section below.
//
// Taveren is a leftist heap, the standard purely functional priority queue:
// merge is O(log n), and push and pop are both defined in terms of it.

#include "weave.h"

#include <stdlib.h>
#include <string.h>

// --------------------------------------------------------------------- hash

// A hash over a value's structure, a word at a time. It must agree with
// w_equal: values that compare equal have to hash equal.
//
// This was FNV-1a a byte at a time, which for a Web keyed on a Twine of two
// names is some forty rounds of xor-and-multiply per lookup, tags included:
// a third of Advent of Code 2015 day 13. Mixing a word per round is a fifth of
// the work, and w_hash finishes with a full avalanche, since the trie reads the
// hash five bits at a time from the bottom and a multiply alone leaves the low
// bits depending only on the low bits of the input.
static inline void hash_word(uint64_t *h, uint64_t w) {
  *h = (*h ^ w) * 0x9E3779B97F4A7C15ULL;
  *h ^= *h >> 29;
}

static void hash_bytes(uint64_t *h, const void *p, size_t n) {
  const unsigned char *b = (const unsigned char *)p;
  size_t i = 0;
  for (; i + 8 <= n; i += 8) {
    uint64_t w;
    memcpy(&w, b + i, 8);
    hash_word(h, w);
  }
  uint64_t tail = 0;
  memcpy(&tail, b + i, n - i);
  // The length goes in with the tail, so "a" and "a\0" differ.
  hash_word(h, tail ^ ((uint64_t)n << 56));
}

static void hash_value(uint64_t *h, Value v) {
  hash_word(h, (uint64_t)v.tag);
  switch (v.tag) {
  case W_EARTH:
    hash_word(h, (uint64_t)v.earth);
    break;
  case W_WATER: {
    uint64_t w;
    memcpy(&w, &v.water, sizeof w);
    hash_word(h, w);
    break;
  }
  case W_FIRE:
    hash_word(h, (uint64_t)v.fire);
    break;
  case W_SPIRIT:
    hash_word(h, v.spirit ? 1 : 0);
    break;
  case W_KNOT:
    hash_word(h, ((uint64_t)(uint32_t)v.knot.row << 32) | (uint32_t)v.knot.col);
    break;
  case W_HEART: {
    // One that an Earth could hold hashes as that Earth, since w_equal says
    // the two are the same number.
    int64_t n;
    if (w_heart_fits(v, &n))
      hash_word(h, (uint64_t)n);
    else
      hash_word(h, w_heart_digest(v));
    break;
  }
  case W_AIR: {
    // The bytes are hashed once per text and the digest kept, so a Web keyed
    // on names hashes each name once rather than on every lookup. Advent of
    // Code 2015 day 13 spent a third of its time rehashing the same eight
    // names. Equal texts have equal digests, which is all w_equal needs.
    WAir *a = (WAir *)v.obj;
    if (a->hash == 0) {
      uint64_t d = 14695981039346656037ULL;
      hash_bytes(&d, a->bytes, a->len);
      a->hash = d ? d : 1;
    }
    hash_word(h, a->hash);
    break;
  }
  case W_HOLD:
    if (w_is_held(v))
      hash_value(h, w_hold_inner(v));
    break;
  case W_TWINE: {
    for (size_t i = 0, n = w_twine_len(v); i < n; i++)
      hash_value(h, w_twine_at(v, i));
    break;
  }
  case W_DATA: {
    WData *d = (WData *)v.obj;
    hash_word(h, (uint64_t)d->index);
    for (uint32_t i = 0; i < d->nfields; i++)
      hash_value(h, d->fields[i]);
    break;
  }
  case W_THREAD: {
    WThread *t = (WThread *)v.obj;
    for (size_t i = 0; i < t->len; i++)
      hash_value(h, thr_at(t, i));
    break;
  }
  default:
    break;
  }
}

uint64_t w_hash(Value v) {
  uint64_t h = 14695981039346656037ULL;
  // The keys a map is most often given are numbers, characters and knots, and
  // for those the hash is two rounds. They are written out here, the same two
  // rounds hash_value would do, because hash_value walks structure and is not
  // inlined, and a counting Web hashes its key on every step.
  switch (v.tag) {
  case W_EARTH:
    hash_word(&h, (uint64_t)v.tag);
    hash_word(&h, (uint64_t)v.earth);
    break;
  case W_FIRE:
    hash_word(&h, (uint64_t)v.tag);
    hash_word(&h, (uint64_t)v.fire);
    break;
  case W_KNOT:
    hash_word(&h, (uint64_t)v.tag);
    hash_word(&h, ((uint64_t)(uint32_t)v.knot.row << 32) | (uint32_t)v.knot.col);
    break;
  default:
    hash_value(&h, v);
  }
  // MurmurHash3's finaliser: every output bit depends on every input bit.
  h ^= h >> 33;
  h *= 0xff51afd7ed558ccdULL;
  h ^= h >> 33;
  h *= 0xc4ceb9fe1a85ec53ULL;
  h ^= h >> 33;
  return h;
}

// --------------------------------------------------------------------- HAMT

// trie_key_eq is w_equal with the immediates the trie is most often keyed on
// compared where they stand. It answers what w_equal answers for every pair.
static inline bool trie_key_eq(Value a, Value b) {
  if (a.tag != b.tag)
    return false;
  switch (a.tag) {
  case W_EARTH:
    return a.earth == b.earth;
  case W_FIRE:
    return a.fire == b.fire;
  case W_KNOT:
    return a.knot.row == b.knot.row && a.knot.col == b.knot.col;
  default:
    return w_equal(a, b);
  }
}

#define HAMT_BITS 5
#define HAMT_WIDTH 32
#define HAMT_MASK (HAMT_WIDTH - 1)
// Past this shift the hash is exhausted and equal-hash keys share a node.
#define HAMT_MAX_SHIFT 60

typedef struct Hamt Hamt;

// A slot holds either a key/value pair or a child node.
typedef struct {
  bool is_node;
  union {
    struct {
      Value key, val;
    } leaf;
    Hamt *node;
  };
} Slot;

struct Hamt {
  uint32_t bitmap; // which of the 32 positions are filled
  uint32_t count;  // entries in this subtree
  bool collision;  // a bucket of equal-hash keys, stored linearly
  // owned means exactly one node points at this one, so an update that has
  // proved the whole map unshared may write through it rather than copy it.
  // See the in-place section below.
  bool owned;
  uint32_t nslots; // slots in use
  uint32_t cap;    // slots allocated; never less than nslots
  Slot slots[];
};

// A node is born owned: whoever allocated it is its only parent.
static Hamt *hamt_new_cap(uint32_t nslots, uint32_t cap) {
  if (cap < nslots)
    cap = nslots;
  Hamt *h = (Hamt *)w_alloc(sizeof(Hamt) + sizeof(Slot) * cap);
  h->bitmap = 0;
  h->count = 0;
  h->collision = false;
  h->owned = true;
  h->nslots = nslots;
  h->cap = cap;
  return h;
}

static Hamt *hamt_new(uint32_t nslots) { return hamt_new_cap(nslots, nslots); }

static size_t hamt_bytes(const Hamt *h) {
  return sizeof(Hamt) + sizeof(Slot) * h->cap;
}

// share_children is called wherever a node's slots are duplicated while the
// original stays reachable: its children have gained a second parent, so
// neither version may write through them any more. Marking one level is
// enough, since an in-place update stops at the first shared node and copies
// from there down, and copying marks that node's children in turn.
static void share_children(Hamt *h) {
  for (uint32_t i = 0; i < h->nslots; i++) {
    if (h->slots[i].is_node) {
      h->slots[i].node->owned = false;
    }
  }
}

static uint32_t popcount32(uint32_t x) {
  x = x - ((x >> 1) & 0x55555555u);
  x = (x & 0x33333333u) + ((x >> 2) & 0x33333333u);
  x = (x + (x >> 4)) & 0x0F0F0F0Fu;
  return (x * 0x01010101u) >> 24;
}

static uint32_t slot_index(uint32_t bitmap, uint32_t bit) {
  return popcount32(bitmap & (bit - 1));
}

// hamt_move copies a node whose original is about to become unreachable, so
// the children keep whatever ownership they had.
static Hamt *hamt_move(const Hamt *src, uint32_t nslots) {
  Hamt *h = hamt_new(nslots);
  h->bitmap = src->bitmap;
  h->count = src->count;
  h->collision = src->collision;
  uint32_t n = src->nslots < nslots ? src->nslots : nslots;
  memcpy(h->slots, src->slots, sizeof(Slot) * n);
  return h;
}

// hamt_copy copies a node whose original stays reachable, which is what path
// copying does, so the children become shared.
static Hamt *hamt_copy(const Hamt *src, uint32_t nslots) {
  Hamt *h = hamt_move(src, nslots);
  share_children(h);
  return h;
}

static Hamt *hamt_insert(const Hamt *node, Value key, Value val, uint64_t hash,
                         int shift, bool *replaced);

// hamt_widen returns a node with one more slot, holding a new leaf at pos. The
// caller decides what the children's ownership becomes.
static Hamt *hamt_widen(const Hamt *node, uint32_t pos, uint32_t bit, Value key,
                        Value val) {
  uint32_t n = popcount32(node->bitmap);
  Hamt *h = hamt_new(n + 1);
  h->bitmap = node->bitmap | bit;
  h->collision = false;
  h->count = node->count + 1;
  memcpy(h->slots, node->slots, sizeof(Slot) * pos);
  h->slots[pos].is_node = false;
  h->slots[pos].leaf.key = key;
  h->slots[pos].leaf.val = val;
  memcpy(h->slots + pos + 1, node->slots + pos, sizeof(Slot) * (n - pos));
  return h;
}

// grown picks the capacity a node should be reallocated at when it is being
// added to and nothing else can see it. Doubling keeps the number of
// reallocations logarithmic in the node's final width instead of linear.
static uint32_t grown(uint32_t n) {
  uint32_t cap = n < 2 ? n + 1 : n * 2;
  return cap > HAMT_WIDTH ? HAMT_WIDTH : cap;
}

// hamt_widen_owned is hamt_widen for a node whose original becomes
// unreachable: the children keep their ownership, and the replacement is
// allocated with room to grow.
static Hamt *hamt_widen_owned(const Hamt *node, uint32_t pos, uint32_t bit,
                              Value key, Value val) {
  uint32_t n = popcount32(node->bitmap);
  Hamt *h = hamt_new_cap(n + 1, grown(n + 1));
  h->bitmap = node->bitmap | bit;
  h->collision = false;
  h->count = node->count + 1;
  memcpy(h->slots, node->slots, sizeof(Slot) * pos);
  h->slots[pos].is_node = false;
  h->slots[pos].leaf.key = key;
  h->slots[pos].leaf.val = val;
  memcpy(h->slots + pos + 1, node->slots + pos, sizeof(Slot) * (n - pos));
  return h;
}

// merge_leaves builds the subtree holding two entries whose hashes agree up to
// shift.
static Hamt *merge_leaves(Value k1, Value v1, uint64_t h1, Value k2, Value v2,
                          uint64_t h2, int shift) {
  if (shift > HAMT_MAX_SHIFT) {
    // The hashes are equal the whole way down; keep both in a linear bucket.
    Hamt *h = hamt_new(2);
    h->collision = true;
    h->count = 2;
    h->nslots = 2;
    h->slots[0].is_node = false;
    h->slots[0].leaf.key = k1;
    h->slots[0].leaf.val = v1;
    h->slots[1].is_node = false;
    h->slots[1].leaf.key = k2;
    h->slots[1].leaf.val = v2;
    return h;
  }

  uint32_t i1 = (uint32_t)((h1 >> shift) & HAMT_MASK);
  uint32_t i2 = (uint32_t)((h2 >> shift) & HAMT_MASK);

  if (i1 == i2) {
    Hamt *child = merge_leaves(k1, v1, h1, k2, v2, h2, shift + HAMT_BITS);
    Hamt *h = hamt_new(1);
    h->bitmap = 1u << i1;
    h->count = child->count;
    h->slots[0].is_node = true;
    h->slots[0].node = child;
    return h;
  }

  Hamt *h = hamt_new(2);
  h->bitmap = (1u << i1) | (1u << i2);
  h->count = 2;
  uint32_t first = i1 < i2 ? 0 : 1;
  h->slots[first].is_node = false;
  h->slots[first].leaf.key = k1;
  h->slots[first].leaf.val = v1;
  h->slots[1 - first].is_node = false;
  h->slots[1 - first].leaf.key = k2;
  h->slots[1 - first].leaf.val = v2;
  return h;
}

static Hamt *insert_collision(const Hamt *node, Value key, Value val, bool *replaced) {
  for (uint32_t i = 0; i < node->nslots; i++) {
    if (trie_key_eq(node->slots[i].leaf.key, key)) {
      Hamt *h = hamt_copy(node, node->nslots);
      h->slots[i].leaf.val = val;
      *replaced = true;
      return h;
    }
  }
  Hamt *h = hamt_copy(node, node->nslots + 1);
  h->slots[node->nslots].is_node = false;
  h->slots[node->nslots].leaf.key = key;
  h->slots[node->nslots].leaf.val = val;
  h->count = node->count + 1;
  return h;
}

static Hamt *hamt_insert(const Hamt *node, Value key, Value val, uint64_t hash,
                         int shift, bool *replaced) {
  if (node->collision)
    return insert_collision(node, key, val, replaced);

  uint32_t idx = (uint32_t)((hash >> shift) & HAMT_MASK);
  uint32_t bit = 1u << idx;
  uint32_t pos = slot_index(node->bitmap, bit);

  if (!(node->bitmap & bit)) {
    // Free position: widen this node by one slot.
    Hamt *h = hamt_widen(node, pos, bit, key, val);
    share_children(h);
    return h;
  }

  Slot slot = node->slots[pos];
  if (slot.is_node) {
    Hamt *child = hamt_insert(slot.node, key, val, hash, shift + HAMT_BITS, replaced);
    Hamt *h = hamt_copy(node, node->nslots);
    h->slots[pos].node = child;
    h->count = node->count + (*replaced ? 0 : 1);
    return h;
  }

  if (trie_key_eq(slot.leaf.key, key)) {
    Hamt *h = hamt_copy(node, node->nslots);
    h->slots[pos].leaf.val = val;
    *replaced = true;
    return h;
  }

  // Two different keys want the same position: push both down a level.
  Hamt *child = merge_leaves(slot.leaf.key, slot.leaf.val, w_hash(slot.leaf.key),
                             key, val, hash, shift + HAMT_BITS);
  Hamt *h = hamt_copy(node, node->nslots);
  h->slots[pos].is_node = true;
  h->slots[pos].node = child;
  h->count = node->count + 1;
  return h;
}

// ------------------------------------------------------- in-place insertion
//
// A map threaded through a loop and added to on each turn is path-copied on
// every insert, which is where an Advent of Code program spends its memory: a
// seen-set or a frequency map built over a million steps allocates a million
// paths and keeps every one of them, since the arena never frees.
//
// The fix is the one already used for grids (SPEC.md section 13), one level
// finer. The compiler proves the map is never duplicated inside the loop; the
// runtime tracks, per node, whether anything else points at it. An insert
// writes through the owned prefix of the path and copies from the first shared
// node down — so the first turn copies, later turns mostly do not, and each
// node is copied at most once however long the loop runs.

static Hamt *hamt_insert_owned(Hamt *node, Value key, Value val, uint64_t hash,
                               int shift, bool *replaced) {
  if (!node->owned) {
    // Somebody else can see this subtree, so from here down it is the ordinary
    // copying insert. What comes back is fresh, and therefore owned.
    return hamt_insert(node, key, val, hash, shift, replaced);
  }

  if (node->collision) {
    for (uint32_t i = 0; i < node->nslots; i++) {
      if (trie_key_eq(node->slots[i].leaf.key, key)) {
        node->slots[i].leaf.val = val;
        *replaced = true;
        return node;
      }
    }
    // A bucket has no children, so widening it moves nothing.
    Hamt *h = hamt_move(node, node->nslots + 1);
    h->slots[node->nslots].is_node = false;
    h->slots[node->nslots].leaf.key = key;
    h->slots[node->nslots].leaf.val = val;
    h->count = node->count + 1;
    h->nslots = node->nslots + 1;
    w_free(node, hamt_bytes(node));
    return h;
  }

  uint32_t idx = (uint32_t)((hash >> shift) & HAMT_MASK);
  uint32_t bit = 1u << idx;
  uint32_t pos = slot_index(node->bitmap, bit);

  if (!(node->bitmap & bit)) {
    if (node->cap > node->nslots) {
      // There is spare room, so the new leaf goes in where it belongs and the
      // node is not replaced at all. This is the case that makes building a
      // map in a loop cheap: without it every new key reallocates a node.
      memmove(node->slots + pos + 1, node->slots + pos,
              sizeof(Slot) * (node->nslots - pos));
      node->slots[pos].is_node = false;
      node->slots[pos].leaf.key = key;
      node->slots[pos].leaf.val = val;
      node->bitmap |= bit;
      node->count++;
      node->nslots++;
      return node;
    }
    // Out of room, so the node is replaced — but the old one becomes
    // unreachable, so its children keep the ownership they had, and the node
    // itself goes back to the allocator. It is grown with headroom, since a
    // node that has just been added to is likely to be added to again; a branch
    // node holds at most 32 slots, so the waste is bounded and small.
    Hamt *grown_node = hamt_widen_owned(node, pos, bit, key, val);
    w_free(node, hamt_bytes(node));
    return grown_node;
  }

  Slot slot = node->slots[pos];
  if (slot.is_node) {
    node->slots[pos].node =
        hamt_insert_owned(slot.node, key, val, hash, shift + HAMT_BITS, replaced);
    node->count += *replaced ? 0 : 1;
    return node;
  }

  if (trie_key_eq(slot.leaf.key, key)) {
    node->slots[pos].leaf.val = val;
    *replaced = true;
    return node;
  }

  // Two different keys want the same position: push both down a level. The
  // subtree is fresh, so this node keeps writing through.
  node->slots[pos].is_node = true;
  node->slots[pos].node =
      merge_leaves(slot.leaf.key, slot.leaf.val, w_hash(slot.leaf.key), key, val,
                   hash, shift + HAMT_BITS);
  node->count++;
  return node;
}

static bool hamt_lookup(const Hamt *node, Value key, uint64_t hash, int shift,
                        Value *out) {
  if (node->collision) {
    for (uint32_t i = 0; i < node->nslots; i++) {
      if (trie_key_eq(node->slots[i].leaf.key, key)) {
        *out = node->slots[i].leaf.val;
        return true;
      }
    }
    return false;
  }

  uint32_t idx = (uint32_t)((hash >> shift) & HAMT_MASK);
  uint32_t bit = 1u << idx;
  if (!(node->bitmap & bit))
    return false;

  Slot slot = node->slots[slot_index(node->bitmap, bit)];
  if (slot.is_node)
    return hamt_lookup(slot.node, key, hash, shift + HAMT_BITS, out);
  if (trie_key_eq(slot.leaf.key, key)) {
    *out = slot.leaf.val;
    return true;
  }
  return false;
}

// hamt_remove returns a node without key. Removal keeps the node shape simple:
// an emptied slot is dropped, but nodes are not collapsed, which costs a
// little space and saves a great deal of complexity.
static Hamt *hamt_remove(const Hamt *node, Value key, uint64_t hash, int shift,
                         bool *removed) {
  if (node->collision) {
    for (uint32_t i = 0; i < node->nslots; i++) {
      if (trie_key_eq(node->slots[i].leaf.key, key)) {
        Hamt *h = hamt_new(node->nslots - 1);
        h->collision = true;
        uint32_t at = 0;
        for (uint32_t j = 0; j < node->nslots; j++)
          if (j != i)
            h->slots[at++] = node->slots[j];
        h->count = node->count - 1;
        *removed = true;
        return h;
      }
    }
    return (Hamt *)node;
  }

  uint32_t idx = (uint32_t)((hash >> shift) & HAMT_MASK);
  uint32_t bit = 1u << idx;
  if (!(node->bitmap & bit))
    return (Hamt *)node;

  uint32_t pos = slot_index(node->bitmap, bit);
  Slot slot = node->slots[pos];

  if (slot.is_node) {
    Hamt *child = hamt_remove(slot.node, key, hash, shift + HAMT_BITS, removed);
    if (!*removed)
      return (Hamt *)node;
    Hamt *h = hamt_copy(node, node->nslots);
    h->slots[pos].node = child;
    h->count = node->count - 1;
    return h;
  }

  if (!trie_key_eq(slot.leaf.key, key))
    return (Hamt *)node;

  uint32_t n = popcount32(node->bitmap);
  Hamt *h = hamt_new(n - 1);
  h->bitmap = node->bitmap & ~bit;
  memcpy(h->slots, node->slots, sizeof(Slot) * pos);
  memcpy(h->slots + pos, node->slots + pos + 1, sizeof(Slot) * (n - pos - 1));
  h->count = node->count - 1;
  // The node this came from stays reachable, so its children now have two
  // parents and neither version may write through them.
  share_children(h);
  *removed = true;
  return h;
}

// walk visits every entry in the trie.
typedef void (*EntryFn)(void *ctx, Value key, Value val);

static void hamt_walk(const Hamt *node, EntryFn fn, void *ctx) {
  uint32_t n = node->collision ? node->nslots : popcount32(node->bitmap);
  for (uint32_t i = 0; i < n; i++) {
    if (!node->collision && node->slots[i].is_node)
      hamt_walk(node->slots[i].node, fn, ctx);
    else
      fn(ctx, node->slots[i].leaf.key, node->slots[i].leaf.val);
  }
}

// --------------------------------------------------------------- flat table
//
// The trie is what makes a Web immutable cheaply, and that is exactly what an
// Advent of Code program building a seen-set does not need: the compiler has
// already proved, for the loops that matter, that nothing else can see the map.
// For an *owned* map whose keys are immediates — Earth, Knot, Fire, Spirit,
// which is very nearly every key anyone writes — an open-addressed table is
// strictly better than a trie: one array, no node per entry, no path to copy,
// one cache miss per lookup instead of four.
//
// So a map has two representations behind the same verbs. It becomes flat when
// an owned insert starts it off with an immediate key, and turns back into a
// trie the moment it is used persistently — a `put` on a map somebody else can
// still see, a `forget`, or a key that is not an immediate. That conversion is
// O(n) but happens at most once per map, so the trie's guarantees still hold:
// nothing degrades to quadratic, and the flat table is only ever written by the
// code path that proved it could be.
//
// Iteration order is ascending key (see web_collect), so the two
// representations are indistinguishable from inside the language.

typedef struct {
  Value key, val;
} Cell;

// A packed cell: the two payloads and nothing else. A Value is sixteen bytes
// because it carries a tag, and in a table the tag is the same in every cell —
// a `Web Earth Earth` holds Earths all the way down, and the type said so
// before the program ran. Holding the two tags once on the table instead of
// once per cell halves it.
//
// Halving the table is most of what this is for. On AoC 2024 day 22, two
// thirds of peak memory was flat cells and the boxed layout was 262 MB of it;
// the same run packed is 131 MB. The rest is that a probe compares one int64
// rather than a tag and a payload, and that twice as many cells fit in a cache
// line — and `flat_put` and `flat_lookup` together are near thirty per cent of
// that program.
typedef struct {
  int64_t key, val;
} Pair;

typedef struct {
  size_t count; // live entries
  size_t cap;   // slots, always a power of two
  size_t limit; // count at which the table grows
  // Exactly one of these is set. The packed one is the usual case; the boxed
  // one is what a table falls back to when its values are not immediates, or
  // when a later entry does not agree with the first about its type.
  Cell *cells;
  Pair *pairs;
  // The tags the packed layout left out, FLAT_FREE until the first entry says
  // what they are.
  uint32_t keyTag, valTag;
  // Set when the arrays are not the arena's to take back: an evacuation copied
  // them into its staging blocks, which it frees itself. See flat_release.
  bool foreign;
} Flat;

// PACK_FREE marks an empty slot in the packed layout, where there is no tag to
// carry the marker. A real key can pack to it — `knot(INT32_MIN, 0)` does —
// and such a table falls back to the boxed layout rather than lose the entry.
#define PACK_FREE INT64_MIN

// The smallest table worth allocating. A map built in a loop reaches this in
// eight inserts, and a map that never grows past it costs 512 bytes.
#define FLAT_MIN 16

// An empty slot is one whose key carries this tag, which no Value ever has.
#define FLAT_FREE 0xFFFFFFFFu

// immediate says whether a key is one of the Powers that fits in the Value
// itself and compares bitwise. Water is deliberately left out: 0.0 and -0.0 are
// equal but differ bitwise, so it would need its own comparison for no gain —
// nobody keys a map on a float.
static bool immediate(Value v) {
  return v.tag == W_EARTH || v.tag == W_KNOT || v.tag == W_FIRE ||
         v.tag == W_SPIRIT;
}

static bool imm_equal(Value a, Value b) {
  if (a.tag != b.tag)
    return false;
  switch (a.tag) {
  case W_EARTH:
    return a.earth == b.earth;
  case W_KNOT:
    return a.knot.row == b.knot.row && a.knot.col == b.knot.col;
  case W_FIRE:
    return a.fire == b.fire;
  default:
    return a.spirit == b.spirit;
  }
}

// imm_hash is splitmix64's finaliser over the key's bits. It does not have to
// agree with w_hash — the two representations never share a table — and being
// three multiplies rather than a byte loop is most of why a flat lookup is
// quick.
static uint32_t key_tag(Value v);
static int64_t pack(Value v);

static uint64_t packed_hash(uint32_t tag, int64_t bits) {
  uint64_t x = (uint64_t)bits + (uint64_t)tag * 0x9E3779B97F4A7C15ULL;
  x ^= x >> 30;
  x *= 0xBF58476D1CE4E5B9ULL;
  x ^= x >> 27;
  x *= 0x94D049BB133111EBULL;
  return x ^ (x >> 31);
}

static uint64_t imm_hash(Value v) {
  if (v.tag == W_TWINE)
    return packed_hash(key_tag(v), pack(v));
  uint64_t x;
  switch (v.tag) {
  case W_EARTH:
    x = (uint64_t)v.earth;
    break;
  case W_KNOT:
    x = ((uint64_t)(uint32_t)v.knot.row << 32) | (uint32_t)v.knot.col;
    break;
  case W_FIRE:
    x = v.fire;
    break;
  default:
    x = v.spirit ? 1 : 0;
    break;
  }
  x += (uint64_t)v.tag * 0x9E3779B97F4A7C15ULL;
  x ^= x >> 30;
  x *= 0xBF58476D1CE4E5B9ULL;
  x ^= x >> 27;
  x *= 0x94D049BB133111EBULL;
  return x ^ (x >> 31);
}

// The arrays come from the arena, like everything else a turn builds. They
// used to be malloc'd, because a table that doubles leaves its old array on an
// exact-size free list while the next request asks for twice as much, and
// malloc reuses that shape better: `mapbuild` paid a third more memory in the
// arena. But nothing ever gave a malloc'd table back when its map died, so a
// loop that built a fresh map every turn kept every one of them — Advent of Code
// 2024 day 6's five thousand guard walks, the moment their sets went flat, held
// 500 MB where the trie had held 6. In the arena a region's release takes a
// table back with the rest of the turn, and a third of one map's size is the
// price.
// A small Twine of immediates as a flat key.
//
// `(position, heading)` is the commonest state in Advent of Code, and a set of
// them was the one hot set the flat table could not hold: a Twine is on the
// heap, so the set went through the trie, hashing and path-copying for every
// state a walk visited. But a Twine of two or three immediates is a handful of
// small numbers — a Knot is two, an Earth, Fire or Spirit one — and up to four
// of them fit in one word if each is small enough: 32 bits each for two, 21
// for three, 16 for four. Grids are thousands of cells across at most.
//
// The parts go in highest first, each offset so that its smallest value is
// all zeros, which makes the word's unsigned order the Twine's order — element
// by element, a Knot row then column, exactly as w_compare has it — so a set
// of them lists in ascending order with the same one-word sort an Earth gets.
// The top bit is then flipped, so that the word for all-zero parts, the
// likeliest key there is, is 0 rather than PACK_FREE.
//
// Such a table is only ever packed: a Twine key does not go in the boxed
// layout, so a value that is not an immediate, a part too large for its field,
// or a key of another shape sends the map to the trie instead, as any key the
// flat table cannot hold always has.
//
// The table's keyTag for one is a shape: TWINE_KEY, the element count, and two
// bits per element for which immediate it is. No real tag is that large.
#define TWINE_KEY 0x10000u

static int twine_kind(uint32_t tag) {
  switch (tag) {
  case W_EARTH:
    return 0;
  case W_KNOT:
    return 1;
  case W_FIRE:
    return 2;
  case W_SPIRIT:
    return 3;
  }
  return -1;
}

static const uint32_t twine_tags[4] = {W_EARTH, W_KNOT, W_FIRE, W_SPIRIT};

// twine_shape is the keyTag a Twine key would have, or 0 when it is not one a
// flat table can hold whatever its values: not two or three elements, or an
// element that is not an immediate, or more than four parts in all.
static uint32_t twine_shape(Value v) {
  if (v.tag != W_TWINE)
    return 0;
  size_t n = w_twine_len(v);
  if (n < 2 || n > 3)
    return 0;
  uint32_t shape = TWINE_KEY | (uint32_t)(n << 8);
  int parts = 0;
  for (size_t i = 0; i < n; i++) {
    int k = twine_kind(w_twine_at(v, i).tag);
    if (k < 0)
      return 0;
    parts += k == 1 ? 2 : 1;
    shape |= (uint32_t)k << (2 * i);
  }
  return parts <= 4 ? shape : 0;
}

static int shape_parts(uint32_t shape) {
  int n = (int)((shape >> 8) & 0xF), parts = 0;
  for (int i = 0; i < n; i++)
    parts += ((shape >> (2 * i)) & 3) == 1 ? 2 : 1;
  return parts;
}

static Value twine_unpack(uint32_t shape, int64_t x) {
  int parts = shape_parts(shape), bits = 64 / parts;
  int64_t lo = -((int64_t)1 << (bits - 1));
  uint64_t word = (uint64_t)x ^ 0x8000000000000000ULL;
  uint64_t mask = bits == 64 ? ~0ULL : (((uint64_t)1 << bits) - 1);
  int64_t vals[4];
  for (int i = parts - 1; i >= 0; i--) {
    vals[i] = (int64_t)(word & mask) + lo;
    word >>= bits;
  }
  int n = (int)((shape >> 8) & 0xF), at = 0;
  Value els[3];
  for (int i = 0; i < n; i++) {
    switch (twine_tags[(shape >> (2 * i)) & 3]) {
    case W_EARTH:
      els[i] = w_earth(vals[at++]);
      break;
    case W_KNOT:
      els[i] = w_knot_make((int32_t)vals[at], (int32_t)vals[at + 1]);
      at += 2;
      break;
    case W_FIRE:
      els[i] = w_fire((uint32_t)vals[at++]);
      break;
    default:
      els[i] = w_spirit(vals[at++] != 0);
      break;
    }
  }
  return w_twine_copy(els, (size_t)n);
}

// key_tag is what a flat table records for a key: its own tag for an
// immediate, its shape for a Twine.
static uint32_t key_tag(Value v) { return v.tag == W_TWINE ? twine_shape(v) : v.tag; }

static int64_t pack_imm(Value v);

// key_bits is a key's tag and packed word in one pass, which is what every
// operation on a packed table wants first. For a Twine it is twine_shape and
// the packing together, without walking the elements twice: on a walk that
// checks and inserts a state every step, deriving the word three times over
// was most of the program. False for a Twine that does not pack.
static inline bool key_bits(Value v, uint32_t *tag, int64_t *bits) {
  if (v.tag != W_TWINE) {
    *tag = v.tag;
    *bits = pack_imm(v);
    return true;
  }
  const WTwine *t = (const WTwine *)v.obj;
  size_t n = t->len;
  if (n < 2 || n > 3)
    return false;
  uint32_t shape = TWINE_KEY | (uint32_t)(n << 8);
  int64_t vals[4];
  int parts = 0;
  for (size_t i = 0; i < n; i++) {
    Value e = w_twine_at(v, i);
    switch (e.tag) {
    case W_EARTH:
      vals[parts++] = e.earth;
      break;
    case W_KNOT:
      if (parts > 2)
        return false;
      vals[parts++] = e.knot.row;
      vals[parts++] = e.knot.col;
      shape |= 1u << (2 * i);
      break;
    case W_FIRE:
      vals[parts++] = (int64_t)e.fire;
      shape |= 2u << (2 * i);
      break;
    case W_SPIRIT:
      vals[parts++] = e.spirit ? 1 : 0;
      shape |= 3u << (2 * i);
      break;
    default:
      return false;
    }
    if (parts > 4)
      return false;
  }
  static const int width[5] = {0, 0, 32, 21, 16};
  int w = width[parts];
  int64_t lo = -((int64_t)1 << (w - 1)), hi = ((int64_t)1 << (w - 1)) - 1;
  uint64_t word = 0;
  for (int i = 0; i < parts; i++) {
    if (vals[i] < lo || vals[i] > hi)
      return false;
    word = (word << w) | (uint64_t)(vals[i] - lo);
  }
  word ^= 0x8000000000000000ULL;
  if ((int64_t)word == PACK_FREE)
    return false;
  *tag = shape;
  *bits = (int64_t)word;
  return true;
}

// pack and unpack move an immediate between a Value and the eight bytes the
// packed layout keeps. They are exact inverses given the tag, which is why the
// tag is kept on the table. A Twine key is packed by key_bits, which can
// refuse; pack is only asked once it has said yes.
static int64_t pack(Value v) {
  if (v.tag == W_TWINE) {
    uint32_t tag;
    int64_t x;
    return key_bits(v, &tag, &x) ? x : PACK_FREE;
  }
  return pack_imm(v);
}

static int64_t pack_imm(Value v) {
  switch (v.tag) {
  case W_EARTH:
    return v.earth;
  case W_KNOT:
    return (int64_t)(((uint64_t)(uint32_t)v.knot.row << 32) | (uint32_t)v.knot.col);
  case W_FIRE:
    return (int64_t)v.fire;
  default:
    return v.spirit ? 1 : 0;
  }
}

static Value unpack(uint32_t tag, int64_t x) {
  if (tag & TWINE_KEY)
    return twine_unpack(tag, x);
  switch (tag) {
  case W_EARTH:
    return w_earth(x);
  case W_KNOT:
    return w_knot_make((int32_t)((uint64_t)x >> 32), (int32_t)(uint32_t)x);
  case W_FIRE:
    return w_fire((uint32_t)x);
  default:
    return w_spirit(x != 0);
  }
}

// flat_release gives an array the table has replaced back to the arena —
// unless an evacuation put it in its staging blocks, which are not the arena's
// and which it frees itself.
static void flat_release(const Flat *f, void *array, size_t bytes) {
  if (array && !f->foreign)
    w_free(array, bytes);
}

static Flat *flat_new(size_t cap) {
  Flat *f = (Flat *)w_alloc(sizeof(Flat));
  f->count = 0;
  f->cap = cap;
  f->limit = cap - cap / 4; // grow at three quarters full
  f->cells = NULL;
  f->keyTag = FLAT_FREE; // nothing has said what this table holds yet
  f->foreign = false;
  f->valTag = FLAT_FREE;
  f->pairs = (Pair *)w_alloc(sizeof(Pair) * cap);
  for (size_t i = 0; i < cap; i++)
    f->pairs[i].key = PACK_FREE;
  return f;
}

// A slot is read through these, so that the two layouts differ in one place
// rather than in ten. The hot paths below still take the packed case on its
// own, because a probe that compares one int64 is the point.
static inline bool flat_vacant(const Flat *f, size_t i) {
  return f->pairs ? f->pairs[i].key == PACK_FREE : f->cells[i].key.tag == FLAT_FREE;
}

static inline Value flat_key(const Flat *f, size_t i) {
  return f->pairs ? unpack(f->keyTag, f->pairs[i].key) : f->cells[i].key;
}

static inline Value flat_val(const Flat *f, size_t i) {
  return f->pairs ? unpack(f->valTag, f->pairs[i].val) : f->cells[i].val;
}

// to_boxed gives up the packed layout, keeping whatever is already in the
// table. It is what happens when a value is not an immediate, when an entry
// disagrees with the first about its type, or when a key packs to the marker
// an empty slot uses.
static void to_boxed(Flat *f) {
  Cell *cells = (Cell *)w_alloc(sizeof(Cell) * f->cap);
  for (size_t i = 0; i < f->cap; i++)
    cells[i].key.tag = FLAT_FREE;
  for (size_t i = 0; i < f->cap; i++) {
    if (f->pairs[i].key == PACK_FREE)
      continue;
    cells[i].key = unpack(f->keyTag, f->pairs[i].key);
    cells[i].val = unpack(f->valTag, f->pairs[i].val);
  }
  flat_release(f, f->pairs, sizeof(Pair) * f->cap);
  f->pairs = NULL;
  f->cells = cells;
  f->foreign = false;
}

// flat_slot returns where a key lives, or where it would go. Linear probing:
// with a table three-quarters full at worst, the run is short and every step
// after the first is usually the same cache line.
static size_t flat_slot(const Flat *f, Value key, uint64_t hash) {
  size_t mask = f->cap - 1;
  size_t i = (size_t)hash & mask;
  if (f->pairs) {
    int64_t want = pack(key);
    for (;;) {
      int64_t k = f->pairs[i].key;
      if (k == PACK_FREE || k == want)
        return i;
      i = (i + 1) & mask;
    }
  }
  for (;;) {
    Value k = f->cells[i].key;
    if (k.tag == FLAT_FREE || imm_equal(k, key))
      return i;
    i = (i + 1) & mask;
  }
}

// packed_slot is flat_slot for a packed table, given the key's word.
static inline size_t packed_slot(const Flat *f, uint32_t tag, int64_t want) {
  size_t mask = f->cap - 1;
  size_t i = (size_t)packed_hash(tag, want) & mask;
  for (;;) {
    int64_t k = f->pairs[i].key;
    if (k == PACK_FREE || k == want)
      return i;
    i = (i + 1) & mask;
  }
}

static bool flat_lookup(const Flat *f, Value key, Value *out) {
  if (f->pairs) {
    // A packed table can only hold what its first entry did, so a key of
    // another type — or a Twine that does not pack — is absent whatever the
    // probe would say.
    uint32_t tag;
    int64_t bits;
    if (!key_bits(key, &tag, &bits) || tag != f->keyTag)
      return false;
    size_t i = packed_slot(f, tag, bits);
    if (f->pairs[i].key == PACK_FREE)
      return false;
    *out = unpack(f->valTag, f->pairs[i].val);
    return true;
  }
  // A Twine key is only ever in a packed table.
  if (key.tag == W_TWINE)
    return false;
  size_t i = flat_slot(f, key, imm_hash(key));
  if (flat_vacant(f, i))
    return false;
  *out = flat_val(f, i);
  return true;
}

static void flat_grow(Flat *f) {
  size_t cap = f->cap * 2, mask = cap - 1;
  if (f->pairs) {
    Pair *pairs = (Pair *)w_alloc(sizeof(Pair) * cap);
    for (size_t i = 0; i < cap; i++)
      pairs[i].key = PACK_FREE;
    for (size_t i = 0; i < f->cap; i++) {
      if (f->pairs[i].key == PACK_FREE)
        continue;
      size_t j = (size_t)packed_hash(f->keyTag, f->pairs[i].key) & mask;
      while (pairs[j].key != PACK_FREE)
        j = (j + 1) & mask;
      pairs[j] = f->pairs[i];
    }
    flat_release(f, f->pairs, sizeof(Pair) * f->cap);
    f->pairs = pairs;
    f->foreign = false; // the new array is the arena's, whatever the old was
  } else {
    Cell *cells = (Cell *)w_alloc(sizeof(Cell) * cap);
    for (size_t i = 0; i < cap; i++)
      cells[i].key.tag = FLAT_FREE;
    for (size_t i = 0; i < f->cap; i++) {
      Value k = f->cells[i].key;
      if (k.tag == FLAT_FREE)
        continue;
      size_t j = (size_t)imm_hash(k) & mask;
      while (cells[j].key.tag != FLAT_FREE)
        j = (j + 1) & mask;
      cells[j] = f->cells[i];
    }
    flat_release(f, f->cells, sizeof(Cell) * f->cap);
    f->cells = cells;
    f->foreign = false;
  }
  f->cap = cap;
  f->limit = cap - cap / 4;
}

// flat_put writes through the table, which is only ever done to one the
// compiler has proved unshared.
static void flat_put(Flat *f, Value key, Value val) {
  if (f->pairs) {
    uint32_t tag;
    int64_t bits;
    bool packs = key_bits(key, &tag, &bits) && immediate(val);
    if (packs && f->keyTag == FLAT_FREE) {
      f->keyTag = tag;
      f->valTag = val.tag;
    }
    if (packs && tag == f->keyTag && val.tag == f->valTag && bits != PACK_FREE) {
      size_t i = packed_slot(f, tag, bits);
      bool fresh = f->pairs[i].key == PACK_FREE;
      f->pairs[i].key = bits;
      f->pairs[i].val = pack_imm(val);
      if (fresh && ++f->count >= f->limit)
        flat_grow(f);
      return;
    }
    to_boxed(f);
  }

  size_t i = flat_slot(f, key, imm_hash(key));
  if (f->cells[i].key.tag != FLAT_FREE) {
    f->cells[i].val = val;
    return;
  }
  f->cells[i].key = key;
  f->cells[i].val = val;
  if (++f->count >= f->limit)
    flat_grow(f);
}

// flat_remove takes a key out of an open-addressed table without leaving a
// tombstone behind, by shifting back the entries that were displaced past the
// hole. A tombstone would be simpler and would degrade every later probe; this
// leaves the table exactly as if the key had never been inserted.
//
// The test is the standard one for linear probing: an entry belongs at or
// before the hole when the distance from its home to where it sits is at least
// the distance from the hole to where it sits, measured the long way round the
// table so that a run wrapping past the end is handled by the arithmetic
// rather than by a case.
static bool flat_remove(Flat *f, Value key) {
  size_t mask = f->cap - 1;
  size_t hole;
  if (f->pairs) {
    uint32_t tag;
    int64_t bits;
    if (!key_bits(key, &tag, &bits) || tag != f->keyTag)
      return false;
    hole = packed_slot(f, tag, bits);
  } else {
    if (key.tag == W_TWINE)
      return false;
    hole = flat_slot(f, key, imm_hash(key));
  }
  if (flat_vacant(f, hole))
    return false;

  size_t i = hole;
  for (;;) {
    i = (i + 1) & mask;
    if (flat_vacant(f, i))
      break;
    size_t home = (size_t)(f->pairs ? packed_hash(f->keyTag, f->pairs[i].key) : imm_hash(f->cells[i].key)) & mask;
    if (((i - home) & mask) >= ((i - hole) & mask)) {
      if (f->pairs)
        f->pairs[hole] = f->pairs[i];
      else
        f->cells[hole] = f->cells[i];
      hole = i;
    }
  }
  if (f->pairs)
    f->pairs[hole].key = PACK_FREE;
  else
    f->cells[hole].key.tag = FLAT_FREE;
  f->count--;
  return true;
}

static Flat *flat_copy(const Flat *src) {
  W_TALLY_COPIED(sizeof(Pair) * src->cap);
  Flat *f = (Flat *)w_alloc(sizeof(Flat));
  *f = *src;
  f->foreign = false;
  if (src->pairs) {
    f->pairs = (Pair *)w_alloc(sizeof(Pair) * src->cap);
    memcpy(f->pairs, src->pairs, sizeof(Pair) * src->cap);
  } else {
    f->cells = (Cell *)w_alloc(sizeof(Cell) * src->cap);
    memcpy(f->cells, src->cells, sizeof(Cell) * src->cap);
  }
  return f;
}

// ---------------------------------------------------------------- memo table
//
// `remember` used to keep its results in an ordinary Web, which was the right
// first answer — hashing and equality came for free, so a remembered function
// could be keyed on anything. But a memo table is not a value: the program can
// never see it, it is never copied, and nothing is ever removed from it. All of
// the trie's guarantees are being paid for and none is being used, and for a
// function of two or more arguments the key was a Twine allocated on every
// call, hit or miss, only to be hashed and thrown away.
//
// So it is its own thing: one open-addressed table, rows of arity keys and a
// result, probed straight from the argument array.

struct WMemo {
  size_t count, cap, limit;
  int arity;
  int width;    // arity + 1, in Values
  Value *slots; // cap rows; a row whose first key is FLAT_FREE is empty
};

// Keys here can be any type, unlike a flat map's, so hashing goes through
// w_hash — except for the immediates, which are most of them and which the
// short version handles in three multiplies.
static uint64_t key_hash(Value v) {
  return immediate(v) ? imm_hash(v) : w_hash(v);
}

static bool key_equal(Value a, Value b) {
  return immediate(a) ? imm_equal(a, b) : w_equal(a, b);
}

static uint64_t args_hash(const Value *args, int n) {
  uint64_t h = key_hash(args[0]);
  for (int i = 1; i < n; i++)
    h = h * 1099511628211ULL + key_hash(args[i]);
  return h;
}

static void memo_alloc(WMemo *m, size_t cap) {
  m->cap = cap;
  m->limit = cap - cap / 4;
  m->slots = (Value *)w_raw_alloc(sizeof(Value) * cap * (size_t)m->width);
  for (size_t i = 0; i < cap; i++)
    m->slots[i * (size_t)m->width].tag = FLAT_FREE;
}

WMemo *w_memo_new(int arity) {
  WMemo *m = (WMemo *)w_alloc(sizeof(WMemo));
  m->count = 0;
  m->arity = arity;
  m->width = arity + 1;
  memo_alloc(m, FLAT_MIN);
  return m;
}

static size_t memo_slot(const WMemo *m, const Value *args, uint64_t hash) {
  size_t mask = m->cap - 1;
  size_t i = (size_t)hash & mask;
  for (;;) {
    Value *row = m->slots + i * (size_t)m->width;
    if (row->tag == FLAT_FREE)
      return i;
    int k = 0;
    while (k < m->arity && key_equal(row[k], args[k]))
      k++;
    if (k == m->arity)
      return i;
    i = (i + 1) & mask;
  }
}

bool w_memo_get(WMemo *m, const Value *args, Value *out) {
  Value *row = m->slots + memo_slot(m, args, args_hash(args, m->arity)) *
                              (size_t)m->width;
  if (row->tag == FLAT_FREE)
    return false;
  *out = row[m->arity];
  return true;
}

static void memo_grow(WMemo *m) {
  size_t oldcap = m->cap;
  Value *old = m->slots;
  memo_alloc(m, oldcap * 2);
  size_t mask = m->cap - 1;
  for (size_t i = 0; i < oldcap; i++) {
    Value *row = old + i * (size_t)m->width;
    if (row->tag == FLAT_FREE)
      continue;
    size_t j = (size_t)args_hash(row, m->arity) & mask;
    while (m->slots[j * (size_t)m->width].tag != FLAT_FREE)
      j = (j + 1) & mask;
    memcpy(m->slots + j * (size_t)m->width, row, sizeof(Value) * (size_t)m->width);
  }
  w_raw_free(old, sizeof(Value) * oldcap * (size_t)m->width);
}

void w_memo_put(WMemo *m, const Value *args, Value result) {
  size_t i = memo_slot(m, args, args_hash(args, m->arity));
  Value *row = m->slots + i * (size_t)m->width;
  if (row->tag == FLAT_FREE) {
    memcpy(row, args, sizeof(Value) * (size_t)m->arity);
    m->count++;
  }
  row[m->arity] = result;
  if (m->count >= m->limit)
    memo_grow(m);
}

// ---------------------------------------------------------------- web object

typedef struct {
  WObj obj;
  Hamt *root; // the trie representation; NULL when the map is flat
  Flat *flat; // the flat one; NULL when the map is a trie
} WMap;

static Value map_value(Hamt *root, Flat *flat, uint32_t tag) {
  WMap *m = (WMap *)w_alloc(sizeof(WMap));
  m->obj.rc = W_SHARED;
  m->obj.kind = tag;
  m->root = root;
  m->flat = flat;
  Value v;
  v.tag = tag;
  v.obj = &m->obj;
  return v;
}

static WMap *map_of(Value v) { return (WMap *)v.obj; }

// to_trie gives a flat map its trie back. It rewrites the map object in place,
// which is invisible: the two representations hold the same entries and answer
// every verb the same way. It is what every persistent operation on a flat map
// does first, so the flat table stays confined to the owned path.
// trie_from_flat builds the trie that holds what a flat table holds, out of
// fresh nodes nothing else points at.
static Hamt *trie_from_flat(const Flat *f) {
  Hamt *root = hamt_new_cap(0, HAMT_WIDTH);
  bool replaced = false;
  for (size_t i = 0; i < f->cap; i++) {
    if (flat_vacant(f, i))
      continue;
    replaced = false;
    Value k = flat_key(f, i), v = flat_val(f, i);
    root = hamt_insert_owned(root, k, v, w_hash(k), 0, &replaced);
  }
  return root;
}

// to_trie is for a map its caller *owns*, and only that. It puts the new trie
// into the map object, and the nodes come from the arena as it stands: for an
// owned map that is storage as new as the map is. Done to a map somebody else
// still holds it was a way to leave an old object pointing into a loop's turn
// — the conversion ran inside the turn, the release took the nodes, and a map
// made before the loop began read back as whatever the next turn wrote. A
// persistent update of a flat map now builds its answer from trie_from_flat
// and leaves the map it was given flat.
static Hamt *to_trie(WMap *m) {
  if (m->root)
    return m->root;
  Flat *f = m->flat;
  Hamt *root = trie_from_flat(f);
  flat_release(f, f->pairs, sizeof(Pair) * f->cap);
  flat_release(f, f->cells, sizeof(Cell) * f->cap);
  f->pairs = NULL;
  f->cells = NULL;
  m->flat = NULL;
  m->root = root;
  return root;
}

Value w_web_empty(void) { return map_value(hamt_new(0), NULL, W_WEB); }
Value w_circle_empty(void) { return map_value(hamt_new(0), NULL, W_CIRCLE); }

Value w_web_put(Value web, Value key, Value val) {
  bool replaced = false;
  WMap *m = map_of(web);
  if (m->flat) {
    // The map is someone else's too, so it stays as it is: the answer is a
    // trie of its own, built here and written into while nothing else can see
    // it. See to_trie.
    Hamt *fresh = trie_from_flat(m->flat);
    fresh = hamt_insert_owned(fresh, key, val, w_hash(key), 0, &replaced);
    return map_value(fresh, NULL, web.tag);
  }
  Hamt *root = hamt_insert(m->root, key, val, w_hash(key), 0, &replaced);
  return map_value(root, NULL, web.tag);
}

// flat_holds says whether a key could be in a flat table at all, and
// flat_takes whether this one can go into this table (or a new one, for f
// NULL) with this value. An immediate key always can, into the boxed layout if
// need be. A Twine key only into a packed table, and only when it packs, its
// value is an immediate, and the table holds Twines of its shape — anything
// else and the map goes to the trie. See TWINE_KEY.
static bool flat_holds(Value key) { return immediate(key) || key.tag == W_TWINE; }

static bool flat_takes(const Flat *f, Value key, Value val) {
  if (immediate(key))
    return f == NULL || !(f->keyTag & TWINE_KEY) || f->keyTag == FLAT_FREE;
  uint32_t shape;
  int64_t bits;
  if (key.tag != W_TWINE || !immediate(val) || !key_bits(key, &shape, &bits))
    return false;
  if (f == NULL)
    return true;
  if (!f->pairs)
    return false;
  return f->keyTag == FLAT_FREE || (f->keyTag == shape && f->valTag == val.tag);
}

// w_web_put_owned is `put` for a map the compiler has proved is not shared. It
// mirrors wp_place_owned for grids: a map arrives shared, because the caller may
// still hold it, so the first insert in a loop copies and marks the copy owned,
// and every later one writes through.
Value w_web_put_owned(Value web, Value key, Value val) {
  WMap *m = map_of(web);
  bool replaced = false;

  if (web.obj->rc == W_OWNED) {
    if (m->flat) {
      if (flat_takes(m->flat, key, val)) {
        flat_put(m->flat, key, val);
        return web;
      }
      to_trie(m); // a key the flat table cannot hold ends the experiment
    }
    m->root = hamt_insert_owned(m->root, key, val, w_hash(key), 0, &replaced);
    return web;
  }

  // The map arrived shared, so this is the first insert of a loop and it has to
  // copy. A flat map copies flat; an empty one becomes flat if the key allows,
  // which is where a map picks its representation.
  if (flat_takes(m->flat, key, val) && (m->flat || m->root->count == 0)) {
    Flat *f = m->flat ? flat_copy(m->flat) : flat_new(FLAT_MIN);
    flat_put(f, key, val);
    Value out = map_value(NULL, f, web.tag);
    out.obj->rc = W_OWNED;
    return out;
  }
  Hamt *root = m->flat ? hamt_insert_owned(trie_from_flat(m->flat), key, val, w_hash(key), 0, &replaced)
                       : hamt_insert(m->root, key, val, w_hash(key), 0, &replaced);
  Value out = map_value(root, NULL, web.tag);
  out.obj->rc = W_OWNED;
  return out;
}

// w_web_reserve makes room for n entries in a map that is about to be built.
// Without it a fold rehashes its way up from sixteen — eight grows to reach two
// thousand entries, which is as much work again as the inserts themselves.
//
// Only an empty map is re-shaped, and what comes back is owned: it is brand new,
// so the first insert has nothing to copy. The caller is the fused fold, which
// asks only when it knows both that it owns the accumulator and how many
// elements are coming.
Value w_web_reserve(Value web, size_t n) {
  WMap *m = map_of(web);
  if (m->flat || m->root->count != 0)
    return web;
  size_t cap = FLAT_MIN;
  while (cap - cap / 4 <= n)
    cap *= 2;
  Value out = map_value(NULL, flat_new(cap), web.tag);
  out.obj->rc = W_OWNED;
  return out;
}

Value w_web_forget(Value web, Value key) {
  WMap *m = map_of(web);
  // A flat map forgets flatly. Turning it into a trie to take one key out
  // would cost the whole map, and would leave every later lookup on the slow
  // side of the two representations.
  if (m->flat) {
    if (!flat_holds(key))
      return web; // a flat table holds only immediates and small Twines of them
    Value out;
    if (!flat_lookup(m->flat, key, &out))
      return web;
    Flat *f = flat_copy(m->flat);
    flat_remove(f, key);
    return map_value(NULL, f, web.tag);
  }
  bool removed = false;
  Hamt *root = hamt_remove(m->root, key, w_hash(key), 0, &removed);
  return removed ? map_value(root, NULL, web.tag) : web;
}

// w_web_forget_owned is `forget` for a map the compiler has proved is not
// shared, on the same terms w_web_put_owned has. Taking keys out of a map in a
// loop is as common as putting them in — a frontier shrinking, a set of
// candidates being narrowed — and without this it was the only half of the
// pair that copied.
Value w_web_forget_owned(Value web, Value key) {
  WMap *m = map_of(web);

  if (web.obj->rc == W_OWNED) {
    if (m->flat) {
      if (flat_holds(key))
        flat_remove(m->flat, key);
      return web;
    }
    bool removed = false;
    m->root = hamt_remove(m->root, key, w_hash(key), 0, &removed);
    return web;
  }

  // Shared, so this is the first turn of a loop and it has to copy. What it
  // copies into is owned, and every turn after this one writes through.
  Value out = w_web_forget(web, key);
  if (out.obj == web.obj) {
    // The key was not there, so nothing was copied and the map handed back is
    // still the caller's. Copying it here is what makes the next turn cheap.
    if (m->flat) {
      out = map_value(NULL, flat_copy(m->flat), web.tag);
    } else {
      return web;
    }
  }
  out.obj->rc = W_OWNED;
  return out;
}

static bool map_lookup(Value web, Value key, Value *out) {
  WMap *m = map_of(web);
  if (m->flat)
    // A flat table holds only immediates and small Twines of them, so anything
    // else is absent.
    return flat_holds(key) && flat_lookup(m->flat, key, out);
  return hamt_lookup(m->root, key, w_hash(key), 0, out);
}

Value w_web_get(Value web, Value key) {
  Value out;
  if (map_lookup(web, key, &out))
    return w_held(out);
  return w_stilled();
}

bool w_web_has(Value web, Value key) {
  Value out;
  return map_lookup(web, key, &out);
}

bool w_web_find(Value web, Value key, Value *out) {
  return map_lookup(web, key, out);
}

// The searches look one key up in three maps and write it into two, and the
// key is usually a Twine of state whose hash is a real fraction of each of
// those. These take the hash worked out once, w_hash(key), and use it where
// the map is a trie; a flat map hashes immediates its own cheaper way.
bool w_web_find_hashed(Value web, Value key, uint64_t h, Value *out) {
  WMap *m = map_of(web);
  if (m->flat)
    return flat_holds(key) && flat_lookup(m->flat, key, out);
  return hamt_lookup(m->root, key, h, 0, out);
}

// w_web_trie_hash is the key's w_hash when the map is a trie, which is the
// only representation that reads it, and 0 for a flat map, which hashes its
// own cheaper way and is never handed this.
uint64_t w_web_trie_hash(Value web, Value key) {
  return map_of(web)->flat ? 0 : w_hash(key);
}

// w_web_put_hashed is `put` on a map someone else may still hold, with the
// key's w_hash already worked out — which `tend` has, from the lookup it did
// first.
Value w_web_put_hashed(Value web, Value key, uint64_t h, Value val) {
  WMap *m = map_of(web);
  if (m->flat)
    return w_web_put(web, key, val);
  bool replaced = false;
  Hamt *root = hamt_insert(m->root, key, val, h, 0, &replaced);
  return map_value(root, NULL, web.tag);
}

Value w_web_put_owned_hashed(Value web, Value key, uint64_t h, Value val) {
  WMap *m = map_of(web);
  if (web.obj->rc == W_OWNED && !m->flat && !immediate(key)) {
    bool replaced = false;
    m->root = hamt_insert_owned(m->root, key, val, h, 0, &replaced);
    return web;
  }
  return w_web_put_owned(web, key, val);
}

size_t w_web_size(Value web) {
  WMap *m = map_of(web);
  return m->flat ? m->flat->count : m->root->count;
}

// Collecting entries into Threads. The entries come out in ascending key
// order: a map has no order of its own, and picking one costs a sort but makes
// a program's output depend on what it put in rather than on how the runtime
// happened to store it — including which of the two representations it used.
typedef struct {
  Cell *cells;
  size_t len;
} Collect;

static void collect_entry(void *ctx, Value key, Value val) {
  Collect *c = (Collect *)ctx;
  c->cells[c->len].key = key;
  c->cells[c->len].val = val;
  c->len++;
}

static int cell_cmp(const void *a, const void *b) {
  return w_compare(((const Cell *)a)->key, ((const Cell *)b)->key);
}

// An immediate key is one machine word once biased, and a whole map's keys have
// one type, so entries can be ordered without a comparison function at all. It
// is worth the code: a program that reads back every map it builds spends real
// time here, and qsort's indirect call per comparison is most of it.
static uint64_t sort_key(Value v) {
  switch (v.tag) {
  case W_EARTH:
    // Flipping the sign bit makes unsigned order agree with signed.
    return (uint64_t)v.earth ^ 0x8000000000000000ULL;
  case W_KNOT:
    return ((uint64_t)(uint32_t)(v.knot.row ^ INT32_MIN) << 32) |
           (uint32_t)(v.knot.col ^ INT32_MIN);
  case W_FIRE:
    return v.fire;
  default:
    return v.spirit ? 1 : 0;
  }
}

// A rank is a key's ordering value and where its entry sits. The sort moves
// these and not the entries: sixteen bytes rather than thirty-two, four to a
// cache line rather than two, and a map's cells never move at all.
typedef struct {
  uint64_t key;
  uint32_t at;
} Rank;

// ranks_sort orders by an eight-byte key, which a radix sort does in a fixed
// number of passes over the array instead of n log n comparisons.
//
// Only the bytes that actually differ get a pass. Keys agree on their high bits
// far more often than not — every Earth key a program builds is small and
// positive, so five of the eight bytes are the same in all of them — and
// skipping those is most of what makes this quick. A map read back after being
// built is a thing Advent of Code does constantly, and this was a quarter of
// one benchmark's running time.
//
// It returns where the sorted ranks ended up, which is either the array it was
// given or the scratch it borrowed, depending on how many passes ran. Handing
// the pointer back rather than copying saves a whole pass over the array on any
// key that needs an odd number of them, which is most of them. Whatever comes
// back in *scratch is the caller's to release.
static Rank *ranks_sort(Rank *a, size_t n, Rank **scratch) {
  *scratch = NULL;
  if (n < 2)
    return a;
  if (n <= 32) {
    for (size_t i = 1; i < n; i++) {
      Rank held = a[i];
      size_t j = i;
      while (j > 0 && held.key < a[j - 1].key) {
        a[j] = a[j - 1];
        j--;
      }
      a[j] = held;
    }
    return a;
  }

  uint64_t ones = 0, zeros = ~(uint64_t)0;
  for (size_t i = 0; i < n; i++) {
    ones |= a[i].key;
    zeros &= a[i].key;
  }
  uint64_t varying = ones ^ zeros; // a bit is set where the keys disagree
  if (varying == 0)
    return a;

  Rank *tmp = (Rank *)w_alloc(sizeof(Rank) * n);
  *scratch = tmp;
  Rank *src = a, *dst = tmp;
  for (int shift = 0; shift < 64; shift += 8) {
    if (((varying >> shift) & 0xff) == 0)
      continue;
    uint32_t count[257];
    memset(count, 0, sizeof count);
    for (size_t i = 0; i < n; i++)
      count[((src[i].key >> shift) & 0xff) + 1]++;
    for (int d = 0; d < 256; d++)
      count[d + 1] += count[d];
    for (size_t i = 0; i < n; i++)
      dst[count[(src[i].key >> shift) & 0xff]++] = src[i];
    Rank *swap = src;
    src = dst;
    dst = swap;
  }
  return src;
}

// Entries is a map's contents ready to be read in ascending key order.
//
// For a flat map the cells *are* the table — nothing is copied to get here, and
// the order says which slot to visit next. For a trie they have to be gathered
// first, since walking one is a callback. Either way the entries stay put and
// only the order is sorted.
typedef struct {
  const Flat *flat;  // a flat map, read where it lies
  const Cell *cells; // a trie's entries, gathered; NULL when flat is set
  const Rank *order; // NULL when the entries are already in the order wanted
  size_t len;
  Cell *cells_owned; // gathered entries, when they had to be gathered
  Rank *ranks;       // the two rank arrays the sort ping-ponged between
  Rank *ranks_spare;
} Entries;

// An entry comes back by value rather than by pointer, because a packed table
// has no Cell to point at — it has the two payloads and the tags to read them
// with, which is the whole saving.
static inline Cell entry_at(const Entries *e, size_t i) {
  size_t at = e->order ? e->order[i].at : i;
  if (e->flat) {
    Cell c = {flat_key(e->flat, at), flat_val(e->flat, at)};
    return c;
  }
  return e->cells[at];
}

static void entries_release(Entries *e) {
  if (e->cells_owned)
    w_free(e->cells_owned, sizeof(Cell) * e->len);
  if (e->ranks)
    w_free(e->ranks, sizeof(Rank) * e->len);
  if (e->ranks_spare)
    w_free(e->ranks_spare, sizeof(Rank) * e->len);
}

// web_entries_of puts a map's contents in ascending key order. It is what every
// way of reading a whole map is built on.
static Entries web_entries_of(Value web) {
  WMap *m = map_of(web);
  size_t n = w_web_size(web);
  Entries e;
  e.flat = NULL;
  e.cells = NULL;
  e.order = NULL;
  e.len = n;
  e.cells_owned = NULL;
  e.ranks = NULL;
  e.ranks_spare = NULL;
  if (n == 0)
    return e;

  if (m->flat) {
    // A flat table holds only immediate keys, and its slots are not dense, so
    // the ranks carry the slot numbers and the table is read where it lies.
    // Nothing is copied to get here.
    e.ranks = (Rank *)w_alloc(sizeof(Rank) * n);
    size_t j = 0;
    for (size_t i = 0; i < m->flat->cap; i++) {
      if (flat_vacant(m->flat, i))
        continue;
      // A Twine key's word is already its order (see TWINE_KEY), and reading
      // it back as a Twine to ask would build one per entry.
      e.ranks[j].key = (m->flat->keyTag & TWINE_KEY) && m->flat->pairs
                           ? (uint64_t)m->flat->pairs[i].key ^ 0x8000000000000000ULL
                           : sort_key(flat_key(m->flat, i));
      e.ranks[j].at = (uint32_t)i;
      j++;
    }
    e.order = ranks_sort(e.ranks, n, &e.ranks_spare);
    e.flat = m->flat;
    return e;
  }

  // Walking a trie is a callback, so its entries have to be gathered first.
  e.cells_owned = (Cell *)w_alloc(sizeof(Cell) * n);
  Collect c;
  c.cells = e.cells_owned;
  c.len = 0;
  hamt_walk(m->root, collect_entry, &c);
  e.cells = e.cells_owned;

  // Every key in a map has the same type, so the first one decides. A key that
  // is not an immediate has no one-word ordering, so it keeps the comparison
  // sort — and pays for it, which is the argument for keying on Earths.
  if (immediate(e.cells_owned[0].key)) {
    e.ranks = (Rank *)w_alloc(sizeof(Rank) * n);
    for (size_t i = 0; i < n; i++) {
      e.ranks[i].key = sort_key(e.cells_owned[i].key);
      e.ranks[i].at = (uint32_t)i;
    }
    e.order = ranks_sort(e.ranks, n, &e.ranks_spare);
  } else if (e.cells_owned[0].key.tag == W_AIR && n > 1) {
    // Text keys — node names, words, a whole puzzle's worth of labels — sort
    // by their first eight bytes read as one big-endian word, which the radix
    // sort does without a comparison. Most keys differ there; the few that
    // tie are put in order by the full comparison afterwards.
    e.ranks = (Rank *)w_alloc(sizeof(Rank) * n);
    for (size_t i = 0; i < n; i++) {
      const WAir *a = (const WAir *)e.cells_owned[i].key.obj;
      uint64_t k = 0;
      for (size_t b = 0; b < 8; b++)
        k = (k << 8) | (b < a->len ? (unsigned char)a->bytes[b] : 0);
      e.ranks[i].key = k;
      e.ranks[i].at = (uint32_t)i;
    }
    Rank *ord = ranks_sort(e.ranks, n, &e.ranks_spare);
    for (size_t lo = 0; lo < n;) {
      size_t hi = lo + 1;
      while (hi < n && ord[hi].key == ord[lo].key)
        hi++;
      for (size_t i = lo + 1; i < hi; i++) {
        Rank held = ord[i];
        size_t j = i;
        while (j > lo && w_compare(e.cells_owned[held.at].key,
                                   e.cells_owned[ord[j - 1].at].key) < 0) {
          ord[j] = ord[j - 1];
          j--;
        }
        ord[j] = held;
      }
      lo = hi;
    }
    e.order = ord;
  } else if (n > 1) {
    qsort(e.cells_owned, n, sizeof(Cell), cell_cmp);
  }
  return e;
}

// w_web_entries hands back the keys and the values as two parallel arrays, in
// the same order `items` would give. A fused loop over `items` walks these
// instead of a Thread of Twines, so the pair a fold immediately takes apart is
// never built. See internal/codegen/fuse.go.
size_t w_web_entries(Value web, Value **keys, Value **vals) {
  Entries e = web_entries_of(web);
  size_t n = e.len ? e.len : 1;
  Value *ks = (Value *)w_alloc(sizeof(Value) * n);
  Value *vs = (Value *)w_alloc(sizeof(Value) * n);
  for (size_t i = 0; i < e.len; i++) {
    Cell c = entry_at(&e, i);
    ks[i] = c.key;
    vs[i] = c.val;
  }
  entries_release(&e);
  *keys = ks;
  *vals = vs;
  return e.len;
}

static Value web_collect(Value web, int which) {
  Entries e = web_entries_of(web);
  size_t n = e.len ? e.len : 1;
  Value *items = (Value *)w_alloc(sizeof(Value) * n);
  for (size_t i = 0; i < e.len; i++) {
    Cell c = entry_at(&e, i);
    switch (which) {
    case 0:
      items[i] = c.key;
      break;
    case 1:
      items[i] = c.val;
      break;
    default: {
            Value pair0 = c.key, pair1 = c.val;
      items[i] = w_twine2(pair0, pair1);
      break;
    }
    }
  }
  size_t len = e.len;
  entries_release(&e);
  return w_thread(items, len);
}

Value w_web_keys(Value web) { return web_collect(web, 0); }
Value w_web_vals(Value web) { return web_collect(web, 1); }
Value w_web_pairs(Value web) { return web_collect(web, 2); }

// w_web_equal compares two maps by content, independently of insertion order.
typedef struct {
  Value other;
  bool same;
} Compare;

static void compare_entry(void *ctx, Value key, Value val) {
  Compare *c = (Compare *)ctx;
  if (!c->same)
    return;
  Value found;
  if (!map_lookup(c->other, key, &found) || !w_equal(val, found))
    c->same = false;
}

bool w_web_equal(Value a, Value b) {
  if (w_web_size(a) != w_web_size(b))
    return false;
  WMap *m = map_of(a);
  if (m->flat) {
    for (size_t i = 0; i < m->flat->cap; i++) {
      Value found;
      if (flat_vacant(m->flat, i))
        continue;
      if (!map_lookup(b, flat_key(m->flat, i), &found) ||
          !w_equal(flat_val(m->flat, i), found))
        return false;
    }
    return true;
  }
  Compare c;
  c.other = b;
  c.same = true;
  hamt_walk(m->root, compare_entry, &c);
  return c.same;
}

// ------------------------------------------------------------------ taveren

// A leftist heap: the right spine is kept short, so merging two heaps costs
// O(log n) and both push and pop are merges.
typedef struct Heap Heap;
struct Heap {
  Value item;
  Heap *left, *right;
  int rank; // length of the right spine
};

typedef struct {
  WObj obj;
  Heap *root;
  size_t count;
} WHeap;

static Value heap_value(Heap *root, size_t count) {
  WHeap *h = (WHeap *)w_alloc(sizeof(WHeap));
  h->obj.rc = W_SHARED;
  h->obj.kind = W_TAVEREN;
  h->root = root;
  h->count = count;
  Value v;
  v.tag = W_TAVEREN;
  v.obj = &h->obj;
  return v;
}

static int heap_rank(Heap *h) { return h ? h->rank : 0; }

static Heap *heap_merge(Heap *a, Heap *b) {
  if (!a)
    return b;
  if (!b)
    return a;
  if (w_compare(b->item, a->item) < 0) {
    Heap *tmp = a;
    a = b;
    b = tmp;
  }
  Heap *merged = heap_merge(a->right, b);

  Heap *out = (Heap *)w_alloc(sizeof(Heap));
  out->item = a->item;
  if (heap_rank(a->left) >= heap_rank(merged)) {
    out->left = a->left;
    out->right = merged;
  } else {
    out->left = merged;
    out->right = a->left;
  }
  out->rank = heap_rank(out->right) + 1;
  return out;
}

static Heap *heap_single(Value v) {
  Heap *h = (Heap *)w_alloc(sizeof(Heap));
  h->item = v;
  h->left = NULL;
  h->right = NULL;
  h->rank = 1;
  return h;
}

Value w_taveren_empty(void) { return heap_value(NULL, 0); }

Value w_taveren_push(Value heap, Value item) {
  WHeap *h = (WHeap *)heap.obj;
  return heap_value(heap_merge(h->root, heap_single(item)), h->count + 1);
}

// w_taveren_pop yields Held (smallest, rest), or Stilled when empty.
Value w_taveren_pop(Value heap) {
  WHeap *h = (WHeap *)heap.obj;
  if (!h->root)
    return w_stilled();
  Value rest = heap_value(heap_merge(h->root->left, h->root->right), h->count - 1);
    Value pair0 = h->root->item, pair1 = rest;
  return w_held(w_twine2(pair0, pair1));
}

size_t w_taveren_size(Value heap) { return ((WHeap *)heap.obj)->count; }

// heap_merge_owned is heap_merge for two heaps nothing else can see. It rewires
// the nodes it already has rather than allocating a copy of each one along the
// path, which is what makes a frontier of millions of entries cost the entries
// and nothing more.
static Heap *heap_merge_owned(Heap *a, Heap *b) {
  if (!a)
    return b;
  if (!b)
    return a;
  if (w_compare(b->item, a->item) < 0) {
    Heap *tmp = a;
    a = b;
    b = tmp;
  }
  Heap *merged = heap_merge_owned(a->right, b);
  if (heap_rank(a->left) >= heap_rank(merged)) {
    a->right = merged;
  } else {
    a->right = a->left;
    a->left = merged;
  }
  a->rank = heap_rank(a->right) + 1;
  return a;
}

// ---------------------------------------------------------------------- skim

// skim walks outwards from a start node, cheapest first, and returns the
// cost of reaching every node it can. `step` answers with the (cost, node)
// pairs leading out of a node, so the caller describes the graph and never
// builds one.
//
// It lives here rather than with the other verbs because it is made entirely
// out of the two structures above, and because it owns both outright: nothing
// outside this function ever sees the frontier, and the distance map does not
// escape until it is returned. That is ownership by construction rather than
// by an analysis, so both are updated in place — the frontier is a bare heap
// with no wrapper allocated per push, and settling a node writes through the
// map instead of path-copying it. Over a 600x600 grid graph — 360,000 nodes —
// that is 263 MB against the 2.2 GB it took when both were persistent.
// ------------------------------------------------------- search frontier

static bool pq_less(const WPQItem *a, const WPQItem *b) {
  if (a->pri != b->pri)
    return a->pri < b->pri;
  if (a->cost != b->cost)
    return a->cost < b->cost;
  return a->seq < b->seq;
}

static void heap_insert(WPQ *q, WPQItem it) {
  if (q->len == q->cap) {
    q->cap = q->cap ? q->cap * 2 : 256;
    q->items = (WPQItem *)realloc(q->items, sizeof(WPQItem) * q->cap);
    if (!q->items)
      w_fail("out of memory in a search's frontier");
  }
  size_t i = q->len++;
  while (i > 0) {
    size_t up = (i - 1) / 2;
    if (!pq_less(&it, &q->items[up]))
      break;
    q->items[i] = q->items[up];
    i = up;
  }
  q->items[i] = it;
}

// The ring may span this many costs at most before the frontier gives up on it.
#define PQ_RING_MAX ((size_t)1 << 16)

static void bucket_put(WPQBucket *b, WPQItem it) {
  if (b->len == b->cap) {
    if (b->head > 0) {
      memmove(b->v, b->v + b->head, sizeof(WPQItem) * (b->len - b->head));
      b->len -= b->head;
      b->head = 0;
    }
    if (b->len == b->cap) {
      b->cap = b->cap ? b->cap * 2 : 16;
      b->v = (WPQItem *)realloc(b->v, sizeof(WPQItem) * b->cap);
      if (!b->v)
        w_fail("out of memory in a search's frontier");
    }
  }
  b->v[b->len++] = it;
}

static void buckets_free(WPQ *q) {
  for (size_t i = 0; i < q->nb; i++)
    free(q->buckets[i].v);
  free(q->buckets);
  q->buckets = NULL;
  q->nb = 0;
  q->queued = 0;
}

// to_heap moves everything queued in the buckets to the heap, in cost then age
// order, which keeps the order the pops come out in.
static void to_heap(WPQ *q) {
  q->heap = true;
  for (size_t n = 0, c = 0; n < q->queued; c++) {
    WPQBucket *b = &q->buckets[(size_t)(q->base + (int64_t)c) & (q->nb - 1)];
    for (size_t i = b->head; i < b->len; i++, n++)
      heap_insert(q, b->v[i]);
  }
  buckets_free(q);
}

// ring_fit makes the ring wide enough for cost, or answers false when it would
// be too wide.
static bool ring_fit(WPQ *q, int64_t cost) {
  size_t span = (size_t)(cost - q->base) + 1;
  if (span <= q->nb)
    return true;
  if (span > PQ_RING_MAX)
    return false;
  size_t nb = q->nb ? q->nb : 64;
  while (nb < span)
    nb *= 2;
  WPQBucket *fresh = (WPQBucket *)calloc(nb, sizeof(WPQBucket));
  if (!fresh)
    return false;
  // A bucket holds one cost, so it moves whole to where that cost goes now.
  for (size_t n = 0, c = 0; n < q->queued; c++) {
    int64_t at = q->base + (int64_t)c;
    WPQBucket *b = &q->buckets[(size_t)at & (q->nb - 1)];
    n += b->len - b->head;
    fresh[(size_t)at & (nb - 1)] = *b;
    *b = (WPQBucket){0};
  }
  for (size_t i = 0; i < q->nb; i++)
    free(q->buckets[i].v);
  free(q->buckets);
  q->buckets = fresh;
  q->nb = nb;
  return true;
}

void w_pq_push(WPQ *q, int64_t pri, int64_t cost, size_t at) {
  WPQItem it = {pri, cost, q->seq++, at};
  if (!q->heap) {
    // An empty ring can start anywhere: whatever comes next pops next.
    if (q->queued == 0)
      q->base = cost;
    if (pri == cost && cost >= q->base && ring_fit(q, cost)) {
      bucket_put(&q->buckets[(size_t)cost & (q->nb - 1)], it);
      q->queued++;
      return;
    }
    to_heap(q);
  }
  heap_insert(q, it);
}

bool w_pq_pop(WPQ *q, WPQItem *out) {
  if (!q->heap) {
    if (q->queued == 0)
      return false;
    for (;;) {
      WPQBucket *b = &q->buckets[(size_t)q->base & (q->nb - 1)];
      if (b->head < b->len) {
        *out = b->v[b->head++];
        if (b->head == b->len)
          b->head = b->len = 0;
        q->queued--;
        return true;
      }
      q->base++;
    }
  }
  if (q->len == 0)
    return false;
  *out = q->items[0];
  WPQItem last = q->items[--q->len];
  size_t i = 0;
  for (;;) {
    size_t l = 2 * i + 1;
    if (l >= q->len)
      break;
    size_t m = l;
    if (l + 1 < q->len && pq_less(&q->items[l + 1], &q->items[l]))
      m = l + 1;
    if (!pq_less(&q->items[m], &last))
      break;
    q->items[i] = q->items[m];
    i = m;
  }
  if (q->len > 0)
    q->items[i] = last;
  return true;
}

void w_pq_free(WPQ *q) {
  buckets_free(q);
  free(q->items);
  q->items = NULL;
  q->len = q->cap = 0;
}

// ------------------------------------------------------- search seen-table
//
// See WSeen in weave.h. Both arrays are malloc'd rather than taken from the
// arena, which is what lets a search write to the table while a step call's
// region is open: nothing here is released with it.

#define SEEN_TAG 0xffffffff00000000ULL

// The kinds of coordinate the dense index knows. A key's shape decides which
// numbers it is read as; two keys of different shapes are never equal.
enum { SEEN_NONE, SEEN_KNOT, SEEN_PAIR, SEEN_TRIPLE, SEEN_EARTH };

// The dense box may hold this many points at most — 128 MB of indexes — and
// no more than this many times the entries it indexes, past a floor, so that a
// search over a few far-apart points falls back to hashing rather than
// allocating the empty space between them.
#define SEEN_DENSE_MAX ((int64_t)1 << 25)
#define SEEN_DENSE_SPARSE 16
#define SEEN_DENSE_FLOOR ((int64_t)1 << 16)

// seen_coord reads a key as a coordinate, answering its shape and filling c,
// or SEEN_NONE when it is not one.
static inline int seen_coord(Value v, int64_t c[3]) {
  switch (v.tag) {
  case W_KNOT:
    c[0] = v.knot.row;
    c[1] = v.knot.col;
    return SEEN_KNOT;
  case W_EARTH:
    c[0] = v.earth;
    return SEEN_EARTH;
  case W_TWINE: {
    size_t n = w_twine_len(v);
    if (n != 2 && n != 3)
      return SEEN_NONE;
    for (size_t i = 0; i < n; i++) {
      Value x = w_twine_at(v, i);
      if (x.tag != W_EARTH)
        return SEEN_NONE;
      c[i] = x.earth;
    }
    return n == 2 ? SEEN_PAIR : SEEN_TRIPLE;
  }
  default:
    return SEEN_NONE;
  }
}

static inline int seen_dims(int shape) {
  return shape == SEEN_EARTH ? 1 : shape == SEEN_TRIPLE ? 3 : 2;
}

// seen_cell is where a coordinate's index lives in the box, or -1 outside it.
static inline int64_t seen_cell(const WSeen *s, const int64_t c[3]) {
  int64_t at = 0;
  for (int d = 0; d < s->dims; d++) {
    int64_t off = c[d] - s->lo[d];
    if (off < 0 || off >= s->side[d])
      return -1;
    at = at * s->side[d] + off;
  }
  return at;
}

static void seen_slot(uint64_t *slots, size_t mask, uint64_t h, size_t at);

// seen_hashed gives the dense index up and builds the hashed one from the
// entries, which carry their hashes for exactly this.
static void seen_hashed(WSeen *s) {
  free(s->cells);
  s->cells = NULL;
  s->dense = -1;
  size_t cap = 1024;
  while (cap < 2 * (s->len + 1))
    cap *= 2;
  s->slots = (uint64_t *)calloc(cap, sizeof(uint64_t));
  if (!s->slots)
    w_fail("out of memory in a search");
  s->mask = cap - 1;
  for (size_t k = 0; k < s->len; k++)
    seen_slot(s->slots, s->mask, s->e[k].hash, k);
}

// seen_grow makes the box take in c, at least doubling each side it has to
// stretch, and moves the indexes across. False when the box would be too big
// or too empty, and then nothing has changed.
static bool seen_grow(WSeen *s, const int64_t c[3]) {
  int64_t lo[3], side[3], total = 1;
  for (int d = 0; d < s->dims; d++) {
    lo[d] = s->lo[d];
    side[d] = s->side[d];
    int64_t hi = lo[d] + side[d]; // one past
    if (c[d] < lo[d] || c[d] >= hi) {
      int64_t grow = side[d] < 16 ? 16 : side[d];
      if (c[d] < lo[d]) {
        int64_t need = lo[d] - c[d];
        lo[d] -= need > grow ? need + grow / 2 : grow;
      } else {
        int64_t need = c[d] - hi + 1;
        hi += need > grow ? need + grow / 2 : grow;
      }
      side[d] = hi - lo[d];
    }
    if (side[d] <= 0 || side[d] > SEEN_DENSE_MAX)
      return false;
    total *= side[d];
    if (total > SEEN_DENSE_MAX)
      return false;
  }
  int64_t room = SEEN_DENSE_FLOOR + SEEN_DENSE_SPARSE * (int64_t)s->len;
  if (total > room)
    return false;
  uint32_t *cells = (uint32_t *)calloc((size_t)total, sizeof(uint32_t));
  if (!cells)
    return false;
  WSeen next = *s;
  memcpy(next.lo, lo, sizeof lo);
  memcpy(next.side, side, sizeof side);
  for (size_t k = 0; k < s->len; k++) {
    int64_t kc[3];
    seen_coord(s->e[k].key, kc);
    cells[seen_cell(&next, kc)] = (uint32_t)(k + 1);
  }
  free(s->cells);
  s->cells = cells;
  memcpy(s->lo, lo, sizeof lo);
  memcpy(s->side, side, sizeof side);
  return true;
}

// Two keys of a search are of one type, so an immediate one is equal to
// another exactly when their bits are; only a boxed key needs w_equal.
static inline bool seen_equal(Value a, Value b) {
  if (a.tag == W_KNOT || a.tag == W_EARTH)
    return a.tag == b.tag && a.earth == b.earth;
  return w_equal(a, b);
}

size_t w_seen_find(const WSeen *s, Value key, uint64_t h) {
  if (s->dense == 1) {
    int64_t c[3];
    if (seen_coord(key, c) != s->shape)
      return W_SEEN_NONE; // a key of another shape is not among them
    int64_t at = seen_cell(s, c);
    if (at < 0 || !s->cells[at])
      return W_SEEN_NONE;
    return (size_t)s->cells[at] - 1;
  }
  if (!s->slots)
    return W_SEEN_NONE;
  uint64_t tag = h & SEEN_TAG;
  for (size_t i = (size_t)h & s->mask;; i = (i + 1) & s->mask) {
    uint64_t slot = s->slots[i];
    if (slot == 0)
      return W_SEEN_NONE;
    if ((slot & SEEN_TAG) == tag) {
      size_t at = (size_t)(uint32_t)slot - 1;
      if (s->e[at].hash == h && seen_equal(s->e[at].key, key))
        return at;
    }
  }
}

static void seen_slot(uint64_t *slots, size_t mask, uint64_t h, size_t at) {
  size_t i = (size_t)h & mask;
  while (slots[i])
    i = (i + 1) & mask;
  slots[i] = (h & SEEN_TAG) | (uint64_t)(at + 1);
}

// w_seen_add appends a key the caller has just failed to find, and answers
// its index. The index is kept under half the slots, so a probe ends soon.
size_t w_seen_add(WSeen *s, Value key, uint64_t h) {
  if (s->len == s->cap) {
    // An index has to fit beside the hash's top half in a slot.
    if (s->len >= (size_t)UINT32_MAX - 1)
      w_fail("too many states in a search");
    s->cap = s->cap ? s->cap * 2 : 256;
    s->e = (WSeenEntry *)realloc(s->e, sizeof(WSeenEntry) * s->cap);
    if (!s->e)
      w_fail("out of memory in a search");
  }
  if (s->dense >= 0) {
    int64_t c[3];
    int shape = seen_coord(key, c);
    if (s->dense == 0 && shape != SEEN_NONE && getenv("WEAVE_SEEN_HASHED") == NULL) {
      // The first key decides. The box starts small, around it.
      s->dense = 1;
      s->shape = (uint8_t)shape;
      s->dims = (uint8_t)seen_dims(shape);
      for (int d = 0; d < s->dims; d++) {
        s->lo[d] = c[d] - 8;
        s->side[d] = 16;
      }
      int64_t total = 1;
      for (int d = 0; d < s->dims; d++)
        total *= s->side[d];
      s->cells = (uint32_t *)calloc((size_t)total, sizeof(uint32_t));
      if (!s->cells)
        w_fail("out of memory in a search");
    }
    if (s->dense == 1) {
      int64_t at = shape == s->shape ? seen_cell(s, c) : -1;
      if (at < 0 && shape == s->shape && seen_grow(s, c))
        at = seen_cell(s, c);
      if (at >= 0) {
        size_t k = s->len++;
        s->cells[at] = (uint32_t)(k + 1);
        s->e[k] = (WSeenEntry){h, key, 0, W_SEEN_NONE, false};
        return k;
      }
      seen_hashed(s);
    } else {
      s->dense = -1;
    }
  }
  if (!s->slots || 2 * (s->len + 1) > s->mask + 1) {
    size_t cap = s->slots ? 2 * (s->mask + 1) : 1024;
    uint64_t *slots = (uint64_t *)calloc(cap, sizeof(uint64_t));
    if (!slots)
      w_fail("out of memory in a search");
    for (size_t k = 0; k < s->len; k++)
      seen_slot(slots, cap - 1, s->e[k].hash, k);
    free(s->slots);
    s->slots = slots;
    s->mask = cap - 1;
  }
  size_t at = s->len++;
  seen_slot(s->slots, s->mask, h, at);
  s->e[at] = (WSeenEntry){h, key, 0, W_SEEN_NONE, false};
  return at;
}

void w_seen_free(WSeen *s) {
  free(s->e);
  free(s->slots);
  free(s->cells);
  *s = (WSeen){0};
}

static Value skim(Value step, Value start, bool region) {
  WStep calls;
  w_step_init(&calls, region);
  WSeen seen = {0};
  // The order nodes were settled in, which is the order the answer is built in:
  // the map comes out the same shape as when it was written as the search went.
  size_t *order = NULL, norder = 0, ordercap = 0;

  WPQ frontier = {0};
  w_pq_push(&frontier, 0, 0, w_seen_add(&seen, start, w_hash(start)));
  WPQItem top;
  while (w_pq_pop(&frontier, &top)) {
    int64_t cost = top.cost;
    if (seen.e[top.at].settled)
      continue;
    seen.e[top.at].settled = true;
    seen.e[top.at].best = cost;
    if (norder == ordercap) {
      ordercap = ordercap ? ordercap * 2 : 256;
      order = (size_t *)realloc(order, sizeof(size_t) * ordercap);
      if (!order)
        w_fail("out of memory in a search");
    }
    order[norder++] = top.at;
    Value node = seen.e[top.at].key;

    // The table and the frontier are malloc'd, so both are written while the
    // step's storage is still there; a state new to the table is copied out
    // first. See WStep.
    WMark m = w_step_open(&calls);
    Value out = w_call(step, &node, 1);
    w_step_called(&calls, m);
    size_t n = w_thread_len(out);
    for (size_t i = 0; i < n; i++) {
      Value edge = w_thread_at(out, i);
      Value next = w_twine_at(edge, 1);
      uint64_t h = w_hash(next);
      size_t at = w_seen_find(&seen, next, h);
      int64_t ahead = cost + w_twine_at(edge, 0).earth;
      if (at == W_SEEN_NONE) {
        at = w_seen_add(&seen, w_step_keep(&calls, next), h);
      } else {
        // A road no cheaper than one already on the frontier would pop after
        // it — the frontier breaks a tie by cost, then by age — and find the
        // node settled, so it is never pushed. That is exact for any costs,
        // negative ones included, since only the order of pops decides.
        if (seen.e[at].settled || seen.e[at].best <= ahead)
          continue;
      }
      seen.e[at].best = ahead;
      w_pq_push(&frontier, ahead, ahead, at);
    }
    w_step_close(&calls, m);
  }
  w_pq_free(&frontier);

  // The answer holds no state the search staged: see w_step_settle.
  w_step_settle(&calls);
  Value dist = w_web_empty();
  dist.obj->rc = W_OWNED;
  for (size_t i = 0; i < norder; i++) {
    WSeenEntry *e = &seen.e[order[i]];
    dist = w_web_put_owned_hashed(dist, w_step_out(&calls, e->key), e->hash, w_earth(e->best));
  }
  w_step_end(&calls);
  free(order);
  w_seen_free(&seen);
  // It belongs to the caller now, who may keep it alongside anything they
  // build from it.
  return w_disown(dist);
}
Value wp_skim(Value step, Value start) { return skim(step, start, false); }
Value wp_skim_r(Value step, Value start) { return skim(step, start, true); }

// ------------------------------------------------------------ evacuation
//
// The two collections whose layouts only this file knows, copied out of a
// region for a loop that carries them. See w_evac in weave.c. A node older
// than the loop is kept where it is, so what a turn copies is only what the
// turns since the last copy built: for a map updated each turn, the path each
// update made, not the map.

static void evac_hamt_through(WEvac *e, Hamt *h);

static Hamt *evac_hamt(WEvac *e, Hamt *h) {
  if (!h)
    return h;
  if (!w_evac_moves(e, h)) {
    if (h->owned)
      evac_hamt_through(e, h);
    return h;
  }
  Hamt *seen = (Hamt *)w_evac_seen(e, h);
  if (seen)
    return seen;
  size_t bytes = sizeof(Hamt) + sizeof(Slot) * h->cap;
  Hamt *n = (Hamt *)w_evac_alloc(e, bytes);
  w_evac_note(e, h, n);
  memcpy(n, h, bytes);
  // Shared from here on: an update through a copy must copy in turn.
  n->owned = false;
  for (uint32_t i = 0; i < h->nslots; i++) {
    if (n->slots[i].is_node) {
      n->slots[i].node = evac_hamt(e, h->slots[i].node);
    } else {
      n->slots[i].leaf.key = w_evac(e, h->slots[i].leaf.key);
      n->slots[i].leaf.val = w_evac(e, h->slots[i].leaf.val);
    }
  }
  return n;
}

// A node older than the region that is still owned was written through during
// the turn, so its slots can name storage younger than itself: a new child, or
// a key or value the turn built. Those are copied out where they stand. The
// node then stops being owned, so the next write through it copies the path,
// into the region, where the next evacuation finds it, and this node is
// walked once rather than on every evacuation.
static void evac_hamt_through(WEvac *e, Hamt *h) {
  h->owned = false;
  for (uint32_t i = 0; i < h->nslots; i++) {
    if (h->slots[i].is_node) {
      h->slots[i].node = evac_hamt(e, h->slots[i].node);
    } else {
      h->slots[i].leaf.key = w_evac(e, h->slots[i].leaf.key);
      h->slots[i].leaf.val = w_evac(e, h->slots[i].leaf.val);
    }
  }
}

// A flat table's arrays are in the arena like its header, so whichever of them
// is moving is copied — a packed array as the numbers it is, a boxed one with
// the values in it carried along. The copies are in the evacuation's staging
// blocks, which the arena must never be handed back, so the table is marked
// foreign. See flat_release.
//
// The header and its arrays need not be the same age: a map written in place
// during a turn may have grown into a new array inside the region while its
// header is older. Then the header stays where it is and is pointed at the
// copy, which is safe for the reason the in-place write was — nothing else can
// see the map.
static Flat *evac_flat(WEvac *e, Flat *f) {
  if (!f)
    return f;
  if (!w_evac_moves(e, f)) {
    if (f->pairs && w_evac_moves(e, f->pairs)) {
      Pair *pairs = (Pair *)w_evac_alloc(e, sizeof(Pair) * f->cap);
      memcpy(pairs, f->pairs, sizeof(Pair) * f->cap);
      f->pairs = pairs;
      f->foreign = true;
    } else if (f->cells && w_evac_moves(e, f->cells)) {
      Cell *cells = (Cell *)w_evac_alloc(e, sizeof(Cell) * f->cap);
      for (size_t i = 0; i < f->cap; i++) {
        cells[i] = f->cells[i];
        if (f->cells[i].key.tag != FLAT_FREE) {
          cells[i].key = w_evac(e, f->cells[i].key);
          cells[i].val = w_evac(e, f->cells[i].val);
        }
      }
      f->cells = cells;
      f->foreign = true;
    }
    return f;
  }
  Flat *seen = (Flat *)w_evac_seen(e, f);
  if (seen)
    return seen;
  Flat *n = (Flat *)w_evac_alloc(e, sizeof(Flat));
  w_evac_note(e, f, n);
  *n = *f;
  if (f->pairs && w_evac_moves(e, f->pairs)) {
    n->pairs = (Pair *)w_evac_alloc(e, sizeof(Pair) * f->cap);
    memcpy(n->pairs, f->pairs, sizeof(Pair) * f->cap);
    n->foreign = true;
  }
  if (f->cells) {
    // Copied whether or not the array is moving, since the values in it can
    // be younger than it. The copy is staging, like the rest.
    n->cells = (Cell *)w_evac_alloc(e, sizeof(Cell) * f->cap);
    n->foreign = true;
    for (size_t i = 0; i < f->cap; i++) {
      if (f->cells[i].key.tag == FLAT_FREE) {
        n->cells[i] = f->cells[i];
        continue;
      }
      n->cells[i].key = w_evac(e, f->cells[i].key);
      n->cells[i].val = w_evac(e, f->cells[i].val);
    }
  }
  return n;
}

// w_evac_map_inside is for a map whose header is not moving. A loop that owns a
// map from before its mark writes through that header, and a turn can hang new
// storage off it: `w_web_reserve` makes a flat table before the loop, and the
// first key the table cannot hold turns it into a trie whose root is in the
// region. The header is pointed at the copies. That is safe for the reason
// the write was: whatever made the header point into the region owned it.
void w_evac_map_inside(WEvac *e, Value v) {
  WMap *m = map_of(v);
  m->root = evac_hamt(e, m->root);
  m->flat = evac_flat(e, m->flat);
}

Value w_evac_map(WEvac *e, Value v) {
  WMap *m = map_of(v);
  WMap *n = (WMap *)w_evac_alloc(e, sizeof(WMap));
  w_evac_note(e, m, n);
  *n = *m;
  n->obj.rc = W_SHARED;
  n->root = evac_hamt(e, m->root);
  n->flat = evac_flat(e, m->flat);
  v.obj = &n->obj;
  return v;
}

static Heap *evac_heapnode(WEvac *e, Heap *h) {
  if (!h || !w_evac_moves(e, h))
    return h;
  Heap *seen = (Heap *)w_evac_seen(e, h);
  if (seen)
    return seen;
  Heap *n = (Heap *)w_evac_alloc(e, sizeof(Heap));
  w_evac_note(e, h, n);
  *n = *h;
  n->item = w_evac(e, h->item);
  n->left = evac_heapnode(e, h->left);
  n->right = evac_heapnode(e, h->right);
  return n;
}

Value w_evac_heap(WEvac *e, Value v) {
  WHeap *h = (WHeap *)v.obj;
  WHeap *n = (WHeap *)w_evac_alloc(e, sizeof(WHeap));
  w_evac_note(e, h, n);
  *n = *h;
  n->obj.rc = W_SHARED;
  n->root = evac_heapnode(e, h->root);
  v.obj = &n->obj;
  return v;
}
