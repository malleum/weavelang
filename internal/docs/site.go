package docs

// The site `weave docs` serves: the tutorial a chapter to a page, the
// walkthroughs, the guides, the specification, the reference and a
// playground, all built from documents the compiler carries.
//
// Every Weave example on it is live when the compiler is serving it: the
// page's script turns each one into an editor that compiles and runs on this
// machine, and shows beside each line what that line's definition came to —
// the same trace an editor shows as ghost text. Written out with `weave docs
// -o`, the same pages are static: every example still shows what it prints.
//
// URLs end in .html and every link is relative, so the served site and the
// written one are the same files.

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/malleum/weave"
	"github.com/malleum/weave/internal/lexer"
	"github.com/malleum/weave/internal/prelude"
	"github.com/malleum/weave/internal/token"
)

//go:embed site.html
var siteTemplate string

//go:embed site.css
var siteCSS string

//go:embed site.js
var siteJS string

// SitePage is one page of the site.
type SitePage struct {
	Path  string // relative URL, e.g. learn/1-a-program.html
	Title string
	// TitleHTML is the title with its inline markup rendered.
	TitleHTML template.HTML
	Section   string // learn, walk, guide, reference, play, home
	Lead      string
	Body      template.HTML
	Outline   []Heading
	// Side is the list down the left: the pages of this section.
	Side []NavLink
	Prev *NavLink
	Next *NavLink
	// Search is what the header search finds on this page.
	search []searchEntry
}

// NavLink is one entry in a list of pages.
type NavLink struct {
	Title, Path string
	Current     bool
	Note        string
}

type searchEntry struct {
	Title string `json:"t"`
	URL   string `json:"u"`
	Kind  string `json:"k"`
	Desc  string `json:"d,omitempty"`
}

// Site is every page, built once.
type Site struct {
	pages map[string]*SitePage
	order []string
	words []byte // assets/words.js
}

// Walkthrough is one hands-on document: a puzzle solved a step at a time.
type Walkthrough struct {
	Slug, Title, Lead, Src string
}

// Walkthroughs are docs/walkthroughs/*.md, in file order.
func Walkthroughs() []Walkthrough {
	var out []Walkthrough
	entries, _ := weave.Walks.ReadDir("docs/walkthroughs")
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		raw, err := weave.Walks.ReadFile("docs/walkthroughs/" + e.Name())
		if err != nil {
			continue
		}
		src := string(raw)
		title, lead := docTitle(src)
		name := strings.TrimSuffix(e.Name(), ".md")
		// "01-counting-climbs" is served as "counting-climbs".
		if i := strings.IndexByte(name, '-'); i > 0 && strings.Trim(name[:i], "0123456789") == "" {
			name = name[i+1:]
		}
		out = append(out, Walkthrough{Slug: name, Title: title, Lead: lead, Src: src})
	}
	return out
}

// docTitle is a document's # heading and the first paragraph under it.
func docTitle(src string) (string, string) {
	title, lead := "", ""
	lines := strings.Split(src, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "# ") {
			title = strings.TrimSpace(l[2:])
			var para []string
			for _, n := range lines[i+1:] {
				if strings.TrimSpace(n) == "" {
					if len(para) > 0 {
						break
					}
					continue
				}
				if strings.HasPrefix(n, "#") || strings.HasPrefix(n, "```") {
					break
				}
				para = append(para, strings.TrimSpace(n))
			}
			lead = strings.Join(para, " ")
			break
		}
	}
	return title, lead
}

// chapter is a piece of the tutorial between two second-level headings.
type chapter struct {
	slug, title, src string
}

func chapters(src string) []chapter {
	var out []chapter
	lines := strings.Split(src, "\n")
	cur := chapter{slug: "start", title: "Start here"}
	var body []string
	inFence := false
	flush := func() {
		cur.src = strings.Join(body, "\n")
		out = append(out, cur)
	}
	for _, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			inFence = !inFence
		}
		if !inFence && strings.HasPrefix(l, "# ") && len(out) == 0 && len(body) == 0 {
			continue // the document's own title; the site has its own
		}
		if !inFence && strings.HasPrefix(l, "## ") {
			flush()
			title := strings.TrimSpace(l[3:])
			cur = chapter{slug: slug(stripInline(title)), title: title}
			body = nil
			continue
		}
		body = append(body, l)
	}
	flush()
	return out
}

