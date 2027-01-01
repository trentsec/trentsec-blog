package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/styles"
	"go.yaml.in/yaml/v3"
)

// Config is read from config.yaml.
type Config struct {
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
	BaseURL     string `yaml:"base_url"`
	Email       string `yaml:"email"` // footer icons; empty hides one
	LinkedIn    string `yaml:"linkedin"`
	GitHub      string `yaml:"github"`
	Bluesky     string `yaml:"bluesky"`
}

// Site is a fully rendered site held in memory.
type Site struct {
	Config
	BasePath    string            // path part of base_url, always ending in "/"
	HasAbout    bool              // content/about.md exists
	HasProjects bool              // content/projects.md exists
	Prompt      string            // title as shown in the header, after "~/"
	files       map[string][]byte // output path -> content
}

type page struct {
	Site        *Site
	Title       string // empty on the home page
	Description string
	Posts       []*Post
	Post        *Post
	Tags        []*Tag
	Tag         *Tag
	path        string // output path, which decides the current nav section
}

// Current is the aria-current value for a nav section ("posts", "projects",
// "about" or "tags"): "page" on its own page, "true" below it, otherwise empty.
func (p page) Current(section string) string {
	index := section + "/index.html"
	if section == "posts" {
		index = "index.html"
	}
	switch {
	case p.path == index:
		return "page"
	case strings.HasPrefix(p.path, section+"/"):
		return "true"
	}
	return ""
}

// promptName turns the title into a directory-like name. Unlike slugify, which
// makes URLs, it keeps accented and non-Latin letters.
func promptName(title string) string {
	title = strings.NewReplacer("'", "", "’", "").Replace(strings.ToLower(title))
	words := strings.FieldsFunc(title, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	})
	if len(words) == 0 {
		return "blog"
	}
	return strings.Join(words, "-")
}

