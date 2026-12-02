% webserver Markdown Web Support | version 0.1.0
% R. S. Doiel
% 2026-12-01

# NAME

markdown-web - serving Markdown pages to Markdown Web browsers

# SYNOPSIS

No configuration is needed. `webserver` and any program using
`wsfn.WebService.Run()` behave as described below.

# DESCRIPTION

The Markdown Web treats Markdown files as pages, the way the Chrome web
treats HTML. [BonBon](https://github.com/scripting/BonBon) is a browser
for it. `webserver` supports the server side of that convention
with no extra setup.

## Content types

| File extension | Content-Type |
|---|---|
| `.md`, `.markdown` | `text/markdown; charset=utf-8` |
| `.opml` | `text/x-opml; charset=utf-8` |

## One address, two formats

A Markdown Web browser sends `Accept: text/markdown, text/x-opml`. When a
request has `text/markdown` in its `Accept` header (and a quality value
above zero) and the requested path is one of these:

| Request | Markdown file tried |
|---|---|
| `/docs/` | `/docs/index.md` |
| `/about.html` | `/about.md` |
| `/about` | `/about.md` |

then, if that Markdown file exists, it is sent instead. The response also
carries

- `Content-Location` naming the file actually sent, e.g. `/docs/index.md`,
  percent-encoded because a header is ASCII (`café.md` is `/caf%C3%A9.md`)
- `Vary: Accept`, so caches keep the two versions apart

Other clients, such as ordinary browsers, get the HTML at the same address
as before. If there is no Markdown file the HTML (or whatever is there) is
sent as usual. `Vary: Accept` is added whenever a Markdown version exists,
whichever version is sent.

## Well-known files

`webserver` refuses to serve any path containing a dot-prefixed part
(`.git`, `.htaccess`, ...). Two files are exempt, because the Markdown Web
looks for them in a `.well-known` directory:

- `toc.opml`, an OPML table of contents; browsers use it to find the previous
  and next pages
- `bonbon.json`, site settings such as a search address

They are served from `/.well-known/` and from the `.well-known` directory of
any folder that has its own, for example `/scripting/.well-known/toc.opml`.
Nothing else in a `.well-known` directory is served, and nothing under any
other dot directory is, even if it has a `.well-known` inside it
(`/a/.git/.well-known/toc.opml` is still a 403).

## Browsers on another origin

A Markdown Web client that runs in a browser tab (not the BonBon application)
reads your pages from another origin, so your CORS policy applies (see
[CORS](cors.md)). A script on another origin cannot read `Content-Location`
unless the server exposes it, so `webserver` always does, to every origin the
policy allows. This was checked in Chrome, Firefox and Safari (`make
test-browser`).

## Example

~~~shell
mkdir -p htdocs/.well-known
echo '# Hello' > htdocs/index.md
echo '<h1>Hello</h1>' > htdocs/index.html
webserver start htdocs

curl -si -H 'Accept: text/markdown' http://localhost:8000/
curl -si http://localhost:8000/
~~~

The first request returns `index.md` as `text/markdown` with
`Content-Location: /index.md`; the second returns `index.html`.

# GO API

- `wsfn.MarkdownWebRouter(fs, next)` is the handler wrapper that does the
  above; wrap it in `wsfn.StaticRouter` so dot paths stay protected
- `wsfn.AcceptsMarkdown(acceptHeader)` reports whether an `Accept` value
  asks for `text/markdown`
- `wsfn.IsWellKnownFile(path)` reports whether a path is one of the two
  exempt files

# NOT SUPPORTED

- Generating `toc.opml` or `bonbon.json`; write them by hand
- Page handlers, front matter processing and rendering are browser features

# SEE ALSO

[Static Websites](static-website.md), [Web Service Config](config-file.md)
