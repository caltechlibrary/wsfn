//
// helptext.go - Help documentation for the wsfn programs
//
// @author R. S. Doiel, <rsdoiel@caltech.edu>
//
// Copyright (c) 2024, Caltech
// All rights not granted herein are expressly reserved by Caltech
//
// Redistribution and use in source and binary forms, with or without modification, are permitted provided that the following conditions are met:
//
// 1. Redistributions of source code must retain the above copyright notice, this list of conditions and the following disclaimer.
//
// 2. Redistributions in binary form must reproduce the above copyright notice, this list of conditions and the following disclaimer in the documentation and/or other materials provided with the distribution.
//
// 3. Neither the name of the copyright holder nor the names of its contributors may be used to endorse or promote products derived from this software without specific prior written permission.
//
// THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
//

package wsfn

// Each program has one manual, in Pandoc-compatible Markdown. The program's
// help topics are cut from it (see help.go): each entry of its VERBS section,
// and each section listed in its sections variable. Edit the manual and the
// topic, the docs/ pages made from it by make build, and "-help TOPIC" change
// together; the tests fail if a docs/ page is out of date.

// WebserverHelpSections are the sections of the webserver manual that are help
// topics, in manual order. A topic is named by its heading in lower case with
// underscores: "HTTP AND HTTPS" is http_and_https.
var WebserverHelpSections = []string{
	"CONFIGURATION FILE", "HTTP AND HTTPS", "STATIC WEBSITE", "MARKDOWN WEB", "CORS", "AUTHENTICATION",
	"TLS AND CERTBOT", "REDIRECTS", "CONTENT TYPES", "RESPONSE HEADERS", "REVERSE PROXY", "EXIT STATUS", "HTTP STATUS",
}

// WebaccessHelpSections are the sections of the webaccess manual that are help
// topics, in manual order.
var WebaccessHelpSections = []string{"ACCESS CONTROL", "ACCESS FILE", "PASSWORDS", "EXIT STATUS"}