var emailPattern = regexp.MustCompile(`^[A-Za-z0-9._+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)

func loadConfig(root string) (*Site, error) {
	file := filepath.Join(root, "config.yaml")
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("%w (run blog from the site root)", err)
	}
	s := &Site{files: map[string][]byte{}}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&s.Config); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	u, err := url.Parse(s.BaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("%s: base_url must look like https://example.com or https://example.com/blog", file)
	}
	if s.Title == "" {
		return nil, fmt.Errorf("%s: missing title", file)
	}
	if s.Email != "" && !emailPattern.MatchString(s.Email) {
		return nil, fmt.Errorf("%s: email must be a plain address such as you@example.com", file)
	}
	for _, link := range []struct{ name, value string }{
		{"linkedin", s.LinkedIn}, {"github", s.GitHub}, {"bluesky", s.Bluesky},
	} {
		if link.value == "" {
			continue
		}
		u, err := url.Parse(link.value)
		if err != nil || u.Scheme != "https" || u.Host == "" || strings.ContainsAny(link.value, " \t\r\n") {
			return nil, fmt.Errorf("%s: %s must be a full https:// URL", file, link.name)
		}
	}
	s.Prompt = promptName(s.Title)
	s.BasePath = strings.TrimRight(u.EscapedPath(), "/") + "/"
	// A path starting "//" would be read by browsers as another host.
	s.BasePath = "/" + strings.TrimLeft(s.BasePath, "/")
	s.BaseURL = u.Scheme + "://" + u.Host + s.BasePath
	return s, nil
}

// buildSite renders everything under root. Drafts are only for local preview.
func buildSite(root string, drafts bool) (*Site, error) {
	s, err := loadConfig(root)
	if err != nil {
		return nil, err
	}
	posts, err := loadPosts(root, s.BasePath)
	if err != nil {
		return nil, err
	}
	if !drafts {
		posts = slices.DeleteFunc(posts, func(p *Post) bool { return p.Draft })
	}
	tags := buildTags(posts)
	about, err := loadPage(root, s.BasePath, "about")
	if err != nil {
		return nil, err
	}
	projects, err := loadPage(root, s.BasePath, "projects")
	if err != nil {
		return nil, err
	}
	// Set before rendering: every page has the nav.
	s.HasAbout, s.HasProjects = about != nil, projects != nil

	render := func(out, name string, data page) error {
		t, err := template.ParseFiles(
			filepath.Join(root, "templates", "base.html"),
			filepath.Join(root, "templates", name))
		if err != nil {
			return err
		}
		data.Site = s
		data.path = out
		if data.Description == "" {
			data.Description = s.Description
		}
		var buf bytes.Buffer
		if err := t.ExecuteTemplate(&buf, "base.html", data); err != nil {
			return err
		}
		s.files[out] = buf.Bytes()
		return nil
	}

	err = errors.Join(
		render("index.html", "home.html", page{Posts: posts}),
		render("tags/index.html", "tags.html", page{Title: "Tags", Tags: tags}),
		render("404.html", "404.html", page{Title: "Page not found"}),
	)
	if err != nil {
		return nil, err
	}
	for name, p := range map[string]*Post{"about": about, "projects": projects} {
		if p == nil {
			continue
		}
		err := render(name+"/index.html", "page.html", page{Title: p.Title, Description: p.Summary, Post: p})
		if err != nil {
			return nil, err
		}
	}
	for _, p := range posts {
		err := render("posts/"+p.Slug+"/index.html", "post.html", page{Title: p.Title, Description: p.Summary, Post: p})
		if err != nil {
			return nil, err
		}
	}
	for _, t := range tags {
		err := render("tags/"+t.Slug+"/index.html", "tag.html", page{Title: "Tagged " + t.Name, Tag: t, Posts: t.Posts})
		if err != nil {
			return nil, err
		}
	}
	if s.files["feed.xml"], err = feed(s, posts); err != nil {
		return nil, err
	}
	if err := s.addStatic(filepath.Join(root, "static")); err != nil {
		return nil, err
	}
	if s.files["static/chroma.css"], err = chromaCSS(); err != nil {
		return nil, err
	}
	return s, nil
}

// addStatic copies static/ to static/, except _headers which must be at the top.
func (s *Site) addStatic(dir string) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path != dir && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		// Following a symlink could publish a file from outside the site.
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s: not a regular file", path)
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		out := "static/" + filepath.ToSlash(rel)
		if rel == "_headers" {
			out = "_headers"
		}
		s.files[out], err = os.ReadFile(path)
		return err
	})
}

// chromaCSS builds the highlighting stylesheet. Each theme applies when the
// system asks for it and no choice is set, or when data-theme picks it. The
// wrappers use :where() so they add no specificity and style.css still wins.
func chromaCSS() ([]byte, error) {
	var b bytes.Buffer
	formatter := chromahtml.New(chromahtml.WithClasses(true))
	for _, theme := range []struct{ scheme, style string }{{"light", "github"}, {"dark", "github-dark"}} {
		var rules bytes.Buffer
		if err := formatter.WriteCSS(&rules, styles.Get(theme.style)); err != nil {
			return nil, err
		}
		fmt.Fprintf(&b, "@media (prefers-color-scheme: %s) {\n:where(:root:not([data-theme])) {\n%s}\n}\n", theme.scheme, rules.String())
		fmt.Fprintf(&b, ":where(:root[data-theme=\"%s\"]) {\n%s}\n", theme.scheme, rules.String())
	}
	return b.Bytes(), nil
}

type rss struct {
	XMLName xml.Name `xml:"rss"`
	Version string   `xml:"version,attr"`
	Atom    string   `xml:"xmlns:atom,attr"`
	Channel struct {
		Title       string `xml:"title"`
		Link        string `xml:"link"`
		Description string `xml:"description"`
		Self        struct {
			Href string `xml:"href,attr"`
			Rel  string `xml:"rel,attr"`
			Type string `xml:"type,attr"`
		} `xml:"atom:link"`
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
}

type rssItem struct {
	Title       string   `xml:"title"`
	Link        string   `xml:"link"`
	GUID        string   `xml:"guid"`
	PubDate     string   `xml:"pubDate"`
	Description string   `xml:"description,omitempty"`
	Categories  []string `xml:"category"`
}

func feed(s *Site, posts []*Post) ([]byte, error) {
	f := rss{Version: "2.0", Atom: "http://www.w3.org/2005/Atom"}
	c := &f.Channel
	c.Title, c.Link, c.Description = s.Title, s.BaseURL, s.Description
	c.Self.Href, c.Self.Rel, c.Self.Type = s.BaseURL+"feed.xml", "self", "application/rss+xml"
	for _, p := range posts {
		link := s.BaseURL + "posts/" + p.Slug + "/"
		item := rssItem{Title: p.Title, Link: link, GUID: link, PubDate: p.Date.Format(time.RFC1123Z), Description: p.Summary}
		for _, t := range p.Tags {
			item.Categories = append(item.Categories, t.Name)
		}
		c.Items = append(c.Items, item)
	}
	out, err := xml.MarshalIndent(f, "", "  ")
	return append([]byte(xml.Header), append(out, '\n')...), err
}
