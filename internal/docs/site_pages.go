package docs

// The two pages that are not documents: the reference, generated from the
// prelude, and the home page.

import (
	"bytes"
	"html/template"
	"strings"
)

// refVerb is one verb as the reference shows it.
type refVerb struct {
	Verb
	Examples []Example
	Puzzles  []PuzzleRow
}

type refGroup struct {
	Name, Slug, Note string
	Verbs            []refVerb
}

type refShape struct {
	Shape
	Common string
	// Shown is whether the kind is worth printing: a type's parameters are,
	// a family name for the primitive types is not.
	Shown bool
}

type refWord struct {
	Word
	Examples []Example
}

const referenceBody = `
<div class="ref-filter">
  <input id="ref-q" type="search" placeholder="Filter: a name, a type, or what another language calls it (map, filter, dict…)" autocomplete="off" spellcheck="false">
  <span id="ref-count"></span>
</div>

<section id="types" class="ref-section">
  <h2>Types</h2>
  <p class="note">Five primitive types, and the structures built out of them. The everyday name is beside each.</p>
  {{range .Shapes}}
  <div class="entry" id="t-{{.Name}}" data-search="{{.Search}} {{.Common}}">
    <div class="entry-head"><code class="nm">{{.Name}}</code>{{if .Common}}<span class="aka">{{.Common}}</span>{{end}}{{if .Shown}}<code class="kind">{{sig .Kind}}</code>{{end}}</div>
    <p class="doc">{{prose .Gloss}}</p>
    {{if .Ctors}}<div class="ctors">{{range .Ctors}}<div class="ctor"><code><b>{{.Name}}</b> :: {{sig .Sig}}</code><span>{{prose .Doc}}</span></div>{{end}}</div>{{end}}
  </div>
  {{end}}
</section>

<section id="words" class="ref-section">
  <h2>Keywords, particles and holes</h2>
  <p class="note">The words that are not verbs: they bind names, match, and spell the pipeline.</p>
  {{range .Words}}
  <div class="entry" id="w-{{.Name}}" data-search="{{.Search}}">
    <div class="entry-head"><code class="nm">{{.Name}}</code><span class="kindword">{{.Section}}</span></div>
    <p class="doc">{{prose .Means}}{{if .Gloss}} {{prose .Gloss}}{{end}}</p>
    {{range .Examples}}{{template "example" .}}{{end}}
  </div>
  {{end}}
</section>

<section id="declarations" class="ref-section">
  <h2>Declarations</h2>
  <p class="note">The shapes a definition, a type or a pattern can take.</p>
  {{range .Forms}}
  <div class="entry" data-search="{{.Search}}">
    <div class="entry-head"><code class="nm">{{.Name}}</code></div>
    <p class="doc">{{prose .Means}}{{if .Gloss}} {{prose .Gloss}}{{end}}</p>
  </div>
  {{end}}
</section>

<section id="talents" class="ref-section">
  <h2>Talents</h2>
  <p class="note">What a type can do — compare, order, add — which is what a signature's <code>where</code> asks for.</p>
  {{range .Talent}}
  <div class="entry" data-search="{{.Search}}">
    <div class="entry-head"><code class="nm">{{.Name}}</code></div>
    <p class="doc">{{prose .Means}}{{if .Gloss}} {{prose .Gloss}}{{end}}</p>
  </div>
  {{end}}
</section>

{{range .Groups}}
<section id="{{.Slug}}" class="ref-section">
  <h2>{{.Name}}</h2>
  {{if .Note}}<p class="note">{{prose .Note}}</p>{{end}}
  {{range .Verbs}}
  <div class="entry" id="v-{{.Name}}" data-search="{{.Search}}">
    <div class="entry-head"><code class="nm">{{.Name}}</code>{{if .Aka}}<span class="aka">{{.Aka}}</span>{{end}}</div>
    <div class="sig"><code>{{sig .Sig}}{{if .Where}} <span class="w">where {{.Where}}</span>{{end}}</code></div>
    <p class="doc">{{prose .Doc}}</p>
    {{range .Examples}}{{template "example" .}}{{end}}
    {{if .Puzzles}}<p class="uses">Reach for it when: {{range $i, $p := .Puzzles}}{{if $i}}; {{end}}{{prose $p.Says}}{{end}}</p>{{end}}
  </div>
  {{end}}
</section>
{{end}}

{{define "example"}}<div class="live small" data-air="1" data-expect="{{.Gives}}"><pre class="src lang-weave"><code>{{range .Setup}}{{.}}
{{end}}{{.Expr}}</code></pre><pre class="expect"><code>{{.Gives}}</code></pre></div>{{end}}
`