const (
	// WebserverMainHelp is the manual of the webserver command.
	WebserverMainHelp = `% {app_name}(1) {app_name} user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

{app_name} - A nimble web server

# SYNOPSIS

{app_name} [OPTIONS]

{app_name} VERB [PARAMETERS]

{app_name} start [CONFIG_FILE] [DOCROOT] [URL]

# DESCRIPTION

A nimble web server for developing and testing static websites.

{app_name} serves a directory of files over HTTP or HTTPS using Go's standard
HTTP library (HTTP/2 over HTTPS). It also

- refuses to serve dot files such as .git and .htaccess
- serves Markdown pages to Markdown Web browsers
- applies a CORS policy
- protects paths with Basic authentication
- serves HTTPS and picks up a renewed Let's Encrypt (certbot) certificate
- redirects paths, sets content types and forwards paths to other services

It is configured with a TOML or JSON file. With no configuration it serves the
current directory at http://localhost:8000.

This manual is divided into topics. "{app_name} -help topics" lists them and
"{app_name} -help TOPIC" prints one: each verb is a topic, and so is each
section from CONFIGURATION FILE on.

# OPTIONS

-help [TOPIC]
: display this manual, or one topic of it; -help topics lists the topics

-license
: display license

-version
: display version

-o FILE
: write the output of the help verb to FILE

# VERBS

help [TOPIC]
: display this manual, or help for TOPIC; help topics lists the topics

init CONFIG_FILE
: creates a configuration file. Give it a name ending in .toml or .json.
  start loads webserver.toml or webserver.json from the current directory
  when it finds one.

start [CONFIG_FILE] [DOCROOT] [URL]
: starts the web server. An argument ending in .toml or .json is a
  configuration file, one containing :// is a URL (http or https), and
  anything else is the document root. With no arguments it serves the
  current directory at http://localhost:8000. A URL with no port means the
  port of its scheme, 80 or 443.

htdocs CONFIG_FILE DOCROOT
: sets the document root in the configuration file

url CONFIG_FILE URL
: sets the URL to listen on in the configuration file: an http URL sets
  [http] and an https URL sets [https]

cert_pem CONFIG_FILE PATH
: sets the TLS certificate file path in the configuration file

key_pem CONFIG_FILE PATH
: sets the TLS key file path in the configuration file

access CONFIG_FILE FILE
: sets the access control file, written by the webaccess command (see the
  AUTHENTICATION topic)

# EXAMPLES

Serve the current directory at http://localhost:8000:

~~~
{app_name} start
~~~

Serve a directory:

~~~
{app_name} start /www/htdocs
~~~

Serve a directory on another port:

~~~
{app_name} start /www/htdocs http://localhost:8080
~~~

Use a configuration file:

~~~
{app_name} start /etc/{app_name}.toml
~~~

Create a configuration file, set its document root and address, then start
(with no file named, start loads webserver.toml from the current directory):

~~~
{app_name} init webserver.toml
{app_name} htdocs webserver.toml ./public
{app_name} url webserver.toml http://localhost:8080
{app_name} start
~~~

# CONFIGURATION FILE

{app_name} is configured with a TOML or JSON file. start loads webserver.toml
or webserver.json from the current directory when it finds one, or the file
named on the command line. init writes a commented template of every setting.

~~~toml
htdocs = "./public"

[http]
host = "localhost"
port = "8000"

[cors]
origins = [ "https://app.example.org" ]

[redirects]
"/old/" = "/new/"

[content_types]
".wasm" = "application/wasm"

[reverse_proxy]
"/api/" = "http://localhost:9000/"
~~~

## Settings

htdocs
: the document root, a directory. A relative path is relative to the current
  directory. The default is the current directory.

no_static
: true serves no files at all; see the STATIC WEBSITE topic

access_file
: the access control file; see the AUTHENTICATION topic

redirects_csv
: a CSV file of redirects; see the REDIRECTS topic

[http] and [https]
: the addresses to listen on; see the HTTP AND HTTPS and TLS AND CERTBOT topics

[cors]
: which origins may read what is served; see the CORS topic

[cors_routes]
: a CORS policy, or none, for a path; see the CORS topic

[redirects]
: paths to redirect; see the REDIRECTS topic

[content_types]
: the content type for a file extension; see the CONTENT TYPES topic

[response_headers]
: headers added to every response under a path; see the RESPONSE HEADERS topic

[reverse_proxy]
: paths forwarded to other services; see the REVERSE PROXY topic

remote_user_header
: the header that proxied services get the logged in user in; see the REVERSE
  PROXY topic

## Mistakes

A setting that cannot work is refused when the file is loaded: exit 78, with a
message that names the file and the setting. So is a name {app_name} does not
know, in a configuration file and in an access file: exit 78, naming every such
key by its full path (access.route_user), so a misspelt setting never goes
unnoticed. (A JSON file names only the first.) Compare the file with the
template that init writes.

# HTTP AND HTTPS

A service is the address {app_name} listens on. Both can be set, and then both
run.

~~~toml
[http]
host = "localhost"
port = "8000"

[https]
host = "localhost"
port = "8443"
cert_pem = "fullchain.pem"
key_pem = "privkey.pem"
~~~

## Defaults

A host that is not set is localhost and a port that is not set is 8000 for
[http] and 8443 for [https]. A service that gives only a port therefore listens
on this machine only. To listen on every interface, write the address:

~~~toml
[http]
host = "0.0.0.0"
port = "80"
~~~

An IPv6 address is written as it is, "::1", with or without brackets. A port is
a number from 0 (any free port) to 65535. A host with a space or a slash, a
port that is not a number and any scheme but http or https are refused when
the file loads (exit 78). A port below 1024 may need privileges on your system.

## On the command line

An http or https URL on the command line, or set with the url verb, changes the
service of that scheme. A URL with no port means the port of its scheme (80,
443), as a URL does.

~~~
{app_name} start http://localhost:8080
{app_name} url webserver.toml https://example.org
~~~

## Redirecting http to https

redirect_to_https, set in [http], makes the http service answer every request
with a redirect to the https service. It needs an [https] service to go to, and
belongs in [http]: either mistake is exit 78 when the file loads.

~~~toml
[http]
host = "0.0.0.0"
port = "80"
redirect_to_https = true

[https]
host = "0.0.0.0"
port = "443"
cert_pem = "fullchain.pem"
key_pem = "privkey.pem"
~~~

The answer is 308, so a POST stays a POST, with the path and the query as they
were sent: http://example.org/a?b=1 goes to https://example.org/a?b=1. The port
is left out when it is 443. No login is asked for over http, whatever the access
file says, because the redirect comes first.

The address is the https service's host and port, not the Host header of the
request, which the client chooses. When the https host is 0.0.0.0 or ::, as in
the example, it is no address a browser can go to; then the host of the request
is used, with the port of the https service, if it is a plain host name or IP
address. Anything else in the Host header is a 400. Without the setting there is
no redirect.

One thing is not redirected: the token file of an ACME challenge, directly in
/.well-known/acme-challenge/, so certbot --webroot still works on port 80 (see
TLS AND CERTBOT). It is served as for any request, so a login that protects the
whole site protects it too; leave that path out of routes.

# STATIC WEBSITE

{app_name} serves the files under the document root. This is Go's file server,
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
and redirects, and for a program that embeds {app_name} and serves its own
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

# MARKDOWN WEB

The Markdown Web treats Markdown files as pages, the way the HTML web treats
HTML. BonBon is a browser for it. A Markdown Web browser asks for a page with
Accept: text/markdown, text/x-opml, and expects text/markdown back. {app_name}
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
{app_name} always does, to every origin the policy allows.

## Example

~~~bash
mkdir -p htdocs/.well-known
echo '# Hello' > htdocs/index.md
echo '<h1>Hello</h1>' > htdocs/index.html
{app_name} start htdocs

curl -si -H 'Accept: text/markdown' http://localhost:8000/
curl -si http://localhost:8000/
~~~

The first request returns index.md as text/markdown with
Content-Location: /index.md. The second returns index.html.

## Not provided

Site search (urlSearch in bonbon.json), live update over a websocket
(urlUpdateSocket), writing toc.opml from your files, reading front matter and
stripping HTML. The site's author or the browser does those.

# CORS

Cross-Origin Resource Sharing (CORS) lets a web page from one origin read
responses from another. The browser enforces it; the server says what it
allows. An origin is a scheme, a host and a port, for example
https://apps.library.caltech.edu.

The [cors] section says which origins may read what {app_name} serves, and
which methods and headers they may use. The policy is applied to everything
{app_name} serves, including reverse proxied responses and 401 answers, and a
preflight request is answered before a login is asked for. A path can have a
policy of its own, or none, with [cors_routes] (see Different rules for
different paths below).

~~~toml
[cors]
origins = [
    "https://app.example.org",
    "https://*.caltech.edu",
    "http://localhost:3000",
]
methods = [ "GET", "POST", "OPTIONS" ]
headers = [ "Authorization", "Content-Type" ]
exposed_headers = [ "X-Request-ID" ]
allow_credentials = false
max_age = 600
~~~

## Settings

origins
: the origins that are allowed (see Origins below). One or more.

origin
: one allowed origin. It is one more entry of origins, kept for older
  configuration files.

methods
: the methods a preflight answer allows. The default is GET, HEAD and OPTIONS.
  The old name, options, still works when methods is not set.

headers
: the request headers a preflight answer allows. The default is Accept,
  Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token and
  Authorization. A "*" does not cover Authorization; it has to be named.

exposed_headers
: response headers a script may read in addition to the few it always can
  (Cache-Control, Content-Language, Content-Length, Content-Type, Expires,
  Last-Modified and Pragma). Content-Location is always exposed as well,
  without being listed, because a Markdown Web client needs it to know which
  file a folder address stands for.

allow_credentials
: true sends Access-Control-Allow-Credentials: true to an allowed origin, so
  cookies and HTTP authentication may be used. See Credentials below.

max_age
: how many seconds a browser may keep a preflight answer. Zero leaves the
  browser's own default, 5 seconds. Browsers cap what you ask for (Firefox at
  24 hours, Chromium at 2 hours).

## Origins

The standard's Access-Control-Allow-Origin header holds a single origin, or
"*". It cannot list several origins and it has no wildcard host. So {app_name}
checks the Origin header of each request against your list and answers with
that one origin, adding Vary: Origin so a cache keeps the answers apart.

An entry in origins is one of

"https://app.example.org"
: one origin. The scheme, host and port must all match. A port is part of the
  match: "http://localhost:3000" does not allow "http://localhost:3001", and
  an entry without a port allows only the scheme's default port.

"https://*.caltech.edu"
: every host in the domain, one label deep or more: apps.library.caltech.edu
  and library.caltech.edu match. caltech.edu itself does not (list it too if
  you want it), and neither do evilcaltech.edu and caltech.edu.evil.com. The *
  must be the whole leftmost label and needs a scheme. The domain must have at
  least two labels, so "https://*.edu" is refused.

"*"
: any origin. It cannot be combined with other entries or with credentials.

An origin of "null" is never allowed: every sandboxed page and local file has
it, so allowing it allows anyone.

An origin is ASCII. Write an internationalised host in its punycode form
(xn--caf-dma.example, not café.example): a browser sends it that way and a
header is ASCII. Other forms are refused when the configuration is loaded.

## Default behavior

With no [cors] section any origin may read (Access-Control-Allow-Origin: *)
and a preflight allows GET, HEAD and OPTIONS. A [cors] section with no origin
is an error; write origins = [ "*" ] if you mean any origin.

An origin that is not allowed gets none of the CORS headers. The request is
still answered; the browser is what refuses it.

## Preflight requests

A browser asks before a request that is not simple (a method other than GET,
HEAD or POST, or a header it does not send by itself, such as Authorization)
with an OPTIONS request carrying Origin and Access-Control-Request-Method.
{app_name} answers it with 204, the allowed methods, headers and maximum age,
and does not pass it on. Every header the page will send has to be in headers.

## Credentials

With allow_credentials = true the standard does not allow "*" for the origin,
the methods, the headers or the exposed headers. Name them. {app_name} refuses
to start with a policy that breaks this, and says which setting.

## Different rules for different paths

[cors_routes] gives a path its own policy. It is for a site where most of what
is served may be read from anywhere and one part, an API for example, may not.

~~~toml
[cors]
origins = [ "*" ]

[cors_routes."/api/"]
off = true

[cors_routes."/app/"]
origins = [ "https://app.example.org" ]
methods = [ "GET", "POST", "OPTIONS" ]
~~~

An entry is a path and a policy with the settings of [cors] and the same
checks, so it needs an origin. The request path is cleaned and compared with
whole directory names, as for the access file's routes (/api and /api/ are the
same place), and the longest path that covers the request decides. A path that
no entry covers keeps the [cors] policy, or the default below when there is no
[cors] section: an entry changes only its own path.

off = true takes the place of the settings and sends no CORS headers for the
path, so a page from another origin cannot read it, and a preflight request for
it is not answered with an allow. It goes on to whatever serves the path. off
takes no other setting and is refused in [cors] itself, where it would mean
serving nothing to anyone: leave the section out for that. An entry applies to
reverse proxied services and files alike. A path must start with a slash; an
entry that cannot work is exit 78 when the configuration loads.

## Reverse proxy

The policy is applied by {app_name}, in front of the proxied service. Set
CORS up in one place: if the service behind also sends CORS headers, both
apply.

## Testing

~~~bash
curl -si http://localhost:8000/ -H "Origin: https://apps.library.caltech.edu"

curl -si -X OPTIONS http://localhost:8000/api/data \
  -H "Origin: https://apps.library.caltech.edu" \
  -H "Access-Control-Request-Method: POST" \
  -H "Access-Control-Request-Headers: authorization"
~~~

## Troubleshooting

No Access-Control-Allow-Origin in the answer:
- the Origin you sent is not in origins; check the scheme and the port
- there is no Origin header in the request (a browser always sends one)

A preflight fails in the browser:
- the method is not in methods, or a header the page sends is not in headers
- Authorization has to be named in headers; "*" does not cover it

A script cannot read a header:
- add it to exposed_headers

# AUTHENTICATION

Paths can be protected with HTTP Basic authentication. The users and the paths
are in an access file, which the webaccess command writes, and the
configuration names it:

~~~toml
access_file = "access.toml"
~~~

or, from the command line:

~~~
{app_name} access webserver.toml access.toml
~~~

## Which paths

The access file says which paths need a login. Its routes name them, and its
route_users name them too and limit each to a list of users (see below). With
neither, every path is protected, so a file that holds only users locks the whole
site.

Adding route_users to such a file changes that. With route_users and no routes
only the paths in route_users need a login, and the rest of the site, the web
root included, is open. Write routes = [ "/" ] as well to keep everything behind
a login. When it starts {app_name} writes a line to its log, beginning access:,
that says which paths need a login and which are limited to a list, or that every
path needs a login; read it after you change the file.

A route covers a whole directory name: /private covers /private and /private/x
and not /privatefoo. The request path is cleaned before it is compared, so
/public/../private/x is /private/x and is protected. Case does not matter:
/PRIVATE/x is protected by /private too, on every system, because a file system
that does not tell A from a (macOS and Windows) would serve private/x for it.
Where it does tell them apart, /Private/ is protected as well, which is the safe
side. This is for routes and route_users only; response_headers and cors_routes
match with case.

## Limiting a path to some users

route_users, a table in the access file, gives a path and the users who may use
it. It is for a site where each application admits different people, as the
applications behind Apache and Shibboleth do, with the web root left open. The
access file example is in the ACCESS FILE topic of webaccess(1).

A user who can log in but is not on the list of the path gets 403, not 401: the
password was right, so the browser is not asked for it again. A wrong or missing
password is always 401, so the answer does not say whether a user exists. The
list covers everything {app_name} serves under the path: files, a proxied
service and redirects. A refused request never reaches the service, and the log
says who was refused and where.

When two paths cover a request, the longer one decides: /apps/ limited to alice
and /apps/cold/ limited to bob means bob alone may use /apps/cold/ and alice may
use the rest of /apps/. A route in routes, which lets in any user, never widens a
list that covers the same path. A list that names a user the access file does
not have, or is empty, is exit 78, as is a path without its leading slash, and
so are two paths that are the same route (/cold/ and /Cold/, or /cold and
/cold/). User names match exactly, with case.

## The login

The browser shows the realm, auth_name in the access file, in its login box.
The realm goes in an HTTP header, so it must be printable ASCII; anything else,
such as an accented letter, is a configuration error (exit 78) when the file is
loaded. A quote or backslash in it is escaped. A request without a valid login
is answered 401 with a WWW-Authenticate header, and the answer is never cached.

## Passwords

The access file holds a hash for each user, never the password. How it is made,
and what to do when the settings change, are in the PASSWORDS topic of
webaccess(1). An access file written by an earlier version, or one that names
md5 or sha512, does not load: set each password again with webaccess update.

## Use HTTPS

Basic authentication sends the password with every request, only encoded, so
protect paths on an https service.

~~~toml
access_file = "access.toml"

[https]
cert_pem = "/etc/ssl/site/fullchain.pem"
key_pem = "/etc/ssl/site/privkey.pem"
~~~

Restrict the access file's permissions (webaccess writes it mode 0600).

## Order

CORS comes first, so a preflight, which carries no credentials, is answered
before a login is asked for. Redirects, the reverse proxy and the files come
after the login, so what is protected stays protected.

## Testing

~~~bash
curl -I http://localhost:8000/admin/
curl -I -u username:password http://localhost:8000/admin/
~~~

# TLS AND CERTBOT

HTTPS needs a certificate and its private key, each in a PEM file.

~~~toml
[https]
host = "example.org"
port = "443"
cert_pem = "/etc/ssl/site/fullchain.pem"
key_pem = "/etc/ssl/site/privkey.pem"
~~~

The pair is checked when {app_name} starts: a file that is missing is exit 66,
and files that are not a certificate and its key are exit 78. The certificate
is presented through a loader that checks both files at each handshake and
loads them again when either has changed (its modification time or size). A
renewed certificate is therefore served without a restart. A renewal caught
half way (the new certificate written and its key not yet, or a file cut short)
leaves the certificate in use as it is; the files that could not be loaded are
logged once, and loading is tried again when they change again.

## A certificate for development

~~~bash
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes \
  -days 30 -subj "/CN=localhost" \
  -addext "subjectAltName=DNS:localhost,IP:127.0.0.1" \
  -keyout key.pem -out cert.pem
~~~

A browser will not trust it until you tell it to.

## Let's Encrypt and certbot

certbot keeps the current certificate in /etc/letsencrypt/live/NAME/ as
fullchain.pem and privkey.pem. They are links into /etc/letsencrypt/archive/:
a renewal writes new files there and repoints the links, and {app_name}
follows the links. Point the service at the live files:

~~~toml
[https]
host = "example.org"
port = "443"
cert_pem = "/etc/letsencrypt/live/example.org/fullchain.pem"
key_pem = "/etc/letsencrypt/live/example.org/privkey.pem"
~~~

### Reading the files

The directories under /etc/letsencrypt are readable only by root on most
systems, so a server that does not run as root cannot read them. Either run
{app_name} with permission to read them, or copy the files to a directory the
service's user can read each time certbot renews, with a deploy hook (check
certbot's documentation for where hooks go on your system):

~~~bash
#!/bin/sh
# certbot sets RENEWED_LINEAGE to the live directory of the renewed certificate
install -o webserver -m 600 "$RENEWED_LINEAGE/privkey.pem"   /etc/webserver/privkey.pem
install -o webserver -m 600 "$RENEWED_LINEAGE/fullchain.pem" /etc/webserver/fullchain.pem
~~~

and name /etc/webserver/ in cert_pem and key_pem. {app_name} picks the new
pair up when it is complete; it does not need to be restarted.

### Getting a certificate with {app_name} running

certbot --webroot puts a token file in /.well-known/acme-challenge/ under the
document root, and Let's Encrypt fetches it over http on port 80. {app_name}
serves it: a file directly in /.well-known/acme-challenge/ at the top of the
site, named with letters, digits, - and _ only. Nothing else in .well-known is
served, and the directory is not listed. The service has to answer on port 80
for the validation.

~~~bash
certbot certonly --webroot -w /www/htdocs -d example.org
~~~

certbot's own documentation says how to test a renewal without making one.

## Not provided

{app_name} does not get certificates itself. It redirects http to https only
when redirect_to_https is set in [http] (see HTTP AND HTTPS).

# REDIRECTS

Redirects send a path to another path on the same server, with a 301 (moved
permanently) unless you give another status (see The status). They are in the
configuration, in a CSV file, or both.

~~~toml
redirects_csv = "redirects.csv"

[redirects]
"/old/" = "/new/"
"/a.html" = "/b.html"
~~~

## The CSV file

One redirect on each line, in columns separated by commas, as in any CSV file
(a cell with a comma or a line break in it is in double quotes). Only the first
three columns are used:

1. the path
2. where it goes
3. the status, optional: 301, 302, 307 or 308. Empty, or no third column, is 301.

Any column after the third is ignored: use it for notes, a ticket number, who
asked, or what another tool wants. {app_name} never reads, logs or serves it.

A line starting with # is a comment. A path without its leading slash gets one.
A row whose first three cells are empty is an empty row and is skipped, whatever
is after them, so a spreadsheet can have blank rows between groups. Rows may have
different numbers of columns. These are errors, each naming the file and the line:
a row with one column, an empty path, an empty destination, a third column that
is not 301, 302, 307 or 308, and a path that an earlier row already has.

~~~csv
# path, destination, status, notes
/old/,/new/,,moved in the 2026 site migration
a.html,b.html
/maintenance/,/back-soon/,307,"temporary, remove after the upgrade"
~~~

## How a path is matched

A redirect matches the start of the path: /old/ covers /old/page, and
/old/page?x=1 goes to /new/page?x=1, with the query kept. A trailing slash is
kept: /old/ goes to /new/. A path that is in both the CSV file and the table
takes the table's destination, and when {app_name} starts it writes a line to
its log, beginning redirects:, for each such path, saying what each one had and
that the table is used. Redirects are applied after the login and in front of
the reverse proxy and the files.

## The status

A redirect is sent with 301 unless a status is given: in the third column of the
CSV file, or in [redirect_status], a table from the path of a redirect, in
[redirects] or in the CSV file, to a status. 301 and 308 are permanent, 302 and
307 temporary; 307 and 308 keep the method of the request (a POST stays a POST)
where 301 and 302 may not. A browser keeps a 301 or 308 for good, so use 302 or
307 for a redirect that you will take away.

~~~toml
[redirects]
"/old/" = "/new/"
"/maintenance/" = "/back-soon/"

[redirect_status]
"/maintenance/" = 307
~~~

A path in [redirect_status] must be the path of a redirect, written as it is
there, and the status one of the four: anything else is exit 78 when the
configuration loads, because a misspelt path would otherwise leave a temporary
redirect permanent without a word. [redirect_status] wins over the third column.
When the table replaces a CSV row's destination, the row's status goes with it:
the redirect is a 301 unless [redirect_status] names it.

## Rules

Both paths start with a single slash, are printable ASCII (percent-encode
anything else) and are on this server: a destination of //host/ or
https://example.org/ is refused, so a redirect cannot send a browser to another
site. Two paths may not overlap (/a/ and /a/b/). A redirect that cannot work is
exit 78 when the configuration loads; a CSV file that is not there is exit 66.

# CONTENT TYPES

The type a file is sent with comes from its extension. [content_types] sets it
for the extensions you name, and wins over the built-in ones.

~~~toml
[content_types]
".wasm" = "application/wasm"
"toml" = "text/plain; charset=utf-8"
".tar.gz" = "application/gzip"
~~~

## Rules

The extension is matched without regard to case and may be written with or
without its dot (XML, xml and .xml are one; naming one extension twice is an
error). When more than one matches, the longest wins, so .tar.gz beats .gz. The
type is type/subtype, with parameters if you want them (text/plain;
charset=utf-8), and ASCII, because it goes in an HTTP header. A type that
cannot be sent is exit 78 when the configuration loads.

# RESPONSE HEADERS

[response_headers] adds headers to every response under a path prefix: a file,
a page from a proxied service, a redirect, an error. It does what Apache's
Header always set does inside a Location block, for example keeping the pages
of an application from being cached.

~~~toml
[response_headers."/"]
"Referrer-Policy" = "same-origin"

[response_headers."/tms/"]
"Cache-Control" = "no-cache, must-revalidate"
~~~

With this every response carries Referrer-Policy: same-origin, and the
responses under /tms/ also carry the Cache-Control header.

## Rules

A prefix starts with a slash. A request is matched on its cleaned path, so
/tms and /tms/ are the same place. Every prefix that covers a path adds its
headers; when two set the same header, the longer prefix wins, so the table
above gives /tms/ both headers and any other page only the first. A header
name may be written in any case.

A configured header replaces a value of the same name instead of adding one,
including one that a proxied service sent: the browser gets one Cache-Control,
yours. The one exception is a refusal: a 401 or 403 that carries Cache-Control
no-store keeps it, whatever Cache-Control the prefix sets, so a cache never
stores a refusal. The configured value applies to every other answer.

A header name is letters, digits and the usual token characters, and a value is
printable ASCII (no line break), because both go in an HTTP header. Content-Length
and Content-Encoding, which {app_name} sets itself, and Set-Cookie are refused. A
header that cannot be sent is exit 78 when the configuration loads.

# REVERSE PROXY

A reverse proxy forwards requests whose path starts with a prefix to another
service, which lets a static website have a dynamic API behind it.

~~~toml
htdocs = "./public"

[http]
port = "8000"

[reverse_proxy]
"/api/" = "http://localhost:9000/"
"/auth/" = "https://auth.example.org/"
~~~

With this, / is served from ./public, /api/users goes to
http://localhost:9000/users, and /auth/ goes to the second service.

## The path

The prefix is removed before the request is forwarded: /api/users is /users at
the backend. The query is kept, and every method is forwarded. The path is
forwarded as the client sent it, so an encoded slash stays encoded:
/api/one%2Ftwo reaches the backend as /one%2Ftwo, one path segment, which is
what a backend whose keys contain a slash needs.

## Rules

A prefix may not be empty and may not overlap another (/api/ and /api/users/).
A prefix is matched as a directory: one written without the trailing slash is
treated as if it had one, so "/search" matches /search/x but not /searchfoo,
and not /search itself (use an exact route for that, below). A target must be
an http or https URL. A route that cannot work is exit 78 when the
configuration loads.

## Route options

A route is a URL, as above, or a table of options. A table names the URL and
changes what a route does; every option left out keeps its default, so a route
that is only a URL behaves as it always has.

~~~toml
[reverse_proxy]
"/api/" = "http://localhost:9000/"

[reverse_proxy."/search"]
url = "http://127.0.0.1:8900"
host = "backend"
strip_prefix = false
match = "exact"
suffixes = [".html", ".json"]
~~~

url
: the service's base URL; required.

host
: "client" (the default) or "backend". See The Host header, below.

strip_prefix
: true (the default) removes the prefix before forwarding. false forwards the
  path as the client sent it: /search/results stays /search/results.

match
: "prefix" (the default) or "exact". An exact route answers one path and not
  the paths below it: "/search" answers /search and not /search/, /searchx or
  /search/x. An exact route wins over a prefix route, so an exact "/search"
  and a prefix route "/" can both be configured, and the files under / stay
  static.

suffixes
: with match = "exact", extensions that also match: [".html", ".json"] makes
  "/search" answer /search, /search.html and /search.json, and nothing else.
  Each starts with a dot. They need strip_prefix = false, because stripping
  would leave only the suffix to forward.

Together the last three let a service that answers a few absolute paths
(/search, /search.json, /opensearch.xml) sit at the root of a site beside
static files, and keep a visitor from reaching its other paths, because only
the listed ones are forwarded. The proxy comes before the files, so a file
with the same name as a listed path is not served. Two exact routes may not
answer the same path, and an exact route and a prefix route may not share one.
A table with an unknown key, a bad value, or suffixes without match = "exact"
is exit 78, naming the route.

## The Host header

By default the service receives the Host the client sent: a request for
http://example.org/api/x reaches the service with Host: example.org. A service
that checks its own Host, or builds absolute URLs from it, may need its own
instead. host = "backend" sends the service's own host and port (the host of
its url), and then webserver sets X-Forwarded-For, X-Forwarded-Host and
X-Forwarded-Proto itself, so the service can still see the client's original
Host in X-Forwarded-Host. A copy of those headers that the client sent is
discarded, so a client cannot choose what the service is told.

This default is not the one nginx and Apache have. They send the service's own
host unless told otherwise; webserver sends the client's, as it always has, so
that an existing site does not change when it is upgraded.

| | webserver | nginx | Apache |
|---|---|---|---|
| client's Host to the service | host = "client" (default) | proxy_set_header Host $host; | ProxyPreserveHost On |
| service's own host | host = "backend" | default, proxy_set_header Host $proxy_host; | default, ProxyPreserveHost Off |
| X-Forwarded-Host | set by host = "backend" only | never, unless configured | always, appended to a copy the client sent |
| X-Forwarded-For, -Proto | set by host = "backend" only | never, unless configured | X-Forwarded-For always |
| a client's copy of those headers | discarded with host = "backend" | passed on | kept, and added to |

A service that trusts X-Forwarded-Host must not be reachable except through
webserver, as with remote_user_header, below.

webtzconv(1), a time zone conversion service that comes with webserver, is a
backend to try all of this with: it refuses any Host but its own, builds its
links from X-Forwarded-Host, and has paths that need exact routes. Its manual
has the configurations (webtzconv help behind_a_proxy).

## When the backend cannot answer

A backend that cannot be reached is 503, one that times out is 504, and one
that answers with something that is not HTTP is 502. Any other status the
backend sends, 404 and 500 included, is passed through unchanged. A browser
that asks for JSON gets {"error": {...}} (see HTTP STATUS).

## CORS and authentication

Your CORS policy and your authentication apply in front of the proxied
service. If the service also sends CORS headers, both apply, so configure CORS
in one place.

## Telling the service who logged in

A service behind Apache and Shibboleth usually trusts a header such as
X-Remote-User, which Apache sets from the login. {app_name} can do the same
for a service you run beside it in development. Name the header:

~~~toml
remote_user_header = "X-Remote-User"

[reverse_proxy]
"/tms/" = "http://localhost:8123/"
~~~

It is off by default, and then nothing is added or removed, so a site behind
another front end that already sets the header is left alone. When it is set,
every proxied request has any copy of the header that the client sent removed,
whatever its capitalization and also the spelling with underscores
(X_Remote_User), which a CGI or WSGI service reads as the same variable. Then,
if the request logged in to {app_name} on a path that the access file protects
(see AUTHENTICATION), the header is set to the user name. A request on a path
with no login reaches the service with no such header, even if the client sent
credentials, because {app_name} did not check them. The Authorization header is
passed on as it came.

The service has to trust the header, so it must not be reachable except through
{app_name} (or a firewall that allows only {app_name}): anyone who can connect to
the service directly can send the header themselves. The name must be a valid
header name and not Authorization or Host; anything else is exit 78 when the
configuration loads.

# EXIT STATUS

The exit codes are the workspace's (sysexits based) command line tool codes.
A script can tell what went wrong from the number alone.

0
: success; also what -help, -version and -license return

2
: usage: no action, an unknown action, option or help topic, the wrong number
  of parameters, or a URL that does not parse or is not http or https

66
: no input: a configuration, certificate, key, access or redirects file you
  named does not exist, or the document root is missing or is not a directory

69
: unavailable: the address could not be listened on for a reason other than
  being in use (for example, it is not an address of this machine)

70
: internal: a bug, or an error nothing classified

73
: cannot create: init found the file already exists, or a configuration file
  or the file given to -o cannot be written

74
: i/o: a read or write failed part way

75
: try again later: the port is already in use

77
: no permission: the operating system refused access to a file

78
: configuration: a configuration file is present but wrong, or names a CORS
  policy, redirect, content type, host, port or realm that cannot work, or an
  access file in the old format or with a retired encryption; a key in the
  configuration or access file that this program does not know (a misspelt
  one); two route_users prefixes that are the same route; a redirects CSV
  row that is wrong (one cell, an empty path or destination, a third cell
  that is not a status, a path twice); a redirect_status path that is not a
  redirect, or a status that is not 301, 302, 307 or 308; https is set
  without both cert_pem and key_pem, or the certificate and key are not a
  valid pair; redirect_to_https set outside [http] or with no [https]

# HTTP STATUS

The service answers with the precise status for each situation (workspace
convention for web services).

200
: a file, or a Markdown page chosen by the Accept header

204
: an OPTIONS request; the Allow header lists GET, HEAD and OPTIONS

301
: a directory requested without its trailing slash, or a configured redirect
  (the default status of one)

302, 307, 308
: a configured redirect given that status (see REDIRECTS); 308 is also what
  the http service answers when redirect_to_https is set

304, 416
: a conditional or range request answered by the file server

400
: with redirect_to_https and an https host of 0.0.0.0 or ::, a request whose
  Host header is not a plain host name or address

401
: a protected route without a valid login. The WWW-Authenticate header names
  the scheme and the response is never cached, whatever Cache-Control the
  configuration sets.

403
: a dot path such as .git/ or .htaccess. This is refused whoever asks;
  toc.opml and bonbon.json in a .well-known directory (the site's, or any
  folder's own) and the ACME challenge files are the only exceptions.

404
: no such file

405
: any method but GET, HEAD or OPTIONS on a static path; the Allow header lists
  the methods that work

500
: a bug; the detail goes to the log, not the response

502, 503, 504
: a reverse proxy route whose backend answered with something that is not
  HTTP (502), cannot be reached (503) or timed out (504). Any other status a
  backend sends is passed through unchanged.

An error the service makes itself is a plain page for a browser. A client that
asks for JSON (an Accept header naming application/json and not text/html)
gets {"error": {"status": 403, "outcome": "forbidden", "message":
"Forbidden"}} with the same status. A 404 from the file server is always
plain text.
`

	// WebaccessMainHelp is the manual of the webaccess command.
	WebaccessMainHelp = `% {app_name}(1) {app_name} user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

{app_name} - User access manager for the wsfn webserver

# SYNOPSIS

{app_name} [OPTIONS]

{app_name} VERB CONFIG_FILE [PARAMETER]

# DESCRIPTION

A nimble user access manager for the wsfn webserver.

{app_name} sets up and manages the users and the paths that {app_name}'s
companion, webserver, protects with HTTP Basic authentication. It writes an
access file; the web service's configuration names that file.

This manual is divided into topics. "{app_name} -help topics" lists them and
"{app_name} -help TOPIC" prints one: each verb is a topic, and so is each
section from ACCESS CONTROL on.

# OPTIONS

-help [TOPIC]
: display this manual, or one topic of it; -help topics lists the topics

-license
: display license

-version
: display version

-o FILE
: write the output to FILE

# VERBS

help [TOPIC]
: display this manual, or help for TOPIC; help topics lists the topics

init [CONFIG_FILE]
: creates an access file, access.toml if no name is given. It has the Basic
  authentication type, the default encryption (argon2id), no users and no
  routes. Give it a name ending in .toml or .json.

update CONFIG_FILE USERNAME
: adds a user, or changes the password of a user that exists. It asks for the
  password on the terminal; what you type is not shown. The username is
  required.

remove CONFIG_FILE USERNAME
: removes a user. It exits 1 if there is no such user, and changes nothing.

list CONFIG_FILE
: lists the users, one on each line, sorted

test CONFIG_FILE USERNAME
: asks for a password on the terminal and says OK if it is that user's. It
  exits 1 if it is not. If the login works but the user's hash was made with
  older settings than a new password gets, it also says so on standard error.

routes VERB CONFIG_FILE [ROUTE ...]
: manages the routes, the paths that need a login. VERB is update (add routes),
  list or remove. You can update or remove more than one route at a time.

# EXAMPLES

Create an access file, add a user and a route:

~~~
{app_name} init access.toml
{app_name} update access.toml alice
{app_name} routes update access.toml /private/
~~~

Check a login:

~~~
{app_name} test access.toml alice
~~~

List the users and the routes:

~~~
{app_name} list access.toml
{app_name} routes list access.toml
~~~

Remove a user and a route:

~~~
{app_name} remove access.toml alice
{app_name} routes remove access.toml /private/
~~~

# ACCESS CONTROL

The web service protects the paths in the access file's routes and route_users
with HTTP Basic authentication, and lets in the users that file lists. The
service's configuration names the file with access_file, or with webserver's
access verb; see the AUTHENTICATION topic of webserver(1).

## Routes

With neither routes nor route_users every path is protected. A route covers a
whole directory name, and the path is cleaned first: /private covers /private
and /private/x and not /privatefoo, and /public/../private/x is /private/x. Case
does not matter: /PRIVATE/x is covered too, so a system that does not tell A
from a (macOS, Windows) cannot be used to get round a route.

If you add route_users to a file that has no routes, only the paths in
route_users need a login from then on and the rest of the site is open. Write
routes = [ "/" ] to keep everything protected.

routes update writes a route with its leading and trailing slash (/private/).
routes remove takes the route as it is written in the file, so give the
trailing slash.

~~~
{app_name} routes update access.toml /private "/api/"
{app_name} routes list access.toml
{app_name} routes remove access.toml /private/
~~~

A route that overlaps one already there (/private/ and /private/docs/) is
refused, and nothing is changed.

## Users for a route

route_users limits a path to a list of the users in the file: a user who can log
in but is not on the list is refused with 403 (a wrong password is 401). It is
how a site lets different people into different applications and leaves the web
root open. There is no verb for it: edit the file, as in the ACCESS FILE topic.
The longer path decides when two cover a request, and the web service refuses to
start, with exit 78, if a list names a user that is not in the file or is empty.

update keeps route_users when it sets a password. remove does not look at it, so
removing a user that a list names leaves a file that does not load (exit 78, the
message names the user and the path): edit route_users first, then remove the
user.

## The realm

The realm, auth_name in the file, is the label the browser shows in its login
box. It goes in an HTTP header, so it must be printable ASCII: anything else is
exit 78 when the file is loaded. init leaves it empty; edit the file to set
it.

# ACCESS FILE

The access file is TOML or JSON. Treat it as a secret: it holds the users and
their password hashes. {app_name} writes it with permissions 0600.

~~~toml
auth_type = "basic"
auth_name = "Restricted Area"
encryption = "argon2id"
routes = [ "/private/", "/admin/" ]

[access.alice]
hash = "$argon2id$v=19$m=47104,t=1,p=1$SALT$KEY"

[access.bob]
hash = "$argon2id$v=19$m=47104,t=1,p=1$SALT$KEY"

[route_users]
"/admin/" = [ "alice" ]
~~~

Here anyone in the file may use /private/, and only alice may use /admin/.

## Settings

auth_type
: the authentication type; basic

auth_name
: the realm shown by the browser's login box; printable ASCII

encryption
: the algorithm used for new passwords: argon2id (the default) or pbkdf2. It
  does not change what is stored for a user already in the file.

routes
: the paths that need a login; see the ACCESS CONTROL topic

[route_users]
: a table from a path to the users who may use it; the others get 403. With no
  routes, only these paths need a login; see the ACCESS CONTROL topic

[access.NAME]
: one table for each user, holding the hash of the password

## The old format

An access file written by an earlier version, with a salt and a key for each
user, does not load: it is exit 78, names the user and says to use
{app_name} update. Set each password again.

# PASSWORDS

A password is never stored. {app_name} stores a hash of it, made with a
password hash function and a salt of its own, and follows OWASP's Password
Storage Cheat Sheet.

## The two algorithms

argon2id
: the default. Argon2id with 46 MiB (47104 KiB) of memory, 1 iteration and 1
  degree of parallelism, a 16 byte salt and a 32 byte key.

pbkdf2
: for places that need a FIPS-140 validated function. PBKDF2 with HMAC-SHA-256
  and 600000 iterations, a 16 byte salt and a 32 byte key.

Set the one for new passwords with encryption in the access file. A file may
hold both: each hash says which it is.

## How a hash is stored

Each user's hash is one string that carries its algorithm, its parameters and
its salt (the PHC string format), with the salt and key in base64 without
padding:

~~~
$argon2id$v=19$m=47104,t=1,p=1$SALT$KEY
$pbkdf2-sha256$i=600000$SALT$KEY
~~~

A password is checked with the parameters written in its own hash, in constant
time. That is what lets the settings be raised in a later version without
locking anyone out. A hash that asks for more than 1 GiB of memory, 64
passes or 64 threads (Argon2id), or 10 million iterations (PBKDF2), is
refused.

## Older settings

A hash made with other settings than a new password gets still works, and is
reported: test says so on standard error, and the web service logs it once for
each user. To store the password with the current settings, set it again:

~~~
{app_name} update access.toml alice
~~~

The web service does not rewrite the access file, so it cannot do this for you
at login.

## What is not supported

The md5 and sha512 methods of earlier versions are gone. md5 was not salted,
and sha512 stored the password itself, so neither protected a password. An
access file that names one does not load (exit 78); use argon2id or pbkdf2 and
set each password again. Passwords are hashed as they are typed, with no
Unicode normalisation.

# EXIT STATUS

The exit codes are the workspace's (sysexits based) command line tool codes.
A script can tell what went wrong from the number alone.

0
: success; also what -help, -version and -license return

1
: no, a correct run whose answer is no: remove or test named a user that does
  not exist, test was given the wrong password, a route collides with one
  already defined, or a route to remove does not exist. Nothing is changed.

2
: usage: no action, an unknown action, option or help topic, the wrong number
  of parameters, no username where one is needed, or a file name that is not
  .toml or .json

66
: no input: the access file you named does not exist

70
: internal: a bug, or an error nothing classified

73
: cannot create: init found the file already exists, or the access file or the
  file given to -o cannot be written

74
: i/o: the password could not be read from the terminal, or a read or write
  failed part way

77
: no permission: the operating system refused access to a file

78
: configuration: the access file is present but wrong, in the old format, has
  a key this program does not know (a misspelt one), two route_users prefixes
  that are the same route, or names an encryption this program does not
  support
`
)
