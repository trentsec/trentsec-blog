package main

import (
	"bytes"
	"encoding/xml"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// testSite makes a throwaway site using the real templates.
func testSite(t *testing.T, posts map[string]string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(filepath.Join(root, "templates"), os.DirFS("templates")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "config.yaml"), "title: T & <Co>\nbase_url: https://example.com/blog\n")
	write(t, filepath.Join(root, "static", "style.css"), "body{}")
	for name, src := range posts {
		write(t, filepath.Join(root, "content", "posts", name), src)
	}
	return root
}

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func post(title, date, extra string) string {
	return "---\ntitle: \"" + title + "\"\ndate: " + date + "\n" + extra + "---\nBody\n"
}

func TestFrontmatterValidation(t *testing.T) {
	for name, src := range map[string]string{
		"no frontmatter": "Body",
		"unclosed":       "---\ntitle: a\n",
		"no title":       "---\ndate: 2026-01-01\n---\n",
		"no date":        "---\ntitle: a\n---\n",
		"bad date":       post("a", "01/02/2026", ""),
		"impossible":     post("a", "2026-02-30", ""),
		"unknown key":    post("a", "2026-01-01", "drafts: true\n"),
		"bad draft":      post("a", "2026-01-01", "draft: maybe\n"),
	} {
		_, err := buildSite(testSite(t, map[string]string{"bad.md": src}), false)
		if err == nil || !strings.Contains(err.Error(), "bad.md") {
			t.Errorf("%s: want error naming bad.md, got %v", name, err)
		}
	}
}

func TestDuplicateSlug(t *testing.T) {
	root := testSite(t, map[string]string{
		"a-b.md": post("1", "2026-01-01", ""),
		"a_b.md": post("2", "2026-01-01", "draft: true\n"),
	})
	_, err := buildSite(root, false)
	if err == nil || !strings.Contains(err.Error(), "a-b.md") || !strings.Contains(err.Error(), "a_b.md") {
		t.Fatalf("want error naming both files, got %v", err)
	}
}

func TestDraftExclusion(t *testing.T) {
	root := testSite(t, map[string]string{
		"public-post.md": post("Visible", "2026-01-01", ""),
		"secret.md":      post("Hidden", "2026-02-01", "tags: [secrettag]\ndraft: true\n"),
	})
	s, err := buildSite(root, false)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range s.files {
		all := name + string(data)
		if strings.Contains(all, "Hidden") || strings.Contains(all, "secret") {
			t.Errorf("draft leaked into %s", name)
		}
	}
	s, err = buildSite(root, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(s.files["posts/secret/index.html"]), `class="draft"`) {
		t.Error("preview should include the draft, marked")
	}
}

func TestOrdering(t *testing.T) {
	root := testSite(t, map[string]string{
		"a.md": post("Oldest", "2025-01-01", ""),
		"b.md": post("Newest", "2026-03-01", ""),
		"c.md": post("Middle", "2026-01-01", ""),
	})
	s, err := buildSite(root, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"index.html", "feed.xml"} {
		out := string(s.files[name])
		n, m, o := strings.Index(out, "Newest"), strings.Index(out, "Middle"), strings.Index(out, "Oldest")
		if n < 0 || n > m || m > o {
			t.Errorf("%s: not newest first (%d %d %d)", name, n, m, o)
		}
	}
}

func TestFeed(t *testing.T) {
	root := testSite(t, map[string]string{
		"x.md": post("<script> & ]]>", "2026-01-02", "summary: \"a < b & c\"\n"),
	})
	s, err := buildSite(root, false)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Title string `xml:"channel>title"`
		Items []struct {
			Title       string `xml:"title"`
			Link        string `xml:"link"`
			PubDate     string `xml:"pubDate"`
			Description string `xml:"description"`
		} `xml:"channel>item"`
	}
	if err := xml.Unmarshal(s.files["feed.xml"], &got); err != nil {
		t.Fatal(err)
	}
	if got.Title != "T & <Co>" || len(got.Items) != 1 {
		t.Fatalf("unexpected feed: %+v", got)
	}
	item := got.Items[0]
	if item.Title != "<script> & ]]>" || item.Description != "a < b & c" ||
		item.Link != "https://example.com/blog/posts/x/" || item.PubDate != "Fri, 02 Jan 2026 00:00:00 +0000" {
		t.Errorf("unexpected item: %+v", item)
	}
	if strings.Contains(string(s.files["posts/x/index.html"]), "<script>") {
		t.Error("title not escaped in HTML")
	}
}

