% webserver-redirects(1) webserver user manual | version 0.1.1 9058d90
% R. S. Doiel
% 2026-12-01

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

# SEE ALSO

webserver(1)
