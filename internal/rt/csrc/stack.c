// stack.c — the program runs on a stack of its own, and says so when it runs
// out of it.
//
// A recursion that is not a tail call costs a frame per level, and the
// operating system's default stack is 8 MB: about four hundred thousand levels
// of the smallest function there is, and far fewer of one with locals. Advent
// of Code is full of searches written recursively — a flood fill over a
// million cells, a depth-first walk of a deep tree — that Python only survives
// by raising its own limit, and a C stack overflow is not a message, it is a
// segmentation fault: the program stopped, printed nothing, and exited 255.
//
// So `main` runs the program on a thread whose stack is a gigabyte of address
// space. Pages are only backed as the recursion actually touches them, so a
// program that never recurses deeply pays nothing for it. And the thread
// carries an alternate signal stack, so that when even that runs out the
// SIGSEGV handler still has somewhere to run, and what it says is what
// happened.
#if defined(__APPLE__)
#define _DARWIN_C_SOURCE
#else
#define _GNU_SOURCE
#endif
#include "weave.h"

#include <pthread.h>
#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <unistd.h>

#ifndef MAP_NORESERVE
#define MAP_NORESERVE 0
#endif
#ifndef MAP_ANONYMOUS
#define MAP_ANONYMOUS MAP_ANON
#endif

// The stack the program runs on, and the guard page below it.
static char *g_stack_lo, *g_stack_hi;
static size_t g_guard;

static int (*g_body)(void);
static int g_status;

// A deep recursion and a wild pointer are both a SIGSEGV; the address tells
// them apart. A fault in the guard page, or just past the bottom of the stack,
// is the recursion.
static void on_fault(int sig, siginfo_t *info, void *ctx) {
  (void)ctx;
  char *at = (char *)info->si_addr;
  const char *msg;
  if (g_stack_lo && at >= g_stack_lo - (1 << 20) && at < g_stack_lo + g_guard + (1 << 16)) {
    msg = "weave: the program ran out of stack: a recursion went too deep.\n"
          "  A definition that calls itself other than as the last thing it does uses\n"
          "  a little stack for every level. Make the recursive call the whole answer\n"
          "  (carry the running result as an argument), or walk with `reach`, `skim`,\n"
          "  `flow` or `braid` instead.\n";
  } else if (!g_stack_lo) {
    msg = "weave: the program crashed (a segmentation fault), most likely by running\n"
          "  out of stack in a recursion that went too deep.\n";
  } else {
    msg = "weave: the program crashed (a segmentation fault). That should not happen\n"
          "  to a program that compiled: please report it, with the file.\n";
  }
  // Only async-signal-safe calls from here on.
  ssize_t ignored = write(2, msg, strlen(msg));
  (void)ignored;
  (void)sig;
  _exit(W_EXIT_STACK);
}

static void install_fault_handler(void) {
  static char alt[64 * 1024];
  stack_t ss;
  ss.ss_sp = alt;
  ss.ss_size = sizeof alt;
  ss.ss_flags = 0;
  if (sigaltstack(&ss, NULL) != 0)
    return;
  struct sigaction sa;
  memset(&sa, 0, sizeof sa);
  sa.sa_sigaction = on_fault;
  sa.sa_flags = SA_SIGINFO | SA_ONSTACK;
  sigemptyset(&sa.sa_mask);
  sigaction(SIGSEGV, &sa, NULL);
  sigaction(SIGBUS, &sa, NULL);
}

static void *run_body(void *unused) {
  (void)unused;
  install_fault_handler();
  g_status = g_body();
  return NULL;
}

// How much stack to give the program. A gigabyte by default; WEAVE_STACK sets
// it in bytes. Under a memory ceiling — the editor's `weave trace` — it is a
// sixteenth of the ceiling, 16 MB at the tracer's default: twice what the
// operating system gives, and small enough that a runaway recursion is stopped
// in a moment rather than after it has touched a gigabyte, which matters more
// to ghost text redrawn on every keystroke than depth does.
static size_t stack_size(void) {
  size_t size = (size_t)1 << 30;
  const char *want = getenv("WEAVE_STACK");
  if (want && *want) {
    size_t n = (size_t)strtoull(want, NULL, 10);
    if (n >= (1 << 20))
      size = n;
  }
  const char *cap = getenv("WEAVE_MEM_CAP");
  if (cap && *cap && !(want && *want)) {
    size_t c = (size_t)strtoull(cap, NULL, 10);
    if (c > 0) {
      size = c / 16;
      if (size < (8u << 20))
        size = 8u << 20;
    }
  }
  return size;
}

int w_run(int (*body)(void)) {
  g_body = body;
  size_t size = stack_size();
  long page = sysconf(_SC_PAGESIZE);
  g_guard = page > 0 ? (size_t)page : 4096;

  // The stack is mapped here rather than left to pthread so that it can be
  // MAP_NORESERVE — address space, not memory — and so that its bounds are
  // known to the fault handler.
  char *base = (char *)mmap(NULL, size + g_guard, PROT_READ | PROT_WRITE,
                            MAP_PRIVATE | MAP_ANONYMOUS | MAP_NORESERVE, -1, 0);
  if (base != MAP_FAILED) {
    mprotect(base, g_guard, PROT_NONE);
    g_stack_lo = base + g_guard;
    g_stack_hi = g_stack_lo + size;
    pthread_attr_t attr;
    pthread_t thread;
    if (pthread_attr_init(&attr) == 0 &&
        pthread_attr_setstack(&attr, g_stack_lo, size) == 0 &&
        pthread_create(&thread, &attr, run_body, NULL) == 0) {
      pthread_join(thread, NULL);
      return g_status;
    }
    munmap(base, size + g_guard);
    g_stack_lo = g_stack_hi = NULL;
  }
  // No thread to be had: run where we are, with the ordinary stack, and still
  // say what happened if it runs out.
  install_fault_handler();
  return body();
}
