% webserver-reverse_proxy(1) webserver user manual | version 0.1.1 5692403
% R. S. Doiel
% 2026-12-01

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

A prefix may not be empty, should end in a slash, and may not overlap another
(/api/ and /api/users/). A target must be an http or https URL. A route that
cannot work is exit 78 when the configuration loads.

## When the backend cannot answer

A backend that cannot be reached is 503, one that times out is 504, and one
that answers with something that is not HTTP is 502. Any other status the
backend sends, 404 and 500 included, is passed through unchanged. A browser
that asks for JSON gets {"error": {...}} (see HTTP STATUS).

## CORS and authentication

Your CORS policy and your authentication apply in front of the proxied
service. If the service also sends CORS headers, both apply, so configure CORS
in one place.

# SEE ALSO

webserver(1)
