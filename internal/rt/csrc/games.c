// daemar — the terminal game module's runtime.
//
// Everything impure in a Weave game happens in this file, and almost all of it
// happens inside two functions. `wg_play` and `wg_parley` take the two pure
// functions the program wrote — a step and a draw — and run the loop between
// them: draw the world the player is looking at, find out what they pressed,
// hand both to the step, do it again. Nothing the program wrote leaves the
// process, so the ordering question that sinks a set of loose impure verbs
// ("does draw happen before key or after?") is answered here once instead of
// being the program's problem.
//
// Two things about being testable, because a game that can only be run by hand
// is a game nobody can put in a suite. Raw mode is entered only when standard
// input *is* a terminal, and the alternate screen and cursor hiding are used
// only when standard output is — so under a pipe the same program reads its
// keystrokes from the pipe and writes its frames plainly, which is exactly what
// a test wants and costs the real thing nothing.

#define _POSIX_C_SOURCE 200809L
#include "weave.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <poll.h>
#include <sys/ioctl.h>
#include <termios.h>
#include <time.h>
#include <unistd.h>

// The constructor indices, which must agree with TypeCtors in
// internal/prelude/modules.go: generated code builds and matches these by
// position, so a disagreement is a wrong answer rather than a failure to
// compile. TestModuleConstructorIndicesAgreeWithTheRuntime holds the two lists
// against each other.
enum { HUE_PLAIN = 0, HUE_BLACK, HUE_RED, HUE_GREEN, HUE_YELLOW,
       HUE_BLUE, HUE_PURPLE, HUE_CYAN, HUE_WHITE, HUE_BRIGHT };
enum { KEY_UP = 0, KEY_DOWN, KEY_LEFT, KEY_RIGHT, KEY_ENTER, KEY_SPACE,
       KEY_ESCAPE, KEY_STROKE };
enum { WOVEN = 0, GENTLED = 1 };

// ------------------------------------------------------------------ building

static Value hue_plain(void) { return w_data("Plain", HUE_PLAIN, NULL, 0); }

Value wg_glyph(Value fire, Value fg, Value bg) {
  Value fields[3] = {fire, fg, bg};
  return w_data("glyph", 0, fields, 3);
}

// `paint` is `glyph` for the common case of not caring what is behind.
Value wg_paint(Value fire, Value hue) {
  return wg_glyph(fire, hue, hue_plain());
}

// ----------------------------------------------------------------- the frame

// A Sense is what a ticking frame knows. It is a constructor rather than a pair
// so that it can learn something new — which keys are down, how long they have
// been, how big the terminal is now — without every game's `step` changing
// shape. Read it with `key`, `tick` and `beat`.
Value wg_sense(Value k, Value at) {
  Value fields[2] = {k, at};
  return w_data("sense", 0, fields, 2);
}

Value wg_key(Value s) { return w_data_field(s, 0); }
Value wg_tick(Value s) { return w_data_field(s, 1); }

// `beat n s` is Light once every n frames, which is the whole of how a game
// runs its parts at different speeds: the loop ticks at one rate and everything
// slower than that gates on the frame number. A beat of 0 or less never comes,
// rather than dividing by zero.
Value wg_beat(Value every, Value s) {
  int64_t n = every.earth;
  if (n <= 0)
    return W_SHADOW;
  return (w_data_field(s, 1).earth % n) == 0 ? W_LIGHT : W_SHADOW;
}

// --------------------------------------------------------------------- noise

// mix is splitmix64's finaliser: every input bit reaches every output bit, so
// consecutive numbers come out looking unrelated. That is the whole property a
// game wants — `noise seed c` for column after column has to look scattered.
static uint64_t mix(uint64_t x) {
  x += 0x9E3779B97F4A7C15ULL;
  x = (x ^ (x >> 30)) * 0xBF58476D1CE4E5B9ULL;
  x = (x ^ (x >> 27)) * 0x94D049BB133111EBULL;
  return x ^ (x >> 31);
}

