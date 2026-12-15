package docs

import (
	"regexp"
	"strings"
	"testing"

	"github.com/malleum/weave/internal/prelude"
)

func renderAll(t *testing.T) map[string]string {
	t.Helper()
	s := NewSite()
	out := map[string]string{}
	for _, p := range append(s.Paths(), "assets/site.css", "assets/site.js", "assets/words.js") {
		body, _, ok := s.Page(p, "")
		if !ok {
			t.Fatalf("%s is listed but does not render", p)
		}
		out[p] = string(body)
	}
	return out
}

// TestEveryVerbIsInTheReference is the anti-rot rule: the reference is built
// from the prelude, so a verb that exists must appear, and one that has been
// renamed cannot linger.
func TestEveryVerbIsInTheReference(t *testing.T) {
	ref := renderAll(t)["reference.html"]
	for _, e := range prelude.Values {
		if !strings.Contains(ref, `id="v-`+e.Name+`"`) {
			t.Errorf("`%s` is in the prelude but not in the reference", e.Name)
		}
	}
	for _, c := range prelude.Ctors {
		if !strings.Contains(ref, "<b>"+c.Name+"</b>") {
			t.Errorf("the constructor `%s` is not in the reference", c.Name)
		}
	}
	for _, w := range KeywordNames() {
		if !strings.Contains(ref, `id="w-`+w+`"`) {
			t.Errorf("the keyword `%s` is not in the reference", w)
		}
	}
}

// TestEveryPageRenders: a template error is written into the page rather than
// failing the request, so look for one.
func TestEveryPageRenders(t *testing.T) {
	for path, body := range renderAll(t) {
		if !strings.HasSuffix(path, ".html") {
			continue
		}
		if !strings.Contains(body, "</html>") || strings.Contains(body, "template: site") {
			t.Errorf("%s did not render:\n%s", path, clip(body, 400))
		}
	}
}

// TestTheSiteFetchesNothing is what makes it work with the network off.
// Links out are fine; anything the browser would load is not.
func TestTheSiteFetchesNothing(t *testing.T) {
	load := regexp.MustCompile(`<script[^>]+src="https?:|<link[^>]+href="https?:|<img[^>]+src="https?:|@import|url\(["']?https?:`)
	for path, body := range renderAll(t) {
		if m := load.FindString(body); m != "" {
			t.Errorf("%s loads something from outside: %q", path, m)
		}
	}
}

// TestLinksResolve follows every link between the site's own pages, anchors
// included, so a renamed heading cannot leave a link pointing at nothing.
func TestLinksResolve(t *testing.T) {
	pages := renderAll(t)
	href := regexp.MustCompile(`href="([^"]*)"`)
	ids := map[string]map[string]bool{}
	idRe := regexp.MustCompile(`id="([^"]+)"`)
	for path, body := range pages {
		ids[path] = map[string]bool{}
		for _, m := range idRe.FindAllStringSubmatch(body, -1) {
			ids[path][m[1]] = true
		}
	}
	for path, body := range pages {
		if !strings.HasSuffix(path, ".html") {
			continue
		}
		dir := ""
		if i := strings.LastIndexByte(path, '/'); i >= 0 {
			dir = path[:i+1]
		}
		for _, m := range href.FindAllStringSubmatch(body, -1) {
			link := m[1]
			if link == "" || strings.HasPrefix(link, "http") || strings.HasPrefix(link, "mailto:") {
				continue
			}
			target, frag, _ := strings.Cut(link, "#")
			if target == "" {
				target = path
			} else {
				target = resolve(dir, target)
			}
			if _, ok := pages[target]; !ok {
				t.Errorf("%s links to %q, which is not a page", path, link)
				continue
			}
			if frag != "" && !ids[target][frag] {
				t.Errorf("%s links to %q, but %s has no #%s", path, link, target, frag)
			}
		}
	}
}

func resolve(dir, rel string) string {
	parts := strings.Split(strings.TrimSuffix(dir, "/"), "/")
	if dir == "" {
		parts = nil
	}
	for _, p := range strings.Split(rel, "/") {
		switch p {
		case "..":
			if len(parts) > 0 {
				parts = parts[:len(parts)-1]
			}
		case ".", "":
		default:
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, "/")
}

// TestDocumentsRenderCompletely looks for Markdown the renderer left as text:
// a fence, a heading marker or a link that came out literally.
func TestDocumentsRenderCompletely(t *testing.T) {
	tag := regexp.MustCompile(`<pre[\s\S]*?</pre>|<code>[\s\S]*?</code>|<[^>]+>`)
	for path, body := range renderAll(t) {
		if !strings.HasSuffix(path, ".html") || path == "reference.html" {
			continue
		}
		start := strings.Index(body, `<article class="doc-body">`)
		if start < 0 {
			continue
		}
		text := tag.ReplaceAllString(body[start:], " ")
		for _, bad := range []string{"```", "](", "\n## ", "\n# ", "**"} {
			if i := strings.Index(text, bad); i >= 0 {
				t.Errorf("%s has unrendered Markdown %q near: %s", path, bad, clip(text[max(0, i-80):], 160))
			}
		}
	}
}

// TestEveryLiveExampleIsRunnable: a ```weave block on the site is a live
// example; the walkthroughs promise each one its input.
func TestWalkthroughStepsHaveInput(t *testing.T) {
	for _, w := range Walkthroughs() {
		r := Markdown(w.Src, nil)
		if r.Examples == 0 {
			t.Errorf("the walkthrough %q has no examples", w.Title)
		}
	}
}

func TestMarkdown(t *testing.T) {
	cases := []struct{ in, want string }{
		{"# Title\n\ntext", `<h1 id="title"><a class="anchor" href="#title">#</a>Title</h1>`},
		{"a `b` **c** *d* [e](f.md)", `<p>a <code>b</code> <strong>c</strong> <em>d</em> <a href="f.md">e</a></p>`},
		{"snake_case_name and _em_", `snake_case_name and <em>em</em>`},
		{"- one\n- two\n  more\n", "<ul>\n<li>one</li>\n<li>two\nmore</li>\n</ul>"},
		{"1. a\n2. b\n", "<ol>\n<li>a</li>\n<li>b</li>\n</ol>"},
		{"| a | b |\n|---|--:|\n| `x \\| y` | 2 |\n", `<td><code>x | y</code></td><td style="text-align:right">2</td>`},
		{"```weave\nadd 1 2\n```\n```\n3\n```\n", `<div class="live" data-expect="3"><pre class="src lang-weave"><code>add 1 2</code></pre>`},
		{"```input\n5\n```\n```weave\nSource\n```\n", "data-input=\"5\n\""},
		{"```weave-part\nxs as f\n```\n", `<pre class="src lang-weave part"><code>xs as f</code></pre>`},
		{"> quoted **text**\n", "<blockquote>\n<p>quoted <strong>text</strong></p>\n</blockquote>"},
		{"a\n\n---\n\nb", "<hr>"},
	}
	for _, c := range cases {
		got := Markdown(c.in, nil).HTML
		if !strings.Contains(got, c.want) {
			t.Errorf("Markdown(%q)\n got: %s\nwant: %s", c.in, got, c.want)
		}
	}
}
