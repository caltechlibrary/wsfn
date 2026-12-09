% webserver-markdown_web(1) webserver user manual | version 0.1.4 74a1e1a
% R. S. Doiel
% 2026-12-09

# NAME

webserver-markdown_web - The Markdown Web treats Markdown files as pages, the way the HTML web treats HTML.

# SYNOPSIS

webserver -help markdown_web

# DESCRIPTION

The Markdown Web treats Markdown files as pages, the way the HTML web treats
HTML. BonBon is a browser for it. A Markdown Web browser asks for a page with
Accept: text/markdown, text/x-opml, and expects text/markdown back. webserver
serves the files you give it; it does not render, search or change a page, and
no configuration is needed.

## Content types

.md and .markdown
: text/markdown; charset=utf-8

.opml
: text/x-opml; charset=utf-8

## One address, two formats

When a request has text/markdown in its Accept header (and a quality value
above zero) and the address is one of these, the Markdown file is sent if it
exists:

/docs/
: /docs/index.md

/about.html
: /about.md

/about
: /about.md

The answer carries Content-Location naming the file that was sent, for
example /docs/index.md, and Vary: Accept. Content-Location is percent-encoded,
because a header is ASCII: a file named café.md is reported as /caf%C3%A9.md.
Any other client gets what it always got, HTML at the same address. If there
is no Markdown file, the HTML is sent; a client is never refused for asking
for Markdown.

## Well-known files

toc.opml
: an OPML table of contents; a browser uses it to find the previous and next
  pages

bonbon.json
: settings for the site, such as the address of its search

They are served from /.well-known/ and from the .well-known directory of any
folder that has its own, for example /scripting/.well-known/toc.opml. Nothing
else in a .well-known directory is served (except the ACME challenge files),
and nothing under any other dot directory is, even if it has a .well-known
inside it. Write both files by hand.

## Browsers on another origin

A Markdown Web client that runs in a browser tab (not the BonBon application)
reads your pages from another origin, so your CORS policy applies. A script on
another origin cannot read Content-Location unless the server exposes it, and
webserver always does, to every origin the policy allows.

## Example

~~~bash
mkdir -p htdocs/.well-known
echo '# Hello' > htdocs/index.md
echo '<h1>Hello</h1>' > htdocs/index.html
webserver start htdocs

curl -si -H 'Accept: text/markdown' http://localhost:8000/
curl -si http://localhost:8000/
~~~

The first request returns index.md as text/markdown with
Content-Location: /index.md. The second returns index.html.

## Not provided

Site search (urlSearch in bonbon.json), live update over a websocket
(urlUpdateSocket), writing toc.opml from your files, reading front matter and
stripping HTML. The site's author or the browser does those.

# SEE ALSO

webserver(1)