func TestMarkdownOutputAndSubpath(t *testing.T) {
	src := post("m", "2026-01-01", "tags: [C, C++, C#, 'c ++', Go Lang, go-lang]\n") +
		"\n|a|b|\n|:-|-:|\n|1|2|\n\n[in](/posts/y/) [ext](//example.org) [js](javascript:alert(1))\n\n<b onclick=x>raw</b>\n\n```go\nvar x = 1\n```\n"
	s, err := buildSite(testSite(t, map[string]string{"m.md": src}), false)
	if err != nil {
		t.Fatal(err)
	}
	out := string(s.files["posts/m/index.html"])
	for _, bad := range []string{"style=", "onclick", "javascript:", "<script>"} {
		if strings.Contains(out, bad) {
			t.Errorf("output contains %q", bad)
		}
	}
	for _, want := range []string{`align="right"`, `class="chroma"`, `class="table-scroll"`,
		`href="/blog/posts/y/"`, `href="//example.org"`, `href="/blog/static/style.css"`} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q", want)
		}
	}
	for _, slug := range []string{"c", "c-plus-plus", "c-plus-plus-2", "c-sharp", "go-lang", "go-lang-2"} {
		if s.files["tags/"+slug+"/index.html"] == nil {
			t.Errorf("missing tag page %q", slug)
		}
	}
}

func TestPages(t *testing.T) {
	for _, page := range []string{"about", "projects"} {
		t.Run(page, func(t *testing.T) {
			root := testSite(t, map[string]string{"x.md": post("A post", "2026-01-01", "")})
			file, out := filepath.Join(root, "content", page+".md"), page+"/index.html"
			s, err := buildSite(root, false)
			if err != nil {
				t.Fatal(err)
			}
			if s.files[out] != nil || strings.Contains(string(s.files["index.html"]), page+"/") {
				t.Errorf("page or link present without content/%s.md", page)
			}

			write(t, file, "---\ntitle: PageTitle\n---\nPageBody [home](/)\n")
			if s, err = buildSite(root, false); err != nil {
				t.Fatal(err)
			}
			got := string(s.files[out])
			if !strings.Contains(got, "PageBody") || !strings.Contains(got, `<a href="/blog/">home</a>`) {
				t.Errorf("page not rendered: %s", got)
			}
			for name, data := range s.files {
				if strings.HasSuffix(name, ".html") && !strings.Contains(string(data), `href="/blog/`+page+`/"`) {
					t.Errorf("%s lacks the %s link", name, page)
				}
				if name != out && strings.Contains(string(data), "PageTitle") {
					t.Errorf("page listed in %s", name)
				}
			}

			write(t, file, "---\nsummary: x\n---\n")
			if _, err := buildSite(root, false); err == nil || !strings.Contains(err.Error(), page+".md") {
				t.Errorf("want error naming %s.md, got %v", page, err)
			}
		})
	}
}