// `noise` is randomness for a language that has nowhere to keep a generator's
// state, and it is better than one here: it needs nothing threaded through the
// world, and asking about the same place twice answers the same thing, so a
// wall drawn this frame is in the same place as the wall you hit next frame.
//
// The top bit goes, so the answer is never negative and `mod` behaves.
Value wg_noise(Value seed, Value n) {
  uint64_t h = mix((uint64_t)seed.earth ^ mix((uint64_t)n.earth));
  return w_earth((int64_t)(h >> 1));
}

// ------------------------------------------------------------- what fits

// The terminal's size, asked once. A game says `rows is tall` at the top of the
// file and everything below it is the right size, which needs this to be the
// same number every time it is read — and it is a value rather than a verb for
// the same reason.
//
// Under a pipe, and anywhere the ioctl is refused, 80 by 24: what a terminal
// was before there was a way to ask, and a size every test can rely on.
//
// WEAVE_COLS and WEAVE_ROWS override both, which is how a game is run at a size
// nobody's window happens to be — a small one to see it whole, a fixed one so a
// recorded transcript is the same on every machine.
static int64_t size_from_env(const char *name, int64_t fallback) {
  const char *s = getenv(name);
  if (!s || !*s)
    return fallback;
  char *end;
  long v = strtol(s, &end, 10);
  if (*end != '\0' || v < 1 || v > 10000)
    return fallback;
  return (int64_t)v;
}

static void winsize_once(int64_t *cols, int64_t *rows) {
  static int64_t w, h;
  static bool asked;
  if (!asked) {
    struct winsize ws;
    w = 80;
    h = 24;
    if (isatty(STDOUT_FILENO) && ioctl(STDOUT_FILENO, TIOCGWINSZ, &ws) == 0 &&
        ws.ws_col > 0 && ws.ws_row > 0) {
      w = ws.ws_col;
      h = ws.ws_row;
    }
    w = size_from_env("WEAVE_COLS", w);
    h = size_from_env("WEAVE_ROWS", h);
    asked = true;
  }
  *cols = w;
  *rows = h;
}

Value wg_wide(void) {
  int64_t w, h;
  winsize_once(&w, &h);
  return w_earth(w);
}

Value wg_tall(void) {
  int64_t w, h;
  winsize_once(&w, &h);
  return w_earth(h);
}

static Value pattern_of(Value *cells, size_t rows, size_t cols) {
  WPattern *p = (WPattern *)w_alloc(sizeof(WPattern));
  p->obj.rc = W_SHARED;
  p->obj.kind = W_PATTERN;
  p->rows = rows;
  p->cols = cols;
  p->cells = cells;
  Value v;
  v.tag = W_PATTERN;
  v.aux = 0;
  v.obj = &p->obj;
  return v;
}

Value wg_blank(Value rows, Value cols, Value g) {
  int64_t r = rows.earth < 0 ? 0 : rows.earth;
  int64_t c = cols.earth < 0 ? 0 : cols.earth;
  size_t n = (size_t)r * (size_t)c;
  Value *cells = (Value *)w_alloc(sizeof(Value) * (n ? n : 1));
  for (size_t i = 0; i < n; i++)
    cells[i] = g;
  return pattern_of(cells, (size_t)r, (size_t)c);
}

// wg_screen lays text out as a screen: one Fire per cell, lines padded to the
// longest with spaces so the result is rectangular, which a Pattern has to be.
Value wg_screen(Value text, Value hue) {
  Value lines = wp_lines(text);
  WThread *ls = (WThread *)lines.obj;
  size_t rows = ls->len, cols = 0;
  for (size_t r = 0; r < rows; r++) {
    Value fires = wp_fires(w_thread_at(lines, r));
    size_t n = w_thread_len(fires);
    if (n > cols)
      cols = n;
  }
  size_t n = rows * cols;
  Value *cells = (Value *)w_alloc(sizeof(Value) * (n ? n : 1));
  Value space = wg_paint(w_fire(' '), hue);
  for (size_t r = 0; r < rows; r++) {
    Value fires = wp_fires(w_thread_at(lines, r));
    size_t len = w_thread_len(fires);
    for (size_t c = 0; c < cols; c++)
      cells[r * cols + c] =
          c < len ? wg_paint(w_thread_at(fires, c), hue) : space;
  }
  return pattern_of(cells, rows, cols);
}

// -------------------------------------------------------------- the terminal

