# trentsec blog

A small security blog using Go for static site generation.


## Commands

Run these from this directory.

```sh
go build -o blog .     # once, and again after changing Go code
./blog serve           # preview on http://127.0.0.1:8080, drafts included
./blog build           # write public/, drafts excluded
go test ./...
```

`serve` rebuilds when `content/`, `templates/`, `static/` or `config.yaml`
change; refresh the browser to see it. If a rebuild fails, the error is printed
and the last good build stays up. Use `-addr 127.0.0.1:9000` for another port.

Before deploying, edit `config.yaml` (title, description, base URL, author).


## Writing a post

Create `content/posts/my-post.md`. The file name becomes the URL,
`posts/my-post/`.

```markdown
---
title: "My post"        # required
date: 2027-01-15        # required, YYYY-MM-DD
tags: [linux, logging]
summary: "One sentence for the list and the feed."
draft: true             # remove or set false to publish
---

Text starts here. Use ## for section headings; the title is already the h1.
```
