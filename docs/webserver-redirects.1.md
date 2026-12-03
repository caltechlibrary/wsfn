% webserver-redirects(1) webserver user manual | version 0.1.2 abe831e
% R. S. Doiel
% 2026-12-02

# NAME

webserver-redirects - Redirects send a path to another path on the same server with a 301 (moved permanently).

# SYNOPSIS

webserver -help redirects

# DESCRIPTION

Redirects send a path to another path on the same server with a 301 (moved
permanently). They are in the configuration, in a CSV file, or both.

~~~toml
redirects_csv = "redirects.csv"

[redirects]
"/old/" = "/new/"
"/a.html" = "/b.html"
~~~

## The CSV file

One redirect on each line, the path and where it goes, separated by a comma.
A line starting with # is a comment. A path without its leading slash gets
one. A line that is not exactly two fields is an error that names the file and
the line.

~~~csv
# old path, new path
/old/,/new/
a.html,b.html
~~~

## How a path is matched

A redirect matches the start of the path: /old/ covers /old/page, and
/old/page?x=1 goes to /new/page?x=1, with the query kept. A trailing slash is
kept: /old/ goes to /new/. A path that is in both the CSV file and the table
takes the table's destination. Redirects are applied after the login and in
front of the reverse proxy and the files.

## Rules

Both paths start with a single slash, are printable ASCII (percent-encode
anything else) and are on this server: a destination of //host/ or
https://example.org/ is refused, so a redirect cannot send a browser to another
site. Two paths may not overlap (/a/ and /a/b/). A redirect that cannot work is
exit 78 when the configuration loads; a CSV file that is not there is exit 66.

# SEE ALSO

webserver(1)
