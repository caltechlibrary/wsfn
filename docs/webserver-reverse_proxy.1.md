% webserver-reverse_proxy(1) webserver user manual | version 0.1.2 abe831e
% R. S. Doiel
% 2026-12-02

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