// Two facts, and they are not the same one. `g_exact` says releases can be
// trusted, which is true both when the terminal agreed to report them and when
// one simply turned up carrying an event type — a test feeding the protocol's
// own syntax through a pipe is the second. `g_pushed` says flags were put on a
// real terminal's stack and have to come back off, which is only ever the
// first: writing the pop to a pipe would put it in the program's output.
static bool g_exact;
static bool g_pushed;
static void ask_for_releases(void);

static struct termios g_saved;
static bool g_raw = false;
static bool g_screen = false;

static void leave_terminal(void) {
  if (g_pushed) {
    // The flags went onto the terminal's own stack, so this puts back whatever
    // was there before the game started.
    fputs("\033[<u", stdout);
    fflush(stdout);
    g_pushed = false;
  }
  if (g_raw) {
    tcsetattr(STDIN_FILENO, TCSAFLUSH, &g_saved);
    g_raw = false;
  }
  if (g_screen) {
    // Show the cursor, leave the alternate screen. The order matters: the
    // cursor has to come back before the screen it belongs to goes away.
    fputs("\033[?25h\033[?1049l", stdout);
    fflush(stdout);
    g_screen = false;
  }
}

// enter_terminal puts the terminal into the state a game needs, and only for
// the streams that are terminals. A program under a pipe is left alone, which
// is what makes a game testable.
static void enter_terminal(bool wait_for_keys) {
  if (isatty(STDIN_FILENO) && tcgetattr(STDIN_FILENO, &g_saved) == 0) {
    struct termios raw = g_saved;
    // No line discipline and no echo: a game wants the keystroke, not the line,
    // and it wants to draw the player rather than have the terminal print them.
    raw.c_lflag &= (tcflag_t) ~(ICANON | ECHO | ISIG);
    raw.c_iflag &= (tcflag_t) ~(IXON | ICRNL);
    raw.c_oflag &= (tcflag_t) ~(OPOST);
    // A ticking game must not block on a quiet frame; a waiting one must.
    raw.c_cc[VMIN] = wait_for_keys ? 1 : 0;
    raw.c_cc[VTIME] = 0;
    if (tcsetattr(STDIN_FILENO, TCSAFLUSH, &raw) == 0) {
      g_raw = true;
      atexit(leave_terminal);
      // Only a ticking game asks. A waiting one has a key by definition and
      // nothing to gain from knowing when it came up.
      if (!wait_for_keys && isatty(STDOUT_FILENO))
        ask_for_releases();
    }
  }
  if (isatty(STDOUT_FILENO)) {
    // The alternate screen, so the game does not scroll the shell's history
    // away and the terminal comes back as it was.
    fputs("\033[?1049h\033[?25l", stdout);
    g_screen = true;
    if (!g_raw)
      atexit(leave_terminal);
  }
}

// ------------------------------------------------------------------- drawing

// A growable byte buffer, so a frame reaches the terminal in one write. Drawing
// a screen cell by cell with putchar flickers, because the terminal renders
// what has arrived so far.
typedef struct {
  char *bytes;
  size_t len, cap;
} Frame;

static void frame_put(Frame *f, const char *s, size_t n) {
  if (f->len + n > f->cap) {
    size_t want = f->cap ? f->cap * 2 : 4096;
    while (want < f->len + n)
      want *= 2;
    f->bytes = (char *)realloc(f->bytes, want);
    f->cap = want;
  }
  memcpy(f->bytes + f->len, s, n);
  f->len += n;
}

static void frame_str(Frame *f, const char *s) { frame_put(f, s, strlen(s)); }

// hue_code answers the SGR number for a colour: 30-37 for the eight, 90-97 for
// their bright forms, and 39 for "whatever this terminal was using". `base` is
// 30 for a foreground and 40 for a background, and the bright offset is 60 in
// both, which is the whole of the arithmetic.
static int hue_code(Value h, int base) {
  int bright = 0;
  // `Bright (Bright x)` is as bright as `Bright x`. Nothing stops a program
  // writing it and there is no brighter to go to.
  while (w_data_index(h) == HUE_BRIGHT) {
    bright = 60;
    h = w_data_field(h, 0);
  }
  uint32_t i = w_data_index(h);
  if (i == HUE_PLAIN)
    return base + 9; // 39 or 49: the terminal's own
  return base + (int)(i - HUE_BLACK) + bright;
}