func TestThemeScriptAndCSP(t *testing.T) {
	root := testSite(t, map[string]string{"x.md": post("A post", "2026-01-01", "")})
	for _, name := range []string{"_headers", "theme.js", "intro.js"} {
		data, err := os.ReadFile(filepath.Join("static", name))
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(root, "static", name), string(data))
	}
	s, err := buildSite(root, false)
	if err != nil {
		t.Fatal(err)
	}
	headers := string(s.files["_headers"])
	if !strings.Contains(headers, "script-src 'self';") || strings.Contains(headers, "unsafe") {
		t.Error("unexpected CSP")
	}
	if s.files["static/theme.js"] == nil || s.files["static/intro.js"] == nil {
		t.Error("scripts not published")
	}
	const theme = `<script src="/blog/static/theme.js"></script>`
	const intro = `<script src="/blog/static/intro.js"></script>`
	for name, data := range s.files {
		if strings.HasSuffix(name, ".html") &&
			(strings.Count(string(data), theme) != 1 || strings.Count(string(data), intro) != 1 ||
				strings.Count(string(data), "<script") != 2) {
			t.Errorf("%s: want exactly the two external scripts", name)
		}
	}
	if !strings.Contains(string(s.files["static/chroma.css"]), `:root[data-theme="dark"]`) {
		t.Error("code colours do not follow data-theme")
	}
}

func TestFooterLinks(t *testing.T) {
	const base = "title: T\nbase_url: https://example.com/blog\n"
	root := testSite(t, map[string]string{"x.md": post("A post", "2026-01-01", "")})
	render := func(extra string) (string, error) {
		write(t, filepath.Join(root, "config.yaml"), base+extra)
		s, err := buildSite(root, false)
		if err != nil {
			return "", err
		}
		return string(s.files["404.html"]), nil
	}

	out, err := render("email: me+x@example.com\nlinkedin: https://example.com/in\ngithub: https://example.com/gh\n" +
		"bluesky: https://example.com/bsky\n")
	if err != nil {
		t.Fatal(err)
	}
	last := -1
	for _, want := range []string{`aria-label="Email"`, `aria-label="LinkedIn"`, `aria-label="GitHub"`, `aria-label="Bluesky"`} {
		if i := strings.Index(out, want); i <= last {
			t.Errorf("%s missing or out of order", want)
		} else {
			last = i
		}
	}
	for _, want := range []string{`href="mailto:me&#43;x@example.com"`, `href="https://example.com/in" rel="me"`,
		`href="https://example.com/bsky" rel="me"`} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q", want)
		}
	}

	out, err = render("github: https://example.com/gh\nemail: \"\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "mailto:") || strings.Contains(out, "LinkedIn") || strings.Contains(out, "Bluesky") ||
		!strings.Contains(out, "GitHub") {
		t.Error("empty settings should hide only their icons")
	}
	out, err = render("")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, `class="social"`) || strings.Contains(out, "<svg") {
		t.Error("icon list rendered with no links")
	}
	out, err = render("bluesky: https://example.com/me\n")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(out, "<svg") != 1 {
		t.Error("bluesky alone: want exactly one icon")
	}

	for name, value := range map[string]string{
		"email": "mailto:me@example.com", "linkedin": "http://example.com/in", "github": "example.com/gh",
		"bluesky": "@me.bsky.social",
	} {
		_, err := render(name + ": \"" + value + "\"\n")
		if err == nil || !strings.Contains(err.Error(), name+" must") {
			t.Errorf("%s=%q: want error naming the setting, got %v", name, value, err)
		}
	}
}

func TestFonts(t *testing.T) {
	s, err := buildSite(".", false)
	if err != nil {
		t.Fatal(err)
	}
	urls := regexp.MustCompile(`url\("(fonts/[^"]+)"\)`).FindAllSubmatch(s.files["static/style.css"], -1)
	if len(urls) == 0 {
		t.Fatal("no fonts referenced")
	}
	preview := &preview{}
	preview.site.Store(s)
	for _, m := range urls {
		name := "static/" + string(m[1])
		want, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		preview.ServeHTTP(w, httptest.NewRequest("GET", s.BasePath+name, nil))
		if w.Header().Get("Content-Type") != "font/woff2" || !bytes.Equal(w.Body.Bytes(), want) {
			t.Errorf("%s: served with type %q or altered", name, w.Header().Get("Content-Type"))
		}
	}
	if !strings.Contains(string(s.files["_headers"]), "font-src 'self';") {
		t.Error("CSP does not allow the fonts")
	}
}

