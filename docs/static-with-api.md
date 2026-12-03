% webserver Static Website with Dynamic API
% R. S. Doiel
% 2026-12-03

# NAME

static-with-api - A static website with a reverse proxy to an API backend

# SYNOPSIS

htdocs = DIRECTORY

[reverse_proxy]
PREFIX = BACKEND_URL

# DESCRIPTION

A common pattern: serve a static website and send the requests for an API to a
separate service, all from one host name. The files are served by webserver and
the API is answered by the backend. The manual pages for the topics,
`webserver help reverse_proxy` ([webserver-reverse_proxy(1)](webserver-reverse_proxy.1.md))
and `webserver help static_website`
([webserver-static_website(1)](webserver-static_website.1.md)), are the full
reference; this page puts them together.

# PREREQUISITES

1. The website's files in a directory, for example `./public`.
2. A backend service running, for example on `localhost:9000`.

# CONFIGURATION

~~~toml
htdocs = "./public"

[http]
port = "8000"

[reverse_proxy]
"/api/" = "http://localhost:9000/"
~~~

Start the server:

~~~bash
webserver start webserver.toml
~~~

# REQUEST ROUTING

| Request URL | Answered by | Backend URL |
|-------------|-------------|-------------|
| / | the file server | ./public/index.html |
| /about.html | the file server | ./public/about.html |
| /api/users | the reverse proxy | http://localhost:9000/users |
| /api/posts/123 | the reverse proxy | http://localhost:9000/posts/123 |

# THE PATH

The prefix is removed before the request is forwarded, the query is kept and
every method is forwarded. The path goes on as the client sent it, so an encoded
slash stays encoded: `/api/one%2Ftwo` reaches the backend as `/one%2Ftwo`.

1. The browser requests `GET /api/users?q=test`.
2. webserver matches the prefix `/api/`.
3. It forwards `/users?q=test` to `http://localhost:9000/`.
4. The backend's answer goes back to the browser.

A prefix should end in a slash, may not be empty and may not overlap another
(`/api/` and `/api/users/`). A route that cannot work is exit 78 when the
configuration loads.

# WHEN THE BACKEND CANNOT ANSWER

A backend that cannot be reached is a 503, one that times out is a 504 and one
that answers with something that is not HTTP is a 502. Any other status the
backend sends, 404 and 500 included, is passed through unchanged. A browser that
asks for JSON gets `{"error": {...}}`.

# MORE THAN ONE BACKEND

~~~toml
[reverse_proxy]
"/api/" = "http://api-service:9000/"
"/auth/" = "https://auth.example.org/"
"/search/" = "http://search-service:9002/"
~~~

A target is an http or https URL.

# A SERVICE ONLY FOR THE API

When there are no files to serve, set `no_static = true`. webserver then serves
no files at all and any path that is not routed is a 404:

~~~toml
no_static = true

[http]
port = "8000"

[reverse_proxy]
"/api/" = "http://localhost:9000/"
~~~

# LOGIN IN FRONT OF THE API

An access file, written by `webaccess`, protects paths with a login. It applies
in front of the proxied service, so the backend is only reached by someone who
has logged in:

~~~toml
access_file = "access.toml"
remote_user_header = "X-Remote-User"
~~~

With `remote_user_header` set, a request that logged in carries that header with
the user's name, as Apache with Shibboleth does, and any copy of it that a client
sent is removed. The backend must trust the header, so it must not be reachable
except through webserver. See [webserver-authentication(1)](webserver-authentication.1.md)
and [webserver-reverse_proxy(1)](webserver-reverse_proxy.1.md).

# HEADERS AND CORS

`[response_headers]` adds headers to the responses under a path prefix, those of
the proxied service included, and a configured value replaces one the backend
sent. A 401 or 403 keeps `Cache-Control: no-store` whatever is configured.

~~~toml
[response_headers."/api/"]
"Cache-Control" = "no-cache, must-revalidate"
~~~

Your CORS policy and your authentication apply in front of the proxied service.
If the backend also sends CORS headers, both apply, so configure CORS in one
place. `[cors_routes]` sets a policy for one prefix. See
[webserver-response_headers(1)](webserver-response_headers.1.md) and
[webserver-cors(1)](webserver-cors.1.md).

# DEVELOPMENT

The backend on port 9000 and webserver on port 8000:

~~~toml
htdocs = "./public"

[http]
port = "8000"

[reverse_proxy]
"/api/" = "http://localhost:9000/"
"/graphql/" = "http://localhost:4000/"
~~~

- the site: http://localhost:8000/
- the API: http://localhost:8000/api/
- GraphQL: http://localhost:8000/graphql/

# PRODUCTION

Use HTTPS, and have the http service send visitors to it:

~~~toml
htdocs = "/var/www/html"

[http]
port = "80"
redirect_to_https = true

[https]
cert_pem = "/etc/letsencrypt/live/example.com/fullchain.pem"
key_pem = "/etc/letsencrypt/live/example.com/privkey.pem"
port = "443"

[reverse_proxy]
"/api/" = "http://localhost:9000/"
~~~

`redirect_to_https` answers every http request with a 308 to the https service;
the ACME challenge files stay reachable over http, so `certbot --webroot` keeps
working. See [TLS](tls.md).

# A GO PROGRAM'S OWN HANDLERS

A Go program that embeds wsfn can put its own handler at a prefix with
`WebService.Mounts`, instead of proxying to another process. See
[embedding](embedding.md).

# SEE ALSO

reverse-proxy, static-website, tls, embedding
