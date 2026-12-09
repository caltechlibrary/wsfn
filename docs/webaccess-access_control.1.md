% webaccess-access_control(1) webaccess user manual | version 0.1.4 74a1e1a
% R. S. Doiel
% 2026-12-09

# NAME

webaccess-access_control - The web service protects the paths in the access file's routes and route_users with HTTP Basic...

# SYNOPSIS

webaccess -help access_control

# DESCRIPTION

The web service protects the paths in the access file's routes and route_users
with HTTP Basic authentication, and lets in the users that file lists. The
service's configuration names the file with access_file, or with webserver's
access verb; see the AUTHENTICATION topic of webserver(1).

## Routes

With neither routes nor route_users every path is protected. A route covers a
whole directory name, and the path is cleaned first: /private covers /private
and /private/x and not /privatefoo, and /public/../private/x is /private/x. Case
does not matter: /PRIVATE/x is covered too, so a system that does not tell A
from a (macOS, Windows) cannot be used to get round a route.

If you add route_users to a file that has no routes, only the paths in
route_users need a login from then on and the rest of the site is open. Write
routes = [ "/" ] to keep everything protected.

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

## Users for a route

route_users limits a path to a list of the users in the file: a user who can log
in but is not on the list is refused with 403 (a wrong password is 401). It is
how a site lets different people into different applications and leaves the web
root open. There is no verb for it: edit the file, as in the ACCESS FILE topic.
The longer path decides when two cover a request, and the web service refuses to
start, with exit 78, if a list names a user that is not in the file or is empty.

update keeps route_users when it sets a password. remove does not look at it, so
removing a user that a list names leaves a file that does not load (exit 78, the
message names the user and the path): edit route_users first, then remove the
user.

## The realm

The realm, auth_name in the file, is the label the browser shows in its login
box. It goes in an HTTP header, so it must be printable ASCII: anything else is
exit 78 when the file is loaded. init leaves it empty; edit the file to set
it.

# SEE ALSO

webaccess(1)