// A UTF-8 encoding of one code point, since a Fire is a rune and a terminal
// takes bytes.
static size_t utf8(uint32_t r, char *out) {
  if (r < 0x80) {
    out[0] = (char)r;
    return 1;
  }
  if (r < 0x800) {
    out[0] = (char)(0xC0 | (r >> 6));
    out[1] = (char)(0x80 | (r & 0x3F));
    return 2;
  }
  if (r < 0x10000) {
    out[0] = (char)(0xE0 | (r >> 12));
    out[1] = (char)(0x80 | ((r >> 6) & 0x3F));
    out[2] = (char)(0x80 | (r & 0x3F));
    return 3;
  }
  out[0] = (char)(0xF0 | (r >> 18));
  out[1] = (char)(0x80 | ((r >> 12) & 0x3F));
  out[2] = (char)(0x80 | ((r >> 6) & 0x3F));
  out[3] = (char)(0x80 | (r & 0x3F));
  return 4;
}

// render writes one frame. The colour escape is emitted only where it changes,
// which for a game screen is most of the bytes saved: a field of one colour
// costs one escape rather than one per cell.
static void render(Value screen) {
  size_t rows = 0, cols = 0;
  w_pattern_shape(screen, &rows, &cols);

  Frame f = {0};
  bool tty = isatty(STDOUT_FILENO);
  if (tty)
    frame_str(&f, "\033[H"); // home, rather than clear: no flicker
  int fg = -1, bg = -1;
  for (size_t r = 0; r < rows; r++) {
    for (size_t c = 0; c < cols; c++) {
      Value cell = w_pattern_cell(screen, (int64_t)r, (int64_t)c);
      Value fire = w_data_field(cell, 0);
      if (tty) {
        int nf = hue_code(w_data_field(cell, 1), 30);
        int nb = hue_code(w_data_field(cell, 2), 40);
        if (nf != fg || nb != bg) {
          char esc[32];
          snprintf(esc, sizeof esc, "\033[%d;%dm", nf, nb);
          frame_str(&f, esc);
          fg = nf;
          bg = nb;
        }
      }
      char buf[4];
      size_t n = utf8((uint32_t)fire.fire, buf);
      frame_put(&f, buf, n);
    }
    frame_str(&f, tty ? "\033[K\r\n" : "\n");
  }
  if (tty)
    frame_str(&f, "\033[0m");

  // A frame the same as the one before it is already on the screen, so writing
  // it again costs the terminal a full repaint for nothing. This is what makes
  // a separate drawing rate unnecessary: a game may tick as fast as its
  // fastest part needs and only pays for the frames that differ.
  //
  // Only at a terminal. Under a pipe every frame is the record of a turn, and
  // a test that ran twenty turns wants twenty frames.
  static char *shown;
  static size_t shown_len;
  if (tty && shown && shown_len == f.len && memcmp(shown, f.bytes, f.len) == 0) {
    free(f.bytes);
    return;
  }
  if (tty) {
    free(shown);
    shown = f.bytes;
    shown_len = f.len;
    fwrite(f.bytes, 1, f.len, stdout);
    fflush(stdout);
    return;
  }
  fwrite(f.bytes, 1, f.len, stdout);
  fflush(stdout);
  free(f.bytes);
}

// --------------------------------------------------------------------- input

// pending reports whether there is something to read without waiting for it.
static bool pending(void) {
  struct pollfd p = {STDIN_FILENO, POLLIN, 0};
  return poll(&p, 1, 0) > 0 && (p.revents & (POLLIN | POLLHUP)) != 0;
}

static const char *key_names[] = {"Up", "Down", "Left", "Right",
                                  "Enter", "Space", "Escape", "Stroke"};

static Value plain_key(int index) {
  return w_data(key_names[index], (uint32_t)index, NULL, 0);
}

static Value stroke(uint32_t r) {
  Value field = w_fire(r);
  return w_data("Stroke", KEY_STROKE, &field, 1);
}

