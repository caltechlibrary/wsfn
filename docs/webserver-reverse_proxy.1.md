% webserver-reverse_proxy(1) webserver user manual | version 0.1.4 74a1e1a
% R. S. Doiel
% 2026-12-09

# NAME

webserver-reverse_proxy - A reverse proxy forwards requests whose path starts with a prefix to another service, which lets...

# SYNOPSIS

webserver -help reverse_proxy

# DESCRIPTION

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
X-Remote-User, which Apache sets from the login. webserver can do the same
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
if the request logged in to webserver on a path that the access file protects
(see AUTHENTICATION), the header is set to the user name. A request on a path
with no login reaches the service with no such header, even if the client sent
credentials, because webserver did not check them. The Authorization header is
passed on as it came.

The service has to trust the header, so it must not be reachable except through
webserver (or a firewall that allows only webserver): anyone who can connect to
the service directly can send the header themselves. The name must be a valid
header name and not Authorization or Host; anything else is exit 78 when the
configuration loads.

# SEE ALSO

webserver(1)