// linksFor maps the links the documents write between themselves onto the
// site, for a page sitting at root.
func linksFor(root, tutorialFirst string) LinkMap {
	return func(href string) string {
		base, frag, _ := strings.Cut(href, "#")
		if frag != "" {
			frag = "#" + frag
		}
		switch strings.TrimPrefix(strings.TrimPrefix(base, "../"), "docs/") {
		case "":
			return href
		case "tutorial.md":
			return root + "learn/" + tutorialFirst + ".html" + frag
		case "verbs.md":
			return root + "reference.html" + frag
		case "puzzles.md":
			return root + "guide/puzzles.html" + frag
		case "plain.md":
			return root + "guide/plain.html" + frag
		case "performance.md":
			return root + "guide/performance.html" + frag
		case "games.md":
			return root + "guide/games.html" + frag
		case "nixvim.md", "editors.md":
			return root + "guide/editors.html" + frag
		case "SPEC.md":
			return root + "spec.html" + frag
		}
		if strings.HasPrefix(base, "http") || strings.HasSuffix(base, ".html") {
			return href
		}
		// A link into the repository: send it there.
		return "https://github.com/malleum/weave/blob/main/" + strings.TrimPrefix(base, "../") + frag
	}
}

func rootOf(path string) string {
	return strings.Repeat("../", strings.Count(path, "/"))
}

// guides are the documents served under guide/, in the order the nav lists them.
var guides = []struct {
	slug, title, note string
	src               func() string
}{
	{"puzzles", "Puzzle shapes", "from the shape of a puzzle to the verbs that solve it", func() string { return weave.Puzzles }},
	{"plain", "Weave in plain words", "the whole language on one page, with a table of other languages' names", func() string { return weave.Plain }},
	{"editors", "Editors", "VS Code and Neovim: diagnostics, hover, live values", func() string { return weave.Editors }},
	{"performance", "Performance", "what the compiler does to make programs fast", func() string { return weave.Performance }},
	{"games", "Terminal games", "the daemar module: games in the terminal", func() string { return weave.Games }},
}

// NewSite builds every page.
func NewSite() *Site {
	s := &Site{pages: map[string]*SitePage{}}
	var search []searchEntry

	add := func(p *SitePage) {
		s.pages[p.Path] = p
		s.order = append(s.order, p.Path)
		search = append(search, p.search...)
	}

	// ---------------------------------------------------------- tutorial
	chs := chapters(weave.Tutorial)
	var learnNav []NavLink
	for _, c := range chs {
		learnNav = append(learnNav, NavLink{Title: stripInline(c.title), Path: "learn/" + c.slug + ".html"})
	}
	for i, c := range chs {
		path := "learn/" + c.slug + ".html"
		root := rootOf(path)
		r := Markdown(c.src, linksFor(root, chs[0].slug))
		p := &SitePage{Path: path, Title: stripInline(c.title), TitleHTML: InlineHTML(c.title), Section: "learn", Body: template.HTML(r.HTML),
			Outline: subHeadings(r.Headings), Side: navFrom(learnNav, path)}
		if i > 0 {
			p.Prev = &learnNav[i-1]
		}
		if i+1 < len(chs) {
			p.Next = &learnNav[i+1]
		}
		p.search = headingEntries(path, stripInline(c.title), "tutorial", r.Headings)
		add(p)
	}

	// ------------------------------------------------------ walkthroughs
	walks := Walkthroughs()
	var walkNav []NavLink
	for _, w := range walks {
		walkNav = append(walkNav, NavLink{Title: w.Title, Path: "walk/" + w.Slug + ".html"})
	}
	for i, w := range walks {
		path := "walk/" + w.Slug + ".html"
		r := Markdown(stripTitle(w.Src), linksFor(rootOf(path), chs[0].slug))
		p := &SitePage{Path: path, Title: w.Title, Section: "walk", Lead: w.Lead,
			Body: template.HTML(r.HTML), Outline: subHeadings(r.Headings), Side: navFrom(walkNav, path)}
		if i > 0 {
			p.Prev = &walkNav[i-1]
		}
		if i+1 < len(walks) {
			p.Next = &walkNav[i+1]
		}
		p.search = headingEntries(path, w.Title, "walkthrough", r.Headings)
		add(p)
	}

	// ------------------------------------------------------------ guides
	var guideNav []NavLink
	for _, g := range guides {
		guideNav = append(guideNav, NavLink{Title: g.title, Path: "guide/" + g.slug + ".html", Note: g.note})
	}
	guideNav = append(guideNav, NavLink{Title: "Specification", Path: "spec.html", Note: "the language definition"})
	for _, g := range guides {
		path := "guide/" + g.slug + ".html"
		title, _ := docTitle(g.src())
		r := Markdown(stripTitle(g.src()), linksFor(rootOf(path), chs[0].slug))
		p := &SitePage{Path: path, Title: title, Section: "guide", Body: template.HTML(r.HTML),
			Outline: subHeadings(r.Headings), Side: navFrom(guideNav, path)}
		p.search = headingEntries(path, title, "guide", r.Headings)
		add(p)
	}
	{
		path := "spec.html"
		r := Markdown(stripTitle(weave.Spec), linksFor("", chs[0].slug))
		p := &SitePage{Path: path, Title: "The Weave specification", Section: "guide",
			Body: template.HTML(r.HTML), Outline: subHeadings(r.Headings), Side: navFrom(guideNav, path)}
		p.search = headingEntries(path, "Specification", "spec", r.Headings)
		add(p)
	}

	// --------------------------------------------------------- reference
	ref, refSearch := referencePage()
	ref.search = refSearch
	add(ref)

	// -------------------------------------------------------- playground
	add(&SitePage{Path: "play.html", Title: "Playground", Section: "play"})

	// -------------------------------------------------------------- home
	home := homePage(chs, walks)
	add(home)

	s.words = wordsScript(search)
	return s
}

