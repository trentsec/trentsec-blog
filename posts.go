package main

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
	"go.yaml.in/yaml/v3"
)

// Post is one Markdown file from content/posts.
type Post struct {
	Title, Summary, Slug string
	Date                 time.Time
	Draft                bool
	Tags                 []*Tag
	Body                 template.HTML

	tagNames []string
	file     string
}

// Tag groups posts. Names that differ only in case are the same tag.
type Tag struct {
	Name, Slug string
	Posts      []*Post
}

// loadPosts parses every post, drafts included, so that a broken draft or a
// slug clash is reported even when drafts will not be published.
func loadPosts(root, basePath string) ([]*Post, error) {
	dir := filepath.Join(root, "content", "posts")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	md := newMarkdown(basePath)
	seen := map[string]string{}
	var posts []*Post
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") || filepath.Ext(name) != ".md" {
			continue
		}
		file := filepath.Join(dir, name)
		src, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		p, err := parsePost(md, src)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		p.file = file
		p.Slug = slugify(strings.TrimSuffix(name, ".md"))
		if p.Slug == "" {
			return nil, fmt.Errorf("%s: file name has no letters or digits (a-z, 0-9) to make a slug from", file)
		}
		if other, ok := seen[p.Slug]; ok {
			return nil, fmt.Errorf("%s: duplicate slug %q, already used by %s", file, p.Slug, other)
		}
		seen[p.Slug] = file
		posts = append(posts, p)
	}
	// Newest first; slug breaks ties so output is stable.
	slices.SortFunc(posts, func(a, b *Post) int {
		if c := b.Date.Compare(a.Date); c != 0 {
			return c
		}
		return strings.Compare(a.Slug, b.Slug)
	})
	return posts, nil
}

// frontmatter decodes the header of src into meta and returns the Markdown.
func frontmatter(src []byte, meta any) ([]byte, error) {
	src = bytes.TrimPrefix(src, []byte("\ufeff"))
	src = bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n"))
	rest, ok := bytes.CutPrefix(src, []byte("---\n"))
	if !ok {
		return nil, errors.New("missing frontmatter: the first line must be ---")
	}
	var header, body []byte
	found := false
	for off := 0; off < len(rest); {
		line, _, _ := bytes.Cut(rest[off:], []byte("\n"))
		if string(bytes.TrimRight(line, " \t")) == "---" {
			header, body, found = rest[:off], rest[min(off+len(line)+1, len(rest)):], true
			break
		}
		off += len(line) + 1
	}
	if !found {
		return nil, errors.New("frontmatter is not closed with ---")
	}
	dec := yaml.NewDecoder(bytes.NewReader(header))
	dec.KnownFields(true) // a misspelt "draft" must not publish a post
	if err := dec.Decode(meta); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("invalid frontmatter: %w", err)
	}
	return body, nil
}

func parsePost(md goldmark.Markdown, src []byte) (*Post, error) {
	var meta struct {
		Title   string   `yaml:"title"`
		Date    string   `yaml:"date"`
		Tags    []string `yaml:"tags"`
		Summary string   `yaml:"summary"`
		Draft   bool     `yaml:"draft"`
	}
	body, err := frontmatter(src, &meta)
	if err != nil {
		return nil, err
	}
	p := &Post{
		Title:    strings.TrimSpace(meta.Title),
		Summary:  strings.TrimSpace(meta.Summary),
		Draft:    meta.Draft,
		tagNames: meta.Tags,
	}
	if p.Title == "" {
		return nil, errors.New("missing title")
	}
	if meta.Date == "" {
		return nil, errors.New("missing date")
	}
	date, err := time.Parse("2006-01-02", meta.Date)
	if err != nil {
		return nil, fmt.Errorf("invalid date %q: want YYYY-MM-DD", meta.Date)
	}
	p.Date = date
	p.Body, err = renderMarkdown(md, body)
	return p, err
}

// loadPage reads content/<name>.md, a page outside the post list such as "about".
// It returns nil if there is no such file.
func loadPage(root, basePath, name string) (*Post, error) {
	file := filepath.Join(root, "content", name+".md")
	src, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var meta struct {
		Title   string `yaml:"title"`
		Summary string `yaml:"summary"`
	}
	body, err := frontmatter(src, &meta)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	p := &Post{Title: strings.TrimSpace(meta.Title), Summary: strings.TrimSpace(meta.Summary)}
	if p.Title == "" {
		return nil, fmt.Errorf("%s: missing title", file)
	}
	if p.Body, err = renderMarkdown(newMarkdown(basePath), body); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return p, nil
}

func renderMarkdown(md goldmark.Markdown, src []byte) (template.HTML, error) {
	var buf bytes.Buffer
	if err := md.Convert(src, &buf); err != nil {
		return "", err
	}
	// Make wide blocks scrollable from the keyboard. Raw HTML is disabled, so
	// these literal tags can only come from the renderer itself.
	return template.HTML(strings.NewReplacer(
		"<table>", `<div class="table-scroll" tabindex="0"><table>`,
		"</table>", "</table></div>",
		"<pre><code", `<pre tabindex="0"><code`,
	).Replace(buf.String())), nil
}

func newMarkdown(basePath string) goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(
			// GFM, with table alignment as attributes: style="" breaks the CSP.
			extension.Linkify,
			extension.Strikethrough,
			extension.TaskList,
			extension.NewTable(extension.WithTableCellAlignMethod(extension.TableCellAlignAttribute)),
			highlighting.NewHighlighting(highlighting.WithFormatOptions(chromahtml.WithClasses(true))),
		),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
			parser.WithASTTransformers(util.Prioritized(rebase(basePath), 100)),
		),
	)
}

// rebase prefixes root-relative links and images with the base URL's path.
type rebase string

func (base rebase) Transform(doc *ast.Document, _ text.Reader, _ parser.Context) {
	fix := func(dest []byte) []byte {
		if len(dest) == 0 || dest[0] != '/' || bytes.HasPrefix(dest, []byte("//")) {
			return dest
		}
		return append([]byte(base), dest[1:]...)
	}
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			switch n := n.(type) {
			case *ast.Link:
				n.Destination = fix(n.Destination)
			case *ast.Image:
				n.Destination = fix(n.Destination)
			}
		}
		return ast.WalkContinue, nil
	})
}

// slugify keeps a-z and 0-9 and turns every other run of characters into "-".
func slugify(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		} else {
			dash = true
		}
	}
	return b.String()
}

// buildTags links posts to tags and gives each tag a unique URL-safe slug.
func buildTags(posts []*Post) []*Tag {
	byKey := map[string]*Tag{}
	for _, p := range posts {
		for _, name := range p.tagNames {
			name = strings.Join(strings.Fields(name), " ")
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			t := byKey[key]
			if t == nil {
				t = &Tag{Name: name}
				byKey[key] = t
			}
			if !slices.Contains(p.Tags, t) {
				p.Tags = append(p.Tags, t)
				t.Posts = append(t.Posts, p)
			}
		}
	}
	var tags []*Tag
	for _, t := range byKey {
		tags = append(tags, t)
	}
	slices.SortFunc(tags, func(a, b *Tag) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	used := map[string]bool{}
	for _, t := range tags {
		// So that C, C++ and C# stay distinct and readable.
		base := slugify(strings.NewReplacer("+", " plus ", "#", " sharp ").Replace(t.Name))
		if base == "" {
			base = "tag"
		}
		t.Slug = base
		for i := 2; used[t.Slug]; i++ {
			t.Slug = fmt.Sprintf("%s-%d", base, i)
		}
		used[t.Slug] = true
	}
	return tags
}
