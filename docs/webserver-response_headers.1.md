% webserver-response_headers(1) webserver user manual | version 0.1.4 74a1e1a
% R. S. Doiel
% 2026-12-09

# NAME

webserver-response_headers - [response_headers] adds headers to every response under a path prefix: a file, a page from a...

# SYNOPSIS

webserver -help response_headers

# DESCRIPTION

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
and Content-Encoding, which webserver sets itself, and Set-Cookie are refused. A
header that cannot be sent is exit 78 when the configuration loads.

# SEE ALSO

webserver(1)
