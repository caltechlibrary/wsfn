% webserver URL Redirects
% R. S. Doiel
% 2026-01-05

# NAME

redirects - Configure URL redirects

# SYNOPSIS

[redirects]
SOURCE = DESTINATION

redirects_csv = CSV_FILE

[redirect_status]
SOURCE = STATUS

# DESCRIPTION

A redirect sends a path to another path on the same server. It is sent with 301
(Moved Permanently) unless a status is given. The manual page for the topic,
`webserver help redirects` (also [webserver-redirects(1)](webserver-redirects.1.md)),
is the full reference.

# CONFIGURATION

## Inline

~~~toml
[redirects]
"/old-path/" = "/new-path/"
"/a.html" = "/b.html"
~~~

## External CSV file

~~~toml
redirects_csv = "redirects.csv"
~~~

One redirect on each row. Only the first three columns are used: the path, where
it goes, and an optional status (301, 302, 307 or 308; empty is 301). A column
after the third is ignored, so it can hold notes, a ticket number or something for
another tool: webserver never reads, logs or serves it.

~~~csv
# path, destination, status, notes
/old/,/new/,,moved in the 2026 site migration
a.html,b.html
/maintenance/,/back-soon/,307,"temporary, remove after the upgrade"
~~~

A line starting with # is a comment. A path without its leading slash gets one. A
row whose first three cells are empty is an empty row and is skipped, so a
spreadsheet can have blank rows between groups. Rows may have different numbers
of columns. A row with one column, an empty path or destination, a third column
that is not a status, or a path that an earlier row has is an error that names
the file and the line.

# STATUS

| Status | Meaning | Method kept |
|--------|---------|-------------|
| 301 | moved permanently (the default) | not always |
| 302 | found, temporary | not always |
| 307 | temporary redirect | yes |
| 308 | permanent redirect | yes |

Set one in the third column of the CSV file, or in `[redirect_status]`, a table
from the path of a redirect (in `[redirects]` or in the CSV file) to its status:

~~~toml
[redirects]
"/maintenance/" = "/back-soon/"

[redirect_status]
"/maintenance/" = 307
~~~

`[redirect_status]` wins over the CSV column. A path in it that is not the path
of a redirect, or a status that is not one of the four, stops the server from
starting (exit 78), because a misspelt path would otherwise leave a temporary
redirect permanent. A browser keeps a 301 or 308 for good, so use 302 or 307 for
a redirect you will take away.

# PATH MATCHING

A redirect matches the start of the path.

- `/old/` matches `/old/`, `/old/page.html` and `/old/subdir/file.txt`
- the part after the match is kept: `/old/page.html?x=1` goes to `/new/page.html?x=1`
- a trailing slash is kept: `/old/` goes to `/new/`
- write the trailing slash for a directory: `/old` also matches `/older`

Two paths may not overlap (`/a/` and `/a/b/`): the server refuses to start. A path
in both `redirects_csv` and `[redirects]` uses the table's destination, and the
server writes a line to its log, beginning `redirects:`, for each one when it
starts.

# RULES

Both paths start with a single slash, are printable ASCII (percent-encode anything
else) and are on this server. A destination of `//host/` or `https://example.org/`
is refused, so a redirect cannot send a browser to another site. A redirect that
cannot work is exit 78 when the configuration loads; a CSV file that is not there
is exit 66.

# HTTP TO HTTPS

Do not use `[redirects]` for this. Set `redirect_to_https = true` in `[http]`;
see [TLS](tls.md).

# COMBINING WITH THE LOGIN AND THE REVERSE PROXY

Redirects are applied after the login is checked and before the reverse proxy and
the files:

~~~toml
[redirects]
"/api/v1/" = "/api/v2/"

[reverse_proxy]
"/api/" = "http://backend:9000/"
~~~

A request for `/api/v1/users` is redirected to `/api/v2/users`, and that request
is proxied to the backend.

# TROUBLESHOOTING

A redirect does not happen:

- check the spelling of the path, which is case-sensitive
- check the log: the server writes a line for each redirect it sends
- a browser that saw a 301 or 308 keeps it, so test with a fresh profile or `curl -I`

A redirect loop: avoid a circle, `/a` to `/b` and `/b` to `/a`.

# SEE ALSO

config-file, reverse-proxy, static-website, tls
