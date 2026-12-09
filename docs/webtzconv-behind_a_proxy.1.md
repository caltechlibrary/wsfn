% webtzconv-behind_a_proxy(1) webtzconv user manual | version 0.1.3 0789dd0
% R. S. Doiel
% 2026-12-03

# NAME

webtzconv-behind_a_proxy - webserver can put webtzconv at a path of a site, or at the root beside static files.

# SYNOPSIS

webtzconv -help behind_a_proxy

# DESCRIPTION

webserver can put webtzconv at a path of a site, or at the root beside static
files. Start webtzconv and add the routes to webserver's configuration:

~~~toml
htdocs = "./public"

[http]
port = "8000"

[reverse_proxy."/tz/"]
url = "http://localhost:8001"
host = "backend"

[reverse_proxy."/convert"]
url = "http://localhost:8001"
host = "backend"
strip_prefix = false
match = "exact"
suffixes = [".html", ".json", ".md"]
~~~

The first route puts the service under /tz/: /tz/convert.json reaches it as
/convert.json, because the prefix is removed. The second puts it at the site's
root: only /convert and its three suffixed forms are forwarded, as they are, and
every other path, including /, is still the static site's.

host = "backend" is needed in both. By default webserver sends the client's own
Host header, as Apache's ProxyPreserveHost On does, and webtzconv refuses any
Host but its own with 421. With host = "backend" webserver sends the service's
host and port and sets X-Forwarded-For, X-Forwarded-Host and X-Forwarded-Proto
itself, throwing away copies a client sent, so the service's base URL shows the
address the client used and a client cannot choose it. See the REVERSE PROXY topic
of webserver(1).

# SEE ALSO

webtzconv(1)
