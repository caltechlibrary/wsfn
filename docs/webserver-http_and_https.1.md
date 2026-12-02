% webserver-http_and_https(1) webserver user manual | version 0.1.2 d103683
% R. S. Doiel
% 2026-12-02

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

There is no automatic redirect from http to https.

# SEE ALSO

webserver(1)
