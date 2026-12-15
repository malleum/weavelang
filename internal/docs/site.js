// Weave's documentation site: highlighting, live examples, search.
//
// A live example is a ```weave block from the documents. When `weave docs` is
// serving the page it carries a token in <meta name="weave-run">, and the
// examples become editors that compile and run on this machine: the output
// appears under the code and the trace — what every definition came to —
// appears at the end of each line, as an editor shows it. Without the token
// (a page written out with `weave docs -o`) the examples are shown with what
// they print, and say how to make them live.
(function () {
  "use strict";

  var W = window.WEAVE || { verbs: {}, ctors: {}, words: {}, keywords: [], types: {}, search: [] };
  var root = document.body.dataset.root || "";
  var tokenMeta = document.querySelector('meta[name="weave-run"]');
  var TOKEN = tokenMeta ? tokenMeta.content : "";
  var LIVE = !!TOKEN;

  var KEYWORDS = {};
  (W.keywords || []).forEach(function (k) { KEYWORDS[k] = true; });
  var HOLES = { "this": 1, "that": 1, "former": 1, "latter": 1, "fore": 1, "mid": 1, "aft": 1, "it": 1, "_": 1 };

  // ------------------------------------------------------------ theme, menu
  var themeBtn = document.getElementById("theme");
  if (themeBtn) themeBtn.addEventListener("click", function () {
    var cur = document.documentElement.dataset.theme ||
      (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");
    var next = cur === "dark" ? "light" : "dark";
    document.documentElement.dataset.theme = next;
    try { localStorage.setItem("weave-theme", next); } catch (e) {}
  });
  var menuBtn = document.getElementById("menu");
  if (menuBtn) menuBtn.addEventListener("click", function () { document.body.classList.toggle("menu-open"); });

  // ----------------------------------------------------------- highlighting
  function esc(s) {
    return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
  }

  // tokens splits one line of Weave into [kind, text] pairs.
  function tokens(line) {
    var out = [], i = 0, n = line.length;
    while (i < n) {
      var c = line[i], m;
      if (c === "#") { out.push(["com", line.slice(i)]); break; }
      if (c === '"') {
        var j = i + 1;
        while (j < n && line[j] !== '"') { if (line[j] === "\\") j++; j++; }
        out.push(["str", line.slice(i, j + 1)]); i = j + 1; continue;
      }
      if (c === "'" && (m = /^'(\\.|[^'\\])+'/.exec(line.slice(i)))) {
        out.push(["str", m[0]]); i += m[0].length; continue;
      }
      if ((m = /^[0-9][0-9_]*(\.[0-9_]+)?/.exec(line.slice(i)))) {
        out.push(["num", m[0]]); i += m[0].length; continue;
      }
      if ((m = /^[A-Za-z_][A-Za-z0-9_']*/.exec(line.slice(i)))) {
        var w = m[0], kind = "id";
        if (HOLES[w]) kind = "hole";
        else if (KEYWORDS[w]) kind = "kw";
        else if (/^[A-Z]/.test(w)) kind = "type";
        else if (W.verbs[w]) kind = "verb";
        out.push([kind, w]); i += w.length; continue;
      }
      if ((m = /^\s+/.exec(line.slice(i)))) { out.push(["ws", m[0]]); i += m[0].length; continue; }
      out.push(["op", c]); i++;
    }
    return out;
  }

  // highlightLine renders a line; a name at the start of a line followed by
  // `is` or parameters is a definition and is marked as one.
  function highlightLine(line) {
    var ts = tokens(line), html = "", defined = /^[a-z_][A-Za-z0-9_']*(\s+[^=]*)?\s(is|=)(\s|$)/.test(line) || /^(remember|inplace|glimpse)\s+[a-z]/.test(line);
    var first = true;
    for (var k = 0; k < ts.length; k++) {
      var t = ts[k];
      if (t[0] === "ws" || t[0] === "op") { html += esc(t[1]); continue; }
      var cls = "tk-" + t[0];
      if (first && t[0] === "id" && defined) cls += " tk-def";
      if (first && t[0] === "verb" && defined) cls = "tk-id tk-def";
      first = first && (t[0] === "kw" && /^(remember|inplace|glimpse)$/.test(t[1]));
      var data = (t[0] === "verb" || t[0] === "type" || t[0] === "kw" || t[0] === "hole") ? ' data-w="' + esc(t[1]) + '"' : "";
      html += '<span class="' + cls + '"' + data + ">" + esc(t[1]) + "</span>";
    }
    return html;
  }

  function highlight(code) {
    return code.split("\n").map(highlightLine).join("\n");
  }

  // Every Weave block is coloured straight away; a live one is turned into an
  // editor when it scrolls into view.
  document.querySelectorAll("pre.lang-weave code").forEach(function (el) {
    el.innerHTML = highlight(el.textContent);
  });

  // ------------------------------------------------------------ tooltips
  var tip = null;
  function showTip(word, x, y) {
    var html = describe(word);
    if (!html) { hideTip(); return; }
    if (!tip) { tip = document.createElement("div"); tip.className = "tip"; document.body.appendChild(tip); }
    tip.innerHTML = html;
    tip.style.left = Math.min(x + 12, window.scrollX + document.documentElement.clientWidth - 440) + "px";
    tip.style.top = (y + 18) + "px";
    tip.hidden = false;
  }
  function hideTip() { if (tip) tip.hidden = true; }

  function prose(s) {
    return esc(s || "").replace(/`([^`]+)`/g, "<code>$1</code>");
  }

  function describe(w) {
    var v = W.verbs[w];
    if (v) return '<code class="sig">' + esc(w + " :: " + v.s) + "</code>" + (v.a ? '<span class="aka">' + esc(v.a) + "</span> " : "") + prose(v.d);
    var c = W.ctors[w];
    if (c) return '<code class="sig">' + esc(w + " :: " + c.s) + "</code>" + prose(c.d);
    if (W.types[w] !== undefined) return '<code class="sig">' + esc(w) + "</code>" + (W.types[w] ? "a type: <b>" + esc(W.types[w]) + "</b>" : "a type");
    if (W.words[w]) return '<code class="sig">' + esc(w) + "</code>" + prose(W.words[w]);
    return "";
  }

  document.addEventListener("mouseover", function (e) {
    var t = e.target;
    if (t && t.dataset && t.dataset.w && !t.closest(".ed")) {
      var r = t.getBoundingClientRect();
      showTip(t.dataset.w, r.left + window.scrollX, r.top + window.scrollY);
    } else if (!t.closest || !t.closest(".ed")) {
      hideTip();
    }
  });

  // ------------------------------------------------------------- running
  var queue = [], running = 0, MAX = 2;
  var cache = {};

  function run(code, input, done) {
    var key = code + "\u0000" + input;
    if (cache[key]) { done(cache[key]); return; }
    queue.push({ code: code, input: input, key: key, done: done });
    pump();
  }
  function pump() {
    while (running < MAX && queue.length) {
      var job = queue.shift();
      running++;
      (function (job) {
        fetch(root + "api/run", {
          method: "POST",
          headers: { "Content-Type": "application/json", "X-Weave-Token": TOKEN },
          body: JSON.stringify({ code: job.code, input: job.input, trace: true })
        }).then(function (r) {
          if (!r.ok) return r.text().then(function (t) { throw new Error(t || r.statusText); });
          return r.json();
        }).then(function (res) {
          cache[job.key] = res;
          job.done(res);
        }).catch(function (err) {
          job.done({ failed: String(err.message || err) });
        }).finally(function () { running--; pump(); });
      })(job);
    }
  }

  // ------------------------------------------------------------ an editor
  //
  // A textarea over a highlighted <pre>: the textarea holds the caret and the
  // text, transparent; the <pre> underneath shows the colours and, after each
  // line, the trace value. The two share every metric, so they line up.

  function Editor(host, code, opts) {
    opts = opts || {};
    var self = this;
    this.ghost = {};     // line number (1-based) -> html
    this.errors = {};    // line -> message
    this.wrap = document.createElement("div");
    this.wrap.className = "ed";
    this.hl = document.createElement("pre");
    this.hl.className = "ed-hl";
    this.ta = document.createElement("textarea");
    this.ta.className = "ed-ta";
    this.ta.spellcheck = false;
    this.ta.setAttribute("autocapitalize", "off");
    this.ta.setAttribute("autocomplete", "off");
    this.ta.setAttribute("aria-label", "Weave program");
    this.ta.value = code;
    this.wrap.appendChild(this.hl);
    this.wrap.appendChild(this.ta);
    host.appendChild(this.wrap);
    this.render();

    this.ta.addEventListener("input", function () { self.ghost = {}; self.errors = {}; self.render(); if (opts.onChange) opts.onChange(); });
    this.ta.addEventListener("scroll", function () { self.hl.scrollLeft = self.ta.scrollLeft; });
    this.ta.addEventListener("keydown", function (e) {
      if ((e.ctrlKey || e.metaKey) && e.key === "Enter") { e.preventDefault(); if (opts.onRun) opts.onRun(); return; }
      if (e.key === "Tab" && !e.shiftKey) { e.preventDefault(); self.insert("  "); return; }
      if (e.key === "Enter" && !e.ctrlKey && !e.metaKey) {
        var v = self.ta.value, s = self.ta.selectionStart;
        var lineStart = v.lastIndexOf("\n", s - 1) + 1;
        var indent = /^\s*/.exec(v.slice(lineStart, s))[0];
        var before = v.slice(lineStart, s).trimEnd();
        if (/(\bis|=|\bgives|:)$/.test(before) || /^\s*ward\b/.test(before)) indent += "  ";
        e.preventDefault(); self.insert("\n" + indent);
      }
      if (e.key === "Escape") self.ta.blur();
    });
    // Hover: work out which character is under the pointer.
    this.ta.addEventListener("mousemove", function (e) {
      var w = self.wordAt(e);
      if (w) showTip(w, e.pageX, e.pageY); else hideTip();
    });
    this.ta.addEventListener("mouseleave", hideTip);
  }

  Editor.prototype.insert = function (text) {
    var ta = this.ta, s = ta.selectionStart, e = ta.selectionEnd;
    if (document.execCommand && document.execCommand("insertText", false, text)) return;
    ta.value = ta.value.slice(0, s) + text + ta.value.slice(e);
    ta.selectionStart = ta.selectionEnd = s + text.length;
    ta.dispatchEvent(new Event("input"));
  };

  Editor.prototype.value = function () { return this.ta.value; };
  Editor.prototype.setValue = function (v) { this.ta.value = v; this.ghost = {}; this.errors = {}; this.render(); };

  Editor.prototype.metrics = function () {
    if (this._m) return this._m;
    var probe = document.createElement("span");
    probe.textContent = "MMMMMMMMMM";
    probe.style.visibility = "hidden";
    this.hl.appendChild(probe);
    var cw = probe.getBoundingClientRect().width / 10;
    this.hl.removeChild(probe);
    var cs = getComputedStyle(this.ta);
    this._m = { cw: cw, lh: parseFloat(cs.lineHeight), pl: parseFloat(cs.paddingLeft), pt: parseFloat(cs.paddingTop) };
    return this._m;
  };

  Editor.prototype.wordAt = function (e) {
    var m = this.metrics(), r = this.ta.getBoundingClientRect();
    var row = Math.floor((e.clientY - r.top - m.pt + this.ta.scrollTop) / m.lh);
    var col = Math.floor((e.clientX - r.left - m.pl + this.ta.scrollLeft) / m.cw);
    var line = this.ta.value.split("\n")[row];
    if (line === undefined || col < 0 || col >= line.length) return "";
    var ts = tokens(line), at = 0;
    for (var k = 0; k < ts.length; k++) {
      var t = ts[k];
      if (col >= at && col < at + t[1].length) {
        return (t[0] === "verb" || t[0] === "type" || t[0] === "kw" || t[0] === "hole") ? t[1] : "";
      }
      at += t[1].length;
    }
    return "";
  };

  Editor.prototype.render = function () {
    var lines = this.ta.value.split("\n"), html = [];
    for (var i = 0; i < lines.length; i++) {
      var h = highlightLine(lines[i]);
      if (this.errors[i + 1]) h = '<span class="errmark">' + (h || " ") + "</span>";
      if (this.ghost[i + 1]) h += this.ghost[i + 1];
      html.push(h);
    }
    this.hl.innerHTML = html.join("\n") + "\n";
    this.ta.style.height = "";
  };

  // showTrace puts each traced value at the end of its line.
  Editor.prototype.showTrace = function (records) {
    var byLine = {};
    (records || []).forEach(function (r) {
      (byLine[r.line] = byLine[r.line] || []).push(r);
    });
    this.ghost = {};
    for (var line in byLine) {
      var parts = byLine[line].map(function (r) {
        var v = r.value === "" ? '""' : r.value;
        if (v.length > 80) v = v.slice(0, 77) + "…";
        return v;
      });
      var fn = byLine[line].every(function (r) { return r.fn; });
      var cut = byLine[line].some(function (r) { return r.cut; });
      this.ghost[line] = '<span class="ghost' + (fn ? " fn" : "") + (cut ? " cut" : "") + '">' +
        (fn ? ":: " : "→ ") + esc(parts.join("  ·  ")) + "</span>";
    }
    this.render();
  };

  Editor.prototype.showErrors = function (diags) {
    var errs = {};
    (diags || []).forEach(function (d) { if (d.severity === "error") errs[d.line] = d.msg; });
    this.errors = errs;
    this.render();
  };

  // --------------------------------------------------------- a live block

  function airWrap(code) {
    // Reference examples are written as an expression and show what it is
    // through `air`; wrap the last line so a run prints exactly that.
    var lines = code.replace(/\s+$/, "").split("\n");
    var last = lines[lines.length - 1];
    if (/^\S/.test(last) && !/^[a-z_][A-Za-z0-9_']*(\s[^=]*)?\s(is|=)\s/.test(last) && !/^[A-Z]/.test(last)) {
      lines[lines.length - 1] = "air (" + last + ")";
    }
    return lines.join("\n");
  }

  function setupLive(box, auto) {
    if (box.dataset.ready) return;
    box.dataset.ready = "1";
    var src = box.querySelector("pre.src code");
    var original = src.textContent.replace(/\n$/, "");
    var expect = box.dataset.expect;
    var hasExpect = expect !== undefined;
    var input0 = box.dataset.input || "";
    var air = box.dataset.air === "1";

    // Without a compiler to run it, keep the page as written and highlight it.
    if (!LIVE) {
      src.innerHTML = highlight(original);
      var bar0 = document.createElement("div");
      bar0.className = "live-bar";
      bar0.innerHTML = '<button class="copy">Copy</button><span class="offline">Run <code>weave docs</code> to run and change this example here.</span>';
      bar0.querySelector(".copy").onclick = function () { copy(original, this); };
      if (input0) {
        var inp = document.createElement("pre");
        inp.className = "expect";
        inp.innerHTML = "<code>" + esc(input0) + "</code>";
        inp.style.setProperty("--label", "input");
        box.insertBefore(inp, box.querySelector("pre.expect"));
        inp.classList.add("is-input");
      }
      box.appendChild(bar0);
      return;
    }

    var oldExpect = box.querySelector("pre.expect");
    box.innerHTML = "";
    var ed = new Editor(box, original, {
      onRun: function () { go(); },
      onChange: function () { scheduleRerun(); }
    });

    var bar = document.createElement("div");
    bar.className = "live-bar";
    bar.innerHTML = '<button class="run" title="Ctrl+Enter">▶ Run</button>' +
      '<button class="toggle-input">' + (input0 ? "Input" : "Add input") + "</button>" +
      '<button class="toggle-trace">Trace</button>' +
      '<button class="reset" hidden>Reset</button>' +
      '<button class="copy">Copy</button>' +
      '<span class="status"></span>';
    box.appendChild(bar);

    var io = document.createElement("div");
    io.className = "io" + (input0 ? " with-input" : "");
    io.innerHTML =
      '<div class="io-pane in"' + (input0 ? "" : " hidden") + '><div class="io-label"><span>Input (Source)</span></div><textarea spellcheck="false"></textarea></div>' +
      '<div class="io-pane out"><div class="io-label"><span>Output</span><span class="match"></span></div><pre class="muted">' +
      (hasExpect ? esc(expect) : "Run to see the output.") + "</pre></div>";
    box.appendChild(io);
    var inTa = io.querySelector("textarea");
    inTa.value = input0;
    inTa.addEventListener("input", scheduleRerun);
    var outPre = io.querySelector(".out pre");
    var match = io.querySelector(".match");
    var status = bar.querySelector(".status");
    var traceBox = document.createElement("div");
    traceBox.className = "trace-table";
    traceBox.hidden = true;
    box.appendChild(traceBox);

    bar.querySelector(".run").onclick = go;
    bar.querySelector(".copy").onclick = function () { copy(ed.value(), this); };
    bar.querySelector(".reset").onclick = function () {
      ed.setValue(original); inTa.value = input0; this.hidden = true; go();
    };
    bar.querySelector(".toggle-input").onclick = function () {
      var pane = io.querySelector(".in");
      pane.hidden = !pane.hidden;
      io.classList.toggle("with-input", !pane.hidden);
      if (!pane.hidden) inTa.focus();
    };
    bar.querySelector(".toggle-trace").onclick = function () { traceBox.hidden = !traceBox.hidden; };

    var timer = null, seq = 0;
    function scheduleRerun() {
      bar.querySelector(".reset").hidden = ed.value() === original && inTa.value === input0;
      clearTimeout(timer);
      timer = setTimeout(go, 650);
    }

    function go() {
      clearTimeout(timer);
      var mine = ++seq;
      var code = ed.value();
      status.className = "status";
      status.textContent = "running…";
      run(air ? airWrap(code) : code, inTa.value, function (res) {
        if (mine !== seq) return;
        show(res);
      });
    }

    function show(res) {
      if (res.failed) {
        status.className = "status bad";
        status.textContent = "could not reach weave docs";
        outPre.className = "err";
        outPre.textContent = res.failed;
        return;
      }
      var parts = [];
      var hasErr = (res.diagnostics || []).some(function (d) { return d.severity === "error"; });
      ed.showErrors(res.diagnostics);
      ed.showTrace(air ? [] : res.trace);
      if (hasErr) {
        outPre.className = "err";
        outPre.textContent = res.stderr || "the program does not compile";
        status.className = "status bad";
        status.textContent = "does not compile";
        match.textContent = "";
        renderTraceTable([]);
        return;
      }
      var out = res.stdout || "";
      outPre.className = out ? "" : "muted";
      outPre.textContent = out ? out.replace(/\n$/, "") : "(printed nothing)";
      if (res.stderr) {
        var se = document.createElement("pre");
        se.className = "stderr";
        se.textContent = res.stderr.replace(/\n$/, "");
        outPre.textContent += "";
        outPre.appendChild(document.createTextNode(""));
        parts.push(se);
      }
      var old = io.querySelector(".out pre.stderr");
      if (old) old.remove();
      parts.forEach(function (p) { io.querySelector(".out").appendChild(p); });
      if (res.timedOut) {
        status.className = "status bad";
        status.textContent = "stopped: took longer than " + res.limit;
      } else if (res.exit) {
        status.className = "status bad";
        status.textContent = "exit " + res.exit + " · " + res.ms + " ms";
      } else {
        status.className = "status ok";
        status.textContent = "ran in " + res.ms + " ms";
      }
      if (hasExpect && ed.value() === original && inTa.value === input0) {
        var same = out.replace(/\s+$/, "") === expect.replace(/\s+$/, "");
        match.className = "match " + (same ? "ok" : "bad");
        match.textContent = same ? "✓ as the page says" : "differs from the page";
      } else {
        match.textContent = "";
      }
      renderTraceTable(res.trace || []);
    }

    function renderTraceTable(records) {
      if (!records.length) { traceBox.innerHTML = '<p class="muted">No definitions to trace.</p>'; return; }
      var rows = records.map(function (r) {
        return "<tr><td>" + r.line + "</td><td>" + esc(r.name || "(output)") + '</td><td class="v">' +
          (r.fn ? ":: " : "") + esc(r.value) + "</td></tr>";
      }).join("");
      traceBox.innerHTML = "<table>" + rows + "</table>";
    }

    if (auto) go();
    box._editor = ed;
    box._go = go;
    box._input = inTa;
  }

  function copy(text, btn) {
    var done = function () { var t = btn.textContent; btn.textContent = "Copied"; setTimeout(function () { btn.textContent = t; }, 1200); };
    if (navigator.clipboard) navigator.clipboard.writeText(text).then(done, function () {});
  }

  // Live blocks are set up as they come into view; on the tutorial and the
  // walkthroughs they run straight away, so the trace is already there.
  var autoRun = /section-(learn|walk|home|guide)/.test(document.body.className);
  var lives = document.querySelectorAll(".live");
  if ("IntersectionObserver" in window) {
    var io = new IntersectionObserver(function (entries) {
      entries.forEach(function (en) {
        if (en.isIntersecting) { io.unobserve(en.target); setupLive(en.target, autoRun && LIVE && !en.target.dataset.air); }
      });
    }, { rootMargin: "300px" });
    lives.forEach(function (b) { io.observe(b); });
  } else {
    lives.forEach(function (b) { setupLive(b, false); });
  }

  // ---------------------------------------------------------------- search
  var q = document.getElementById("q"), results = document.getElementById("results");
  var index = (W.search || []).map(function (e) {
    e.lt = e.t.toLowerCase(); e.ld = (e.d || "").toLowerCase(); return e;
  });
  var sel = -1;

  function score(e, words) {
    var s = 0;
    for (var k = 0; k < words.length; k++) {
      var w = words[k];
      if (e.lt === w) s += 100;
      else if (e.lt.indexOf(w) === 0) s += 40;
      else if (e.lt.indexOf(w) >= 0) s += 20;
      else if (e.ld.indexOf(w) >= 0) s += 6;
      else return 0;
    }
    if (e.k === "verb" || e.k === "type") s += 3;
    return s;
  }

  function search(text) {
    var words = text.toLowerCase().split(/\s+/).filter(Boolean);
    if (!words.length) { results.hidden = true; return; }
    var hits = [];
    for (var k = 0; k < index.length; k++) {
      var s = score(index[k], words);
      if (s) hits.push([s, index[k]]);
    }
    hits.sort(function (a, b) { return b[0] - a[0] || a[1].t.length - b[1].t.length; });
    hits = hits.slice(0, 14);
    sel = hits.length ? 0 : -1;
    results.innerHTML = hits.length ? hits.map(function (h, i) {
      var e = h[1];
      return '<a href="' + root + e.u + '"' + (i === 0 ? ' class="sel"' : "") + '><span class="rt">' + esc(e.t) +
        '</span><span class="rk">' + esc(e.k) + "</span>" + (e.d ? '<span class="rd">' + esc(e.d) + "</span>" : "") + "</a>";
    }).join("") : '<div class="none">Nothing matches. Try the name another language uses: map, filter, dict…</div>';
    results.hidden = false;
  }

  if (q) {
    q.addEventListener("input", function () { search(q.value); });
    q.addEventListener("focus", function () { if (q.value) search(q.value); });
    q.addEventListener("keydown", function (e) {
      var links = results.querySelectorAll("a");
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        e.preventDefault();
        if (!links.length) return;
        sel = (sel + (e.key === "ArrowDown" ? 1 : -1) + links.length) % links.length;
        links.forEach(function (a, i) { a.classList.toggle("sel", i === sel); });
        links[sel].scrollIntoView({ block: "nearest" });
      } else if (e.key === "Enter" && sel >= 0 && links[sel]) {
        e.preventDefault(); location.href = links[sel].href; results.hidden = true;
      } else if (e.key === "Escape") {
        results.hidden = true; q.blur();
      }
    });
    document.addEventListener("click", function (e) { if (!e.target.closest(".search")) results.hidden = true; });
    document.addEventListener("keydown", function (e) {
      if (e.key === "/" && !/INPUT|TEXTAREA/.test(document.activeElement.tagName)) { e.preventDefault(); q.focus(); q.select(); }
    });
  }

  // ------------------------------------------------------ reference filter
  var rq = document.getElementById("ref-q");
  if (rq) {
    var entries = Array.prototype.slice.call(document.querySelectorAll(".entry"));
    entries.forEach(function (e) { e._s = (e.dataset.search || "").toLowerCase() + " " + e.textContent.toLowerCase().slice(0, 400); });
    var count = document.getElementById("ref-count");
    var filter = function () {
      var words = rq.value.toLowerCase().split(/\s+/).filter(Boolean), shown = 0;
      entries.forEach(function (e) {
        var ok = words.every(function (w) { return e._s.indexOf(w) >= 0; });
        e.classList.toggle("hidden", !ok);
        if (ok) shown++;
      });
      document.querySelectorAll(".ref-section").forEach(function (s) {
        s.classList.toggle("hidden", !s.querySelector(".entry:not(.hidden)"));
      });
      count.textContent = words.length ? shown + " of " + entries.length : entries.length + " entries";
    };
    rq.addEventListener("input", filter);
    filter();
  }

  // ------------------------------------------------------ outline tracking
  var outlineLinks = document.querySelectorAll(".outline a");
  if (outlineLinks.length && "IntersectionObserver" in window) {
    var byId = {};
    outlineLinks.forEach(function (a) { byId[a.getAttribute("href").slice(1)] = a; });
    var obs = new IntersectionObserver(function (es) {
      es.forEach(function (en) {
        if (en.isIntersecting && byId[en.target.id]) {
          outlineLinks.forEach(function (a) { a.classList.remove("active"); });
          byId[en.target.id].classList.add("active");
        }
      });
    }, { rootMargin: "-10% 0px -80% 0px" });
    Object.keys(byId).forEach(function (id) { var h = document.getElementById(id); if (h) obs.observe(h); });
  }

  // ------------------------------------------------------------ playground
  var pg = document.getElementById("playground");
  if (pg) {
    var samples = {
      "Count the climbs": { code: "depths is Source through lines as earth as otherwise 0\n\nclimbs is depths through pairs through count (lt latter former)\n\nclimbs\n", input: "5\n7\n6\n9\n12\n3\n" },
      "Sum of each block": { code: "elves is Source through blocks as (lines this as earth as otherwise 0 through sum)\n\nbest is elves through high else 0\n\ntop3 is elves through sort through unwind through take 3 through sum\n\n[best, top3]\n", input: "10\n20\n\n5\n\n7\n8\n9\n" },
      "A grid": { code: "g is Source through pattern\n\nstart is sited g 'S' else knot 0 0\n\nwalls is sites g '#' through len\n\n(start, walls)\n", input: "#####\n#S..#\n#.#.#\n#####\n" },
      "Shortest path": { code: "g is Source through pattern\n\nopen k is cell g k else '#' through neq '#'\n\nstep k is around4 g k through sift open as (1, this)\n\nfrom is sited g 'S' else knot 0 0\nto is sited g 'E' else knot 0 0\n\nget (skim step from) to else neg 1\n", input: "S..#\n.#..\n...E\n" }
    };
    var tools = document.createElement("div");
    tools.className = "play-tools";
    var opts = Object.keys(samples).map(function (k) { return "<option>" + esc(k) + "</option>"; }).join("");
    tools.innerHTML = '<label>Start from <select id="sample"><option value="">—</option>' + opts + '</select></label>' +
      '<button class="button" id="share">Copy link</button>';
    pg.appendChild(tools);

    var box = document.createElement("div");
    box.className = "live";
    var saved = null;
    try { if (location.hash.length > 1) saved = JSON.parse(decodeURIComponent(escape(atob(location.hash.slice(1))))); } catch (e) {}
    var first = saved || samples["Count the climbs"];
    box.dataset.input = first.input || "";
    box.innerHTML = '<pre class="src lang-weave"><code>' + esc(first.code) + "</code></pre>";
    pg.appendChild(box);
    // Code that came in a link runs only when asked: a link can come from
    // anywhere, and following one should not be enough to run what it holds.
    setupLive(box, LIVE && !saved);
    if (LIVE && saved) {
      var st = box.querySelector(".status");
      if (st) st.textContent = "from a link: read it, then press Run";
    }
    if (LIVE) {
      var inPane = box.querySelector(".io-pane.in");
      if (inPane && inPane.hidden) box.querySelector(".toggle-input").click();
      var traceBtn = box.querySelector(".toggle-trace");
      if (traceBtn) box.querySelector(".trace-table").hidden = false;
    }
    var keep = function () {
      if (!box._editor) return;
      var data = JSON.stringify({ code: box._editor.value(), input: box._input.value });
      history.replaceState(null, "", "#" + btoa(unescape(encodeURIComponent(data))));
    };
    if (box._editor) {
      box._editor.ta.addEventListener("input", keep);
      box._input.addEventListener("input", keep);
    }
    document.getElementById("sample").onchange = function () {
      var s = samples[this.value];
      if (!s || !box._editor) return;
      box._editor.setValue(s.code); box._input.value = s.input; keep(); box._go();
    };
    document.getElementById("share").onclick = function () { keep(); copy(location.href, this); };
  }
})();