// ------------------------------------------------- which keys are down, and
// ------------------------------------------------- how a terminal can say so
//
// A terminal reports keys *going down* and nothing else. There is no key-up in
// a TTY, and a held key produces the operating system's auto-repeat — one
// press, then 250 to 600 ms of silence, then a stream at 20 to 40 a second.
// Every one of those numbers is the player's setting rather than the game's, so
// a game that moves you once per keypress moves twice as often for a player
// whose keyboard repeats twice as fast. That is a difference in hardware
// wearing the clothes of a difference in skill.
//
// Two answers, and `down` is both of them.
//
// **Where the terminal can say.** The Kitty keyboard protocol reports press,
// repeat and release as separate events. Ask for it with `CSI ? u` and push the
// flags with `CSI > 3 u`; kitty, ghostty, foot, WezTerm and recent Alacritty,
// iTerm2 and Konsole answer. Then "is this key down" is a fact rather than a
// guess, and there is no latch, no overshoot and no stutter.
//
// **Where it cannot.** A key is treated as down until its repeats stop, and how
// long to wait is the whole problem: the wait has to cover the *initial* delay,
// and a wait that long leaves half a second of movement after the player let
// go. So the wait is measured rather than assumed — after three sightings the
// gap between repeats is known, and three of those gaps is a tight window.
//
// **In frames, not milliseconds.** The gap is counted in frames, which is the
// clock the game already has: the loop's own tick. It adapts by construction —
// a 30-a-second repeat against a 20-frame loop is a gap of one frame, a
// 10-a-second repeat is a gap of two, and the window follows — and it makes the
// whole of this deterministic, so a test supplies frames rather than waiting on
// a wall clock.

// How many keys can be down at once. Two hands is eight fingers and a thumb.
#define KEY_SLOTS 12

typedef struct {
  bool used;
  int kind;      // KEY_UP .. KEY_STROKE
  uint32_t fire; // which character, when the kind is KEY_STROKE
  // The exact half: what the terminal said, when it is able to say.
  bool held;
  // The measured half: the frames this key was last seen on, and how many
  // sightings there have been since it was last quiet.
  int64_t last, prev;
  int seen;
  // The frame it came up on, for `loosed`.
  int64_t released;
} KeyState;

static KeyState g_keys[KEY_SLOTS];
static int64_t g_frame;      // which frame the loop is on
// g_exact is declared with the terminal state above.

// slot_for finds or makes the record for one key.
static KeyState *slot_for(int kind, uint32_t fire) {
  KeyState *free_slot = NULL;
  for (int i = 0; i < KEY_SLOTS; i++) {
    KeyState *s = &g_keys[i];
    if (s->used && s->kind == kind && (kind != KEY_STROKE || s->fire == fire))
      return s;
    if (!s->used && !free_slot)
      free_slot = s;
  }
  if (!free_slot) {
    // Every slot taken by a key nobody is holding: the oldest sighting goes.
    free_slot = &g_keys[0];
    for (int i = 1; i < KEY_SLOTS; i++)
      if (g_keys[i].last < free_slot->last)
        free_slot = &g_keys[i];
  }
  *free_slot = (KeyState){0};
  free_slot->used = true;
  free_slot->kind = kind;
  free_slot->fire = fire;
  free_slot->last = free_slot->prev = -1000;
  free_slot->released = -1000;
  return free_slot;
}

// window is how many frames after its last sighting a key is still held.
//
// Three sightings is when the gap between them means anything: the first gap a
// held key produces is the initial delay, not the repeat rate, so it is only
// from the third that the rate is known. Until then a short fixed wait, so a
// tap stays a tap.
static int64_t window(const KeyState *s) {
  if (s->seen >= 3) {
    int64_t gap = s->last - s->prev;
    if (gap < 1)
      gap = 1;
    int64_t w = gap * 3;
    return w > 12 ? 12 : w;
  }
  return 3;
}