func TestCleanOnlyRemovesGeneratedOutput(t *testing.T) {
	root := t.TempDir()
	mine := filepath.Join(root, outDir, "keep.txt")
	write(t, mine, "hand-made")
	if err := writeSite(root, nil); err == nil {
		t.Fatal("removed a directory it did not generate")
	}
	if _, err := os.Stat(mine); err != nil {
		t.Fatal(err)
	}

	target := t.TempDir()
	write(t, filepath.Join(target, marker), "")
	root = t.TempDir()
	if err := os.Symlink(target, filepath.Join(root, outDir)); err != nil {
		t.Fatal(err)
	}
	if err := writeSite(root, nil); err == nil {
		t.Fatal("followed a symlinked output directory")
	}

	root = t.TempDir()
	for _, files := range []map[string][]byte{{"stale.html": nil}, {"new.html": nil}} {
		if err := writeSite(root, files); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, outDir, "stale.html")); !os.IsNotExist(err) {
		t.Fatal("stale page survived")
	}
}

func TestPromptTitle(t *testing.T) {
	for title, want := range map[string]string{
		"Example Security Blog":  "example-security-blog",
		"  Bob's  C++ / Notes! ": "bobs-c-notes",
		"Café Über 2":            "café-über-2",
		"!!!":                    "blog",
	} {
		if got := promptName(title); got != want {
			t.Errorf("promptName(%q) = %q, want %q", title, got, want)
		}
	}

	s, err := buildSite(testSite(t, map[string]string{"x.md": post("A post", "2026-01-01", "")}), false)
	if err != nil {
		t.Fatal(err)
	}
	out := string(s.files["index.html"])
	for _, want := range []string{`aria-label="T &amp; &lt;Co&gt;"`, `<span class="name">t-co</span>`,
		`<title>T &amp; &lt;Co&gt;</title>`} {
		if !strings.Contains(out, want) {
			t.Errorf("home page lacks %q", want)
		}
	}
	if !strings.Contains(string(s.files["feed.xml"]), "<title>T &amp; &lt;Co&gt;</title>") {
		t.Error("feed does not use the real title")
	}
}

func TestNavCurrent(t *testing.T) {
	root := testSite(t, map[string]string{"x.md": post("A post", "2026-01-01", "tags: [linux]\n")})
	write(t, filepath.Join(root, "content", "about.md"), "---\ntitle: About\n---\n")
	write(t, filepath.Join(root, "content", "projects.md"), "---\ntitle: Projects\n---\n")
	s, err := buildSite(root, false)
	if err != nil {
		t.Fatal(err)
	}
	current := regexp.MustCompile(`<a href="/blog/([^"]*)" aria-current="([^"]*)">`)
	for name, want := range map[string]string{
		"index.html":            " page",
		"posts/x/index.html":    " true",
		"tags/index.html":       "tags/ page",
		"tags/linux/index.html": "tags/ true",
		"about/index.html":      "about/ page",
		"projects/index.html":   "projects/ page",
		"404.html":              "",
	} {
		var got []string
		for _, m := range current.FindAllStringSubmatch(string(s.files[name]), -1) {
			got = append(got, m[1]+" "+m[2])
		}
		if strings.Join(got, ",") != want {
			t.Errorf("%s: current = %q, want %q", name, got, want)
		}
	}
}

func TestTagDisplay(t *testing.T) {
	s, err := buildSite(testSite(t, map[string]string{"x.md": post("A post", "2026-01-01", "tags: [linux]\n")}), false)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"posts/x/index.html":    `<a href="/blog/tags/linux/">#linux</a>`,
		"tags/index.html":       `<a href="/blog/tags/linux/">#linux</a>`,
		"tags/linux/index.html": `<h1>Tagged #linux</h1>`,
		"feed.xml":              `<category>linux</category>`,
	} {
		if !strings.Contains(string(s.files[name]), want) {
			t.Errorf("%s lacks %q", name, want)
		}
	}
}
