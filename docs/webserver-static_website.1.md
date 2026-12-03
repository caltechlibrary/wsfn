% webserver-static_website(1) webserver user manual | version 0.1.3 0789dd0
% R. S. Doiel
% 2026-12-03

# NAME

webserver-static_website - webserver serves the files under the document root.

# SYNOPSIS

webserver -help static_website

# DESCRIPTION

webserver serves the files under the document root. This is Go's file server,
so a request is answered as it would be there.

## Directories

A request for a directory is answered with the index.html in it if there is
one: /sub/ sends /sub/index.html. A directory requested without its trailing
slash (/sub) is redirected to the one with it (/sub/) with a 301. A directory
with no index.html is listed, dot files left out. A Markdown Web browser asking
for a directory is sent index.md instead if there is one.

## Dot files

Nothing under a path with a dot-prefixed part is served: .git/, .htaccess,
.env. The answer is 403, whoever asks, and this cannot be turned off. Three
kinds of file are the exception, because other software looks for them:

- toc.opml and bonbon.json in a .well-known directory (see MARKDOWN WEB)
- the token files of an ACME challenge, directly in /.well-known/acme-challenge/
  (see TLS AND CERTBOT)

## Methods

GET and HEAD serve files and OPTIONS is answered with 204. Any other method is
405, with an Allow header.

## Conditional and range requests

Files are served by Go's http.FileServer, which answers If-Modified-Since with
304 and a Range request with 206, or 416 when the range cannot be met.

## Content types

The type of a file comes from its extension; see CONTENT TYPES to change it.
.js and .mjs are text/javascript and .wasm is application/wasm. Files ending
in .json.gz and .js.gz are sent with Content-Encoding: gzip and the type of
the file inside (application/json, text/javascript), because the browser undoes
the encoding and has to be told what it then has. Any other .gz file is a
download and is left alone.

## No static files

no_static = true turns file serving off. It is for a server that only proxies
and redirects, and for a program that embeds webserver and serves its own
handlers, which must not publish its working directory by accident.

~~~toml
no_static = true

[http]
port = "8000"

[reverse_proxy]
"/api/" = "http://localhost:9000/"
~~~

With it no file is served and no document root is needed. A path that a reverse
proxy route or a redirect does not take is 404, as JSON for a client that asks
for it (see HTTP STATUS), including paths that start with a dot, which are not
special when there are no files. Any htdocs setting is ignored. The ACME
challenge files of certbot --webroot are files too, so they are not served
either; see TLS AND CERTBOT. Without no_static an empty htdocs is the current
directory, as before.

# SEE ALSO

webserver(1)