// note_key records a key event: `event` is 1 for a press, 2 for a repeat and 3
// for a release, which is what the protocol reports, or 0 where the terminal
// only says that something went down.
static void note_key(int kind, uint32_t fire, int event) {
  // An event type only exists in the protocol's own syntax — a colon
  // sub-parameter — so a key that arrives carrying one is a terminal saying it
  // will report releases, whatever the negotiation did or did not manage. That
  // makes the exact path reachable under a pipe, which is what lets a test
  // supply press and release rather than wait on a real keyboard.
  if (event != 0)
    g_exact = true;
  KeyState *s = slot_for(kind, fire);
  if (event == 3) {
    s->held = false;
    s->released = g_frame;
    s->seen = 0;
    return;
  }
  if (event == 1 || event == 2)
    s->held = true;
  // A sighting after the key had gone quiet starts a new burst, so the gap
  // measured is between repeats and never across a pause.
  if (g_frame - s->last > window(s))
    s->seen = 0;
  s->prev = s->last;
  s->last = g_frame;
  if (s->seen < 3)
    s->seen++;
}

static bool key_is_down(int kind, uint32_t fire) {
  for (int i = 0; i < KEY_SLOTS; i++) {
    KeyState *s = &g_keys[i];
    if (!s->used || s->kind != kind || (kind == KEY_STROKE && s->fire != fire))
      continue;
    if (g_exact)
      return s->held;
    return g_frame - s->last <= window(s);
  }
  return false;
}

static bool key_was_loosed(int kind, uint32_t fire) {
  for (int i = 0; i < KEY_SLOTS; i++) {
    KeyState *s = &g_keys[i];
    if (!s->used || s->kind != kind || (kind == KEY_STROKE && s->fire != fire))
      continue;
    if (g_exact)
      return s->released == g_frame;
    // Without releases, a key comes up when its window runs out — which is one
    // frame past the last it counted as down.
    return g_frame - s->last == window(s) + 1;
  }
  return false;
}

// `down k s` and `loosed k s` answer from the state the frame was read with —
// which is settled once, at the top of the frame, before the step runs. So they
// are constants within a frame, as a pure function of it has to be, and the
// Sense is there to say which frame is being asked about.
//
// What they cost depends on what the terminal will say. Where it reports
// releases they are exact; where it does not, `down` is true until the key's
// repeats stop and `loosed` is the frame that happens on. See the input
// section for how long "stop" is and why it is measured rather than assumed.
Value wg_down(Value k, Value s) {
  (void)s;
  uint32_t fire = 0;
  int kind = (int)w_data_index(k);
  if (kind == KEY_STROKE)
    fire = w_data_field(k, 0).fire;
  return key_is_down(kind, fire) ? W_LIGHT : W_SHADOW;
}

Value wg_loosed(Value k, Value s) {
  (void)s;
  uint32_t fire = 0;
  int kind = (int)w_data_index(k);
  if (kind == KEY_STROKE)
    fire = w_data_field(k, 0).fire;
  return key_was_loosed(kind, fire) ? W_LIGHT : W_SHADOW;
}

// kindOf turns a key's code point into one of the named keys, or a Stroke.
static int kind_of(uint32_t code, uint32_t *fire) {
  *fire = code;
  switch (code) {
  case 13:
  case 10:
    return KEY_ENTER;
  case 32:
    return KEY_SPACE;
  case 27:
    return KEY_ESCAPE;
  default:
    return KEY_STROKE;
  }
}

static Value key_value(int kind, uint32_t fire) {
  if (kind == KEY_STROKE)
    return stroke(fire);
  return plain_key(kind);
}