// referencePage is the whole vocabulary: types, words, declarations, talents
// and every verb, each verb with an example that runs.
func referencePage() (*SitePage, []searchEntry) {
	p := Build()
	var groups []refGroup
	var side []NavLink
	var search []searchEntry
	side = append(side,
		NavLink{Title: "Types", Path: "#types", Note: itoa(len(p.Shapes))},
		NavLink{Title: "Keywords", Path: "#words", Note: itoa(len(p.Words))},
		NavLink{Title: "Declarations", Path: "#declarations", Note: itoa(len(p.Forms))},
		NavLink{Title: "Talents", Path: "#talents", Note: itoa(len(p.Talent))},
	)
	for _, g := range p.Groups {
		rg := refGroup{Name: g.Name, Slug: g.Slug, Note: g.Note}
		for _, v := range g.Verbs {
			ex := ExamplesOf(v.Name)
			if len(ex) > 2 {
				ex = ex[:2]
			}
			rg.Verbs = append(rg.Verbs, refVerb{Verb: v, Examples: ex, Puzzles: PuzzlesFor(v.Name)})
			d := v.Doc
			if v.Aka != "" {
				d = v.Aka + " — " + d
			}
			search = append(search, searchEntry{Title: v.Name, URL: "reference.html#v-" + v.Name, Kind: "verb", Desc: clip(d, 110)})
		}
		groups = append(groups, rg)
		side = append(side, NavLink{Title: g.Name, Path: "#" + g.Slug, Note: itoa(len(g.Verbs))})
	}
	var shapes []refShape
	for _, s := range p.Shapes {
		shapes = append(shapes, refShape{Shape: s, Common: shapeCommon[s.Name],
			Shown: strings.Contains(s.Kind, "->") || strings.Contains(s.Kind, ",")})
		search = append(search, searchEntry{Title: s.Name, URL: "reference.html#t-" + s.Name, Kind: "type", Desc: shapeCommon[s.Name]})
		for _, c := range s.Ctors {
			search = append(search, searchEntry{Title: c.Name, URL: "reference.html#t-" + s.Name, Kind: "constructor", Desc: clip(c.Doc, 110)})
		}
	}
	var words []refWord
	for _, w := range p.Words {
		ex := ExamplesOf(w.Name)
		if len(ex) > 1 {
			ex = ex[:1]
		}
		words = append(words, refWord{Word: w, Examples: ex})
		search = append(search, searchEntry{Title: w.Name, URL: "reference.html#w-" + w.Name, Kind: strings.ToLower(strings.TrimSuffix(w.Section, "s")), Desc: clip(w.Means, 110)})
	}

	t := template.Must(template.New("ref").Funcs(template.FuncMap{"sig": renderSig, "prose": renderProse}).Parse(referenceBody))
	var b bytes.Buffer
	if err := t.Execute(&b, map[string]any{
		"Shapes": shapes, "Words": words, "Forms": p.Forms, "Talent": p.Talent, "Groups": groups,
	}); err != nil {
		panic(err)
	}
	return &SitePage{
		Path: "reference.html", Title: "Reference", Section: "reference",
		Lead: itoa(p.Count) + " built-in verbs, every type and every keyword: what each does, its type, what other languages call it, and an example you can run and change.",
		Body: template.HTML(b.String()), Side: side,
	}, search
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d []byte
	for ; n > 0; n /= 10 {
		d = append([]byte{byte('0' + n%10)}, d...)
	}
	return string(d)
}

