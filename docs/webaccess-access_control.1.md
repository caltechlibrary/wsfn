% webaccess-access_control(1) webaccess user manual | version 0.1.1 5692403
% R. S. Doiel
% 2026-12-01

# NAME

webaccess-access_control - The web service protects the paths in the access file's routes with HTTP Basic authentication,...

# SYNOPSIS

webaccess -help access_control

# DESCRIPTION

The web service protects the paths in the access file's routes with HTTP Basic
authentication, and lets in the users that file lists. The service's
configuration names the file with access_file, or with webserver's access verb;
see the AUTHENTICATION topic of webserver(1).

## Routes

With no routes every path is protected. A route covers a whole directory name,
and the path is cleaned first: /private covers /private and /private/x and not
/privatefoo, and /public/../private/x is /private/x.

routes update writes a route with its leading and trailing slash (/private/).
routes remove takes the route as it is written in the file, so give the
trailing slash.

~~~
webaccess routes update access.toml /private "/api/"
webaccess routes list access.toml
webaccess routes remove access.toml /private/
~~~

A route that overlaps one already there (/private/ and /private/docs/) is
refused, and nothing is changed.

## The realm

The realm, auth_name in the file, is the label the browser shows in its login
box. It goes in an HTTP header, so it must be printable ASCII: anything else is
exit 78 when the file is loaded. init leaves it empty; edit the file to set
it.

# SEE ALSO

webaccess(1)
