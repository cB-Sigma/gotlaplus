// Command site builds the documentation site from site/content into docs/.
//
//	cd site && go run . ../docs
//
// It is a separate module so that the gotlaplus module itself has no
// dependencies.
package main

import (
	"bytes"
	"fmt"
	"html/template"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
)

type page struct {
	Slug    string // "" for the landing page
	Title   string
	Nav     string
	Summary string
	Section string
	Order   int
	Body    template.HTML
	Raw     string
}

type view struct {
	*page
	Root     string // relative path to the site root
	Sections []section
	Prev     *page
	Next     *page
	Landing  bool
}

type section struct {
	Name  string
	Pages []*page
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "bugs" {
		// Re-run the real-bug models and refresh bugs.json.
		collectBugs("../examples/realbugs", "bugs.json")
		return
	}
	if len(os.Args) != 2 {
		log.Fatal("usage: go run . <output dir>   or   go run . bugs")
	}
	out := os.Args[1]
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM, highlighting.NewHighlighting(
			highlighting.WithFormatOptions(chromahtml.WithClasses(true)),
		)),
		goldmark.WithParserOptions(parser.WithAutoHeadingID(), parser.WithAttribute()),
		goldmark.WithRendererOptions(html.WithUnsafe()),
	)

	files, err := filepath.Glob("content/*.md")
	if err != nil || len(files) == 0 {
		log.Fatalf("no content: %v", err)
	}
	var pages []*page
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			log.Fatal(err)
		}
		p := &page{Slug: strings.TrimSuffix(filepath.Base(f), ".md")}
		head, body, ok := strings.Cut(string(src), "\n---\n")
		if !ok {
			log.Fatalf("%s: no front matter", f)
		}
		for _, line := range strings.Split(head, "\n") {
			k, v, _ := strings.Cut(line, ":")
			v = strings.TrimSpace(v)
			switch strings.TrimSpace(k) {
			case "title":
				p.Title = v
			case "nav":
				p.Nav = v
			case "summary":
				p.Summary = v
			case "section":
				p.Section = v
			case "order":
				p.Order, _ = strconv.Atoi(v)
			}
		}
		if p.Nav == "" {
			p.Nav = p.Title
		}
		body = expandBugs(body)
		var buf bytes.Buffer
		if err := md.Convert([]byte(body), &buf); err != nil {
			log.Fatalf("%s: %v", f, err)
		}
		p.Body, p.Raw = template.HTML(buf.String()), body
		if p.Slug == "index" {
			p.Slug = ""
		}
		pages = append(pages, p)
	}
	sort.Slice(pages, func(i, j int) bool { return pages[i].Order < pages[j].Order })

	var sections []section
	var docs []*page
	for _, p := range pages {
		if p.Slug == "" {
			continue
		}
		docs = append(docs, p)
		if n := len(sections); n == 0 || sections[n-1].Name != p.Section {
			sections = append(sections, section{Name: p.Section})
		}
		sections[len(sections)-1].Pages = append(sections[len(sections)-1].Pages, p)
	}

	tmpl := template.Must(template.ParseFiles("template.html"))
	for _, p := range pages {
		v := view{page: p, Sections: sections, Root: "../", Landing: p.Slug == ""}
		dir := filepath.Join(out, p.Slug)
		if v.Landing {
			v.Root, dir = "./", out
		}
		for i, d := range docs {
			if d == p {
				if i > 0 {
					v.Prev = docs[i-1]
				}
				if i+1 < len(docs) {
					v.Next = docs[i+1]
				}
			}
		}
		if v.Landing && len(docs) > 0 {
			v.Next = docs[0]
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			log.Fatal(err)
		}
		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, v); err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "index.html"), buf.Bytes(), 0o644); err != nil {
			log.Fatal(err)
		}
	}

	css, err := os.ReadFile("style.css")
	if err != nil {
		log.Fatal(err)
	}
	// Syntax colours: one chroma style for light, one for dark.
	var hl bytes.Buffer
	f := chromahtml.New(chromahtml.WithClasses(true))
	if err := f.WriteCSS(&hl, styles.Get("github")); err != nil {
		log.Fatal(err)
	}
	hl.WriteString("@media (prefers-color-scheme: dark) {\n")
	if err := f.WriteCSS(&hl, styles.Get("github-dark")); err != nil {
		log.Fatal(err)
	}
	hl.WriteString("}\n")
	css = append(css, hl.Bytes()...)
	if err := os.WriteFile(filepath.Join(out, "style.css"), css, 0o644); err != nil {
		log.Fatal(err)
	}
	// Serve the files as they are, without Jekyll.
	if err := os.WriteFile(filepath.Join(out, ".nojekyll"), nil, 0o644); err != nil {
		log.Fatal(err)
	}

	// llms.txt: the whole documentation as plain Markdown, for tools that
	// read docs rather than render them.
	var all strings.Builder
	all.WriteString("# gotlaplus\n\n> Formally verify Go code with TLA+. Run `gotlaplus check file.go` on ordinary Go: gotlaplus converts it to a TLA+ module, TLC checks every reachable state, and any violation is printed as the Go steps that cause it. Install: go install github.com/cB-Sigma/gotlaplus/cmd/gotlaplus@latest. Source: https://github.com/cB-Sigma/gotlaplus\n")
	for _, p := range pages {
		fmt.Fprintf(&all, "\n\n---\n\n# %s\n\n%s", p.Title, strings.TrimSpace(p.Raw))
	}
	all.WriteString("\n")
	if err := os.WriteFile(filepath.Join(out, "llms.txt"), []byte(all.String()), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("built %d pages into %s\n", len(pages), out)
}