const homeBody = `
<div class="hero">
  <h1>Weave</h1>
  <p class="tagline">A small functional language for Advent of Code. Programs are pipelines of verbs over your puzzle input, checked before they run and compiled through C, so they are fast.</p>
  <div class="hero-actions">
    <a class="button primary" href="learn/start.html">Start the tutorial</a>
    <a class="button" href="walk/{{.FirstWalk}}.html">Solve a puzzle step by step</a>
    <a class="button" href="play.html">Open the playground</a>
  </div>
</div>

<h2 class="home-h">What it looks like</h2>
<p>A whole puzzle: read one number per line, then count how many are bigger than the one before. Change the input or the program and run it — the value of every line appears beside it.</p>
<div class="live" data-expect="3" data-input="5&#10;7&#10;6&#10;9&#10;12&#10;3"><pre class="src lang-weave"><code># one number per line
depths is Source through lines as earth as otherwise 0

# pair each number with the next, keep the climbs
climbs is depths through pairs through count (lt latter former)

climbs</code></pre><pre class="expect"><code>3</code></pre></div>

<div class="tiles">
  <a class="tile" href="learn/start.html">
    <h3>Learn</h3>
    <p>{{.Chapters}} short chapters, from the first program to a solved puzzle. Every example runs, right here.</p>
  </a>
  <a class="tile" href="walk/{{.FirstWalk}}.html">
    <h3>Walkthroughs</h3>
    <p>Puzzles solved a step at a time. Each step is a program you can change; the trace shows what every line came to.</p>
  </a>
  <a class="tile" href="reference.html">
    <h3>Reference</h3>
    <p>Every verb with its type and a runnable example. Search by the name you know: <code>map</code>, <code>filter</code>, <code>fold</code>, <code>dict</code>.</p>
  </a>
  <a class="tile" href="guide/puzzles.html">
    <h3>Puzzle shapes</h3>
    <p>Flood fill, a billion steps, merging ranges: find the shape your puzzle has, and the verbs that solve it.</p>
  </a>
</div>

<h2 class="home-h">If you already know another language</h2>
<div class="table"><table>
<thead><tr><th>You know</th><th>Weave</th><th>You know</th><th>Weave</th></tr></thead>
<tbody>
<tr><td>map</td><td><code>bend</code>, <code>as</code></td><td>list</td><td><code>Thread</code></td></tr>
<tr><td>filter</td><td><code>sift</code></td><td>dict</td><td><code>Web</code></td></tr>
<tr><td>reduce / fold</td><td><code>braid</code></td><td>set</td><td><code>Circle</code></td></tr>
<tr><td>find</td><td><code>seek</code></td><td>tuple</td><td><code>(a, b)</code></td></tr>
<tr><td>x |&gt; f</td><td><code>x through f</code></td><td>Option</td><td><code>Hold</code></td></tr>
<tr><td>lambda x: x * 2</td><td><code>(mul this 2)</code></td><td>int / float / str</td><td><code>Earth</code> / <code>Water</code> / <code>Air</code></td></tr>
<tr><td>if / else</td><td><code>pick c a b</code></td><td>match</td><td><code>ward</code></td></tr>
<tr><td>let</td><td><code>weave</code></td><td>BFS / Dijkstra</td><td><code>reach</code> / <code>waygate</code></td></tr>
</tbody></table></div>
<p class="more"><a href="guide/plain.html#2-if-you-know-it-as">The full table</a> · in the reference, search for the name you know.</p>

<h2 class="home-h">Running it yourself</h2>
<pre class="lang-sh"><code>weave run day1.weave &lt; input.txt   # compile and run
weave trace day1.weave &lt; input.txt # the value of every definition
weave repl input.txt                 # try things a line at a time
weave docs                           # this site, with live examples</code></pre>
<p>Editors: <a href="guide/editors.html">VS Code and Neovim</a> show errors as you type, the type of anything you hover, and each line's value at the end of the line.</p>
`

func homePage(chs []chapter, walks []Walkthrough) *SitePage {
	first := ""
	if len(walks) > 0 {
		first = walks[0].Slug
	}
	t := template.Must(template.New("home").Parse(homeBody))
	var b bytes.Buffer
	t.Execute(&b, map[string]any{"FirstWalk": first, "Chapters": numbered(chs)})
	return &SitePage{Path: "index.html", Title: "Weave", Section: "home", Body: template.HTML(b.String())}
}

// numbered counts the tutorial's numbered chapters.
func numbered(chs []chapter) int {
	n := 0
	for _, c := range chs {
		if c.title != "" && c.title[0] >= '0' && c.title[0] <= '9' {
			n++
		}
	}
	return n
}