// read_csi reads what follows `ESC [`, which is a run of digits, semicolons and
// colons and then one letter. Both the arrow a plain terminal sends and every
// key the protocol reports have this shape, so one reader does both.
//
// `p0` is the first parameter and `event` the sub-parameter of the second,
// which is where the protocol puts press, repeat or release. `question` says
// the sequence began `CSI ?`, which marks a terminal answering a question
// rather than a player pressing something.
static bool read_csi(uint32_t *p0, int *event, char *final, bool *question) {
  *p0 = 0;
  *event = 0;
  *question = false;
  int field = 0, sub = 0;
  uint32_t params[3] = {0, 0, 0};
  int subs[3] = {0, 0, 0};
  bool any = false;
  for (int guard = 0; guard < 64; guard++) {
    unsigned char c;
    if (read(STDIN_FILENO, &c, 1) <= 0)
      return false;
    if (c == '?' && !any) {
      *question = true;
      continue;
    }
    if (c >= '0' && c <= '9') {
      any = true;
      if (field < 3) {
        if (sub == 0)
          params[field] = params[field] * 10 + (uint32_t)(c - '0');
        else
          subs[field] = subs[field] * 10 + (c - '0');
      }
      continue;
    }
    if (c == ';') {
      field++;
      sub = 0;
      continue;
    }
    if (c == ':') {
      sub++;
      continue;
    }
    if ((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '~') {
      *final = (char)c;
      *p0 = params[0];
      *event = subs[1];
      return true;
    }
    return false; // something else entirely
  }
  return false;
}

// read_key reads one keypress and records what it means for `down`.
//
// A plain terminal sends an arrow as three bytes — ESC [ A — and a lone ESC for
// the escape key, so the two are told apart by whether anything follows. Under
// the protocol every key arrives as a CSI sequence carrying its code point and
// whether it went down, repeated or came up.
//
// Answers a Hold: Stilled when nothing was there, or when what was there was a
// release, which is a fact for `down` and not a keypress for `key`.
static Value read_key(bool wait) {
  (void)wait;
  unsigned char b;
  ssize_t n = read(STDIN_FILENO, &b, 1);
  if (n <= 0)
    return w_stilled();
  if (b != 27) {
    uint32_t fire;
    int kind = kind_of(b == '\n' ? 13 : b, &fire);
    if (b == 3) // control-C, which raw mode stopped being a signal
      kind = KEY_ESCAPE;
    note_key(kind, fire, 0);
    return w_held(key_value(kind, fire));
  }

  // An escape. What follows says whether it was the escape key.
  if (!pending())
    goto lone_escape;
  unsigned char br;
  if (read(STDIN_FILENO, &br, 1) <= 0 || br != '[')
    goto lone_escape;

  uint32_t p0;
  int event;
  char final;
  bool question;
  if (!read_csi(&p0, &event, &final, &question))
    goto lone_escape;
  if (question)
    return w_stilled(); // a reply to something we asked, not a key

  int kind;
  uint32_t fire = 0;
  switch (final) {
  case 'A':
    kind = KEY_UP;
    break;
  case 'B':
    kind = KEY_DOWN;
    break;
  case 'C':
    kind = KEY_RIGHT;
    break;
  case 'D':
    kind = KEY_LEFT;
    break;
  case 'u':
    kind = kind_of(p0, &fire);
    break;
  default:
    return w_stilled(); // a key this vocabulary has no name for
  }
  note_key(kind, fire, event);
  if (event == 3)
    return w_stilled(); // a release is not a keypress
  return w_held(key_value(kind, fire));

lone_escape:
  note_key(KEY_ESCAPE, 27, 0);
  return w_held(plain_key(KEY_ESCAPE));
}

// ask_for_releases negotiates the Kitty keyboard protocol, which is the only
// way a terminal will tell you a key came *up*.
//
// `CSI ? u` asks what the terminal already reports and `CSI c` asks who it is.
// The second is the point: every terminal answers it, so its reply is the
// signal to stop waiting. A terminal that speaks the protocol answers the first
// with `CSI ? <flags> u` before it gets there; one that does not simply answers
// the second, and nothing has been lost but the milliseconds it took.
//
// `CSI > 3 u` then pushes two flags: disambiguate escape codes, so every key
// has one encoding, and report event types, which is the release. `CSI < u`
// pops them on the way out — the terminal is somebody else's when the game
// ends.
static void ask_for_releases(void) {
  fputs("\033[?u\033[c", stdout);
  fflush(stdout);

  // Its reply, or 200 ms, whichever comes first. This is once, at startup,
  // before the player has had a chance to press anything.
  char buf[64];
  size_t len = 0;
  for (int guard = 0; guard < 200; guard++) {
    struct pollfd p = {STDIN_FILENO, POLLIN, 0};
    if (poll(&p, 1, 1) <= 0)
      continue;
    char c;
    if (read(STDIN_FILENO, &c, 1) <= 0)
      break;
    if (len < sizeof(buf) - 1)
      buf[len++] = c;
    // `CSI ? … u` is the protocol answering; `c` ends the device attributes,
    // which every terminal sends and which therefore ends the wait.
    if (c == 'u' || c == 'c')
      break;
  }
  buf[len] = '\0';
  if (strstr(buf, "\033[?") != NULL && len > 0 && buf[len - 1] == 'u') {
    fputs("\033[>3u", stdout);
    fflush(stdout);
    g_exact = true;
    g_pushed = true;
  }
}

// latest_key is a ticking game's read: everything waiting, and the last of it.
//
// One read a frame was wrong, and measurably so. A held key repeats at the
// operating system's rate — 20 to 40 a second, the player's setting, not the
// game's — and a loop at 20 frames a second took one of them per frame. The
// rest queued. Ten seconds of holding an arrow left the game a hundred
// keypresses behind, still moving long after the key came up, and the
// difference between one player's machine and another's was the difference
// between a game and a wrestling match. Measured before the fix: sixty
// keypresses waiting, forty frames run, forty consumed.
//
// So a frame takes what is there and keeps the most recent, which is what the
// player last asked for. Nothing is left over to be acted on later.
//
// A quiet frame reads nothing at all rather than blocking, which is what makes
// a ticking game tick: `poll` first, so an empty pipe is a frame with no key
// rather than a frame that never happens.
static Value latest_key(void) {
  if (!pending())
    return w_stilled();
  Value key = read_key(false);
  while (pending()) {
    Value more = read_key(false);
    if (!w_is_held(more))
      break; // end of input: nothing more is coming
    key = more;
  }
  return key;
}

// ---------------------------------------------------------------- the loops

static void pace(int64_t fps, struct timespec *last) {
  if (fps <= 0)
    return;
  struct timespec now;
  clock_gettime(CLOCK_MONOTONIC, &now);
  long spent = (long)((now.tv_sec - last->tv_sec) * 1000000000L +
                      (now.tv_nsec - last->tv_nsec));
  long want = (long)(1000000000L / fps);
  if (spent < want) {
    struct timespec nap = {0, want - spent};
    nanosleep(&nap, NULL);
  }
  clock_gettime(CLOCK_MONOTONIC, last);
}

// run is both loops. The only differences are whether the key read waits and
// whether the frame is paced, and holding them apart as two functions would
// mean two copies of the part that matters.
static Value run(int64_t fps, Value step, Value draw, Value world, bool wait,
                 bool tidy) {
  enter_terminal(wait);
  struct timespec last;
  clock_gettime(CLOCK_MONOTONIC, &last);

  Value said = w_air_cstr("");
  int64_t at = 0;
  g_frame = 0;
  for (;;) {
    // Everything the drawing builds is dead the moment it has been rendered,
    // so the turn hands it back. The world is older than the mark, which is
    // what makes this safe for a `draw` that answers part of the world rather
    // than a fresh screen — a release does not reach storage older than the
    // mark it is given. The compiler decides whether to ask: see gameLoop.
    WMark mk;
    if (tidy)
      mk = w_mark();
    render(w_call1(draw, world));
    if (tidy)
      w_release(mk);
    Value key = wait ? read_key(true) : latest_key();
    // A waiting game with nothing left to read is over: the input ended, which
    // under a pipe is a test that ran out of keystrokes and at a terminal
    // cannot happen. A ticking game sees the Stilled and carries on, which is
    // the whole difference between the two.
    if (wait && !w_is_held(key))
      break;

    // A waiting game is handed the Key itself, because it has one by
    // definition. A ticking one is handed the frame: what was pressed, which
    // may be nothing, and which frame this is, so that the parts of the game
    // that move slower than the loop have something to count.
    Value answer = w_call2(step, world,
                           wait ? w_hold_inner(key) : wg_sense(key, w_earth(at)));
    if (w_data_index(answer) == GENTLED) {
      said = w_data_field(answer, 0);
      break;
    }
    world = w_data_field(answer, 0);
    at++;
    g_frame = at;
    if (!wait)
      pace(fps, &last);
  }
  leave_terminal();
  return said;
}

Value wg_play(Value fps, Value step, Value draw, Value world, Value tidy) {
  return run(fps.earth, step, draw, world, false, tidy.spirit);
}

Value wg_parley(Value step, Value draw, Value world, Value tidy) {
  return run(0, step, draw, world, true, tidy.spirit);
}
