% webserver-redirects(1) webserver user manual | version 0.1.2 abe831e
% R. S. Doiel
% 2026-12-02

# NAME

webserver-redirects - Redirects send a path to another path on the same server, with a 301 (moved permanently) unless...

# SYNOPSIS

webserver -help redirects

# DESCRIPTION

Redirects send a path to another path on the same server, with a 301 (moved
permanently) unless you give another status (see The status). They are in the
configuration, in a CSV file, or both.

~~~toml
redirects_csv = "redirects.csv"

[redirects]
"/old/" = "/new/"
"/a.html" = "/b.html"
~~~

## The CSV file

One redirect on each line, in columns separated by commas, as in any CSV file
(a cell with a comma or a line break in it is in double quotes). Only the first
three columns are used:

1. the path
2. where it goes
3. the status, optional: 301, 302, 307 or 308. Empty, or no third column, is 301.

Any column after the third is ignored: use it for notes, a ticket number, who
asked, or what another tool wants. webserver never reads, logs or serves it.

A line starting with # is a comment. A path without its leading slash gets one.
A row whose first three cells are empty is an empty row and is skipped, whatever
is after them, so a spreadsheet can have blank rows between groups. Rows may have
different numbers of columns. These are errors, each naming the file and the line:
a row with one column, an empty path, an empty destination, a third column that
is not 301, 302, 307 or 308, and a path that an earlier row already has.

~~~csv
# path, destination, status, notes
/old/,/new/,,moved in the 2026 site migration
a.html,b.html
/maintenance/,/back-soon/,307,"temporary, remove after the upgrade"
~~~

## How a path is matched

A redirect matches the start of the path: /old/ covers /old/page, and
/old/page?x=1 goes to /new/page?x=1, with the query kept. A trailing slash is
kept: /old/ goes to /new/. A path that is in both the CSV file and the table
takes the table's destination, and when webserver starts it writes a line to
its log, beginning redirects:, for each such path, saying what each one had and
that the table is used. Redirects are applied after the login and in front of
the reverse proxy and the files.

## The status

A redirect is sent with 301 unless a status is given: in the third column of the
CSV file, or in [redirect_status], a table from the path of a redirect, in
[redirects] or in the CSV file, to a status. 301 and 308 are permanent, 302 and
307 temporary; 307 and 308 keep the method of the request (a POST stays a POST)
where 301 and 302 may not. A browser keeps a 301 or 308 for good, so use 302 or
307 for a redirect that you will take away.

~~~toml
[redirects]
"/old/" = "/new/"
"/maintenance/" = "/back-soon/"

[redirect_status]
"/maintenance/" = 307
~~~

A path in [redirect_status] must be the path of a redirect, written as it is
there, and the status one of the four: anything else is exit 78 when the
configuration loads, because a misspelt path would otherwise leave a temporary
redirect permanent without a word. [redirect_status] wins over the third column.
When the table replaces a CSV row's destination, the row's status goes with it:
the redirect is a 301 unless [redirect_status] names it.

## Rules

Both paths start with a single slash, are printable ASCII (percent-encode
anything else) and are on this server: a destination of //host/ or
https://example.org/ is refused, so a redirect cannot send a browser to another
site. Two paths may not overlap (/a/ and /a/b/). A redirect that cannot work is
exit 78 when the configuration loads; a CSV file that is not there is exit 66.

# SEE ALSO

webserver(1)