func stripTitle(src string) string {
	lines := strings.Split(src, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "# ") {
			return strings.Join(lines[i+1:], "\n")
		}
		if strings.TrimSpace(l) != "" {
			break
		}
	}
	return src
}

func navFrom(all []NavLink, current string) []NavLink {
	out := append([]NavLink(nil), all...)
	for i := range out {
		out[i].Current = out[i].Path == current
	}
	return out
}

// subHeadings is the outline a page shows on its right: its second- and
// third-level headings.
func subHeadings(hs []Heading) []Heading {
	var out []Heading
	for _, h := range hs {
		if h.Level == 2 || h.Level == 3 {
			out = append(out, h)
		}
	}
	return out
}

func headingEntries(path, page, kind string, hs []Heading) []searchEntry {
	out := []searchEntry{{Title: page, URL: path, Kind: kind}}
	for _, h := range hs {
		if h.Level > 3 || h.Text == page {
			continue
		}
		out = append(out, searchEntry{Title: h.Text, URL: path + "#" + h.ID, Kind: kind, Desc: page})
	}
	return out
}

// ---------------------------------------------------------------- render

// Paths is every page's path, in the order they were built.
func (s *Site) Paths() []string { return append([]string(nil), s.order...) }

// Page renders one page, with token set when the compiler is serving it and
// examples can run. It answers false for a path the site does not have.
func (s *Site) Page(path, token string) ([]byte, string, bool) {
	switch path {
	case "", "/":
		path = "index.html"
	case "assets/site.css":
		return []byte(siteCSS), "text/css; charset=utf-8", true
	case "assets/site.js":
		return []byte(siteJS), "text/javascript; charset=utf-8", true
	case "assets/words.js":
		return s.words, "text/javascript; charset=utf-8", true
	}
	p, ok := s.pages[path]
	if !ok {
		return nil, "", false
	}
	if p.TitleHTML == "" {
		p.TitleHTML = InlineHTML(p.Title)
	}
	var b bytes.Buffer
	if err := s.tmpl().Execute(&b, struct {
		*SitePage
		Root, Token string
		Nav         []NavLink
	}{p, rootOf(p.Path), token, topNav(p)}); err != nil {
		return []byte(err.Error()), "text/plain; charset=utf-8", true
	}
	return b.Bytes(), "text/html; charset=utf-8", true
}

