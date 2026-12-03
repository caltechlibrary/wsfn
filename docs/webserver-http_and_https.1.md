% webserver-http_and_https(1) webserver user manual | version 0.1.3 7995cb6
% R. S. Doiel
% 2026-12-03

# NAME

webserver-http_and_https - A service is the address webserver listens on.

# SYNOPSIS

webserver -help http_and_https

# DESCRIPTION

A service is the address webserver listens on. Both can be set, and then both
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
webserver start http://localhost:8080
webserver url webserver.toml https://example.org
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

# SEE ALSO

webserver(1)
