% webserver CORS Configuration | version 0.1.0 5662b20
% R. S. Doiel
% 2026-12-01

# NAME

cors - Cross-Origin Resource Sharing configuration

# SYNOPSIS

[cors]
origins = [ ORIGIN, ... ]
methods = [ METHOD, ... ]
headers = [ HEADER, ... ]
exposed_headers = [ HEADER, ... ]
allow_credentials = BOOLEAN
max_age = SECONDS

# DESCRIPTION

Cross-Origin Resource Sharing (CORS) lets a web page from one origin read
responses from another. The browser enforces it; the server says what it
allows. An origin is a scheme, a host and a port, for example
https://apps.library.caltech.edu.

The [cors] section of the configuration says which origins may read what
webserver serves, and which methods and headers they may use. webserver
applies the policy to everything it serves, including reverse proxied
responses and 401 answers, and answers a preflight request itself, before
asking for a login.

# CONFIGURATION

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

# SETTINGS

origins
: the origins that are allowed (see below). One or more.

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
  cookies and HTTP authentication may be used. See CREDENTIALS.

max_age
: how many seconds a browser may keep a preflight answer. Zero leaves the
  browser's own default, 5 seconds. Browsers cap what you ask for (Firefox at
  24 hours, Chromium at 2 hours).

# ORIGINS

The standard's Access-Control-Allow-Origin header holds a single origin, or
"*". It cannot list several origins and it has no wildcard host. So webserver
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

# DEFAULT BEHAVIOR

With no [cors] section any origin may read (Access-Control-Allow-Origin: *)
and a preflight allows GET, HEAD and OPTIONS. A [cors] section with no origin
is an error; write origins = [ "*" ] if you mean any origin.

An origin that is not allowed gets none of the CORS headers. The request is
still answered; the browser is what refuses it.

# PREFLIGHT REQUESTS

A browser asks before a request that is not simple (a method other than GET,
HEAD or POST, or a header it does not send by itself, such as Authorization)
with an OPTIONS request carrying Origin and Access-Control-Request-Method.
webserver answers it with 204, the allowed methods, headers and maximum age,
and does not pass it on. Every header the page will send has to be in headers.

# CREDENTIALS

With allow_credentials = true the standard does not allow "*" for the origin,
the methods, the headers or the exposed headers. Name them. webserver refuses
to start with a policy that breaks this, and says which setting.

# REVERSE PROXY

The policy is applied by webserver, in front of the proxied service. Set
CORS up in one place: if the service behind also sends CORS headers, both
apply.

# TESTING

~~~bash
curl -si http://localhost:8000/ -H "Origin: https://apps.library.caltech.edu"

curl -si -X OPTIONS http://localhost:8000/api/data \
  -H "Origin: https://apps.library.caltech.edu" \
  -H "Access-Control-Request-Method: POST" \
  -H "Access-Control-Request-Headers: authorization"
~~~

# TROUBLESHOOTING

No Access-Control-Allow-Origin in the answer:
- the Origin you sent is not in origins; check the scheme and the port
- there is no Origin header in the request (a browser always sends one)

A preflight fails in the browser:
- the method is not in methods, or a header the page sends is not in headers
- Authorization has to be named in headers; "*" does not cover it

A script cannot read a header:
- add it to exposed_headers

# SEE ALSO

config-file, reverse-proxy, authentication