func (s *Site) tmpl() *template.Template {
	return template.Must(template.New("site").Funcs(template.FuncMap{
		"sig":   renderSig,
		"prose": renderProse,
		"rel": func(root, path string) string {
			if strings.HasPrefix(path, "#") || strings.HasPrefix(path, "http") {
				return path
			}
			return root + path
		},
	}).Parse(siteTemplate))
}

func topNav(p *SitePage) []NavLink {
	root := rootOf(p.Path)
	links := []NavLink{
		{Title: "Learn", Path: root + "learn/start.html", Note: "learn"},
		{Title: "Walkthroughs", Path: root + "walk/" + firstWalk() + ".html", Note: "walk"},
		{Title: "Reference", Path: root + "reference.html", Note: "reference"},
		{Title: "Guides", Path: root + "guide/puzzles.html", Note: "guide"},
		{Title: "Playground", Path: root + "play.html", Note: "play"},
	}
	for i := range links {
		links[i].Current = links[i].Note == p.Section
	}
	return links
}

func firstWalk() string {
	if w := Walkthroughs(); len(w) > 0 {
		return w[0].Slug
	}
	return ""
}

// Export writes the static site into dir.
func (s *Site) Export(dir string) error {
	for _, path := range append(s.Paths(), "assets/site.css", "assets/site.js", "assets/words.js") {
		body, _, _ := s.Page(path, "")
		out := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(out, body, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// ------------------------------------------------------------- the words

// wordsScript is assets/words.js: what the highlighter colours, what hovering
// a name in an example says, and what the search box finds.
func wordsScript(search []searchEntry) []byte {
	type verbInfo struct {
		Sig   string `json:"s"`
		Doc   string `json:"d"`
		Aka   string `json:"a,omitempty"`
		Group string `json:"g"`
	}
	verbs := map[string]verbInfo{}
	for _, e := range prelude.AllValues() {
		sig := e.Sig
		if e.Where != "" {
			sig += "  where " + e.Where
		}
		verbs[e.Name] = verbInfo{Sig: sig, Doc: e.Doc, Aka: prelude.Elsewhere[e.Name], Group: e.Group}
	}
	ctors := map[string]verbInfo{}
	for _, c := range prelude.AllCtors() {
		ctors[c.Name] = verbInfo{Sig: c.Sig, Doc: c.Doc, Group: c.Owner}
	}
	words := map[string]string{}
	for _, w := range Build().Words {
		words[w.Name] = w.Means
	}
	var keywords []string
	for _, k := range lexer.CompletionKeywords() {
		keywords = append(keywords, k)
	}
	for k := range token.Keywords() {
		keywords = append(keywords, k)
	}
	sort.Strings(keywords)
	types := map[string]string{}
	for _, sh := range Build().Shapes {
		types[sh.Name] = shapeCommon[sh.Name]
	}

	data, _ := json.Marshal(map[string]any{
		"verbs": verbs, "ctors": ctors, "words": words, "keywords": uniqStrings(keywords),
		"types": types, "search": search,
	})
	return []byte("window.WEAVE = " + string(data) + ";\n")
}

func uniqStrings(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// shapeCommon is what each type is called in the languages a reader already
// knows, which is the first thing anyone meeting `Thread` needs to be told.
var shapeCommon = map[string]string{
	"Earth":      "integer",
	"Water":      "float",
	"Fire":       "character",
	"Air":        "string",
	"Spirit":     "boolean",
	"Heartstone": "big integer",
	"Thread":     "list",
	"Twine":      "tuple",
	"Web":        "dict / map",
	"Circle":     "set",
	"Pattern":    "2-D grid",
	"Knot":       "(row, col) coordinate",
	"Taveren":    "priority queue",
	"Hold":       "Option / Maybe",
	"Weaving":    "Result / Either",
	"Hue":        "terminal colour",
	"Glyph":      "screen cell",
	"Key":        "key press",
	"Sense":      "a frame's input",
}

// ShapeCommon is the everyday name for a built-in type, or "".
func ShapeCommon(name string) string { return shapeCommon[name] }

func (p *SitePage) String() string { return fmt.Sprintf("%s (%s)", p.Title, p.Path) }

// InlineHTML renders one line of Markdown's inline forms.
func InlineHTML(s string) template.HTML {
	r := &mdRenderer{}
	return template.HTML(r.inline(s))
}
