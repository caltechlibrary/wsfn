% webserver-authentication(1) webserver user manual | version 0.1.3 0789dd0
% R. S. Doiel
% 2026-12-03

# NAME

webserver-authentication - Paths can be protected with HTTP Basic authentication.

# SYNOPSIS

webserver -help authentication

# DESCRIPTION

Paths can be protected with HTTP Basic authentication. The users and the paths
are in an access file, which the webaccess command writes, and the
configuration names it:

~~~toml
access_file = "access.toml"
~~~

or, from the command line:

~~~
webserver access webserver.toml access.toml
~~~

## Which paths

The access file says which paths need a login. Its routes name them, and its
route_users name them too and limit each to a list of users (see below). With
neither, every path is protected, so a file that holds only users locks the whole
site.

Adding route_users to such a file changes that. With route_users and no routes
only the paths in route_users need a login, and the rest of the site, the web
root included, is open. Write routes = [ "/" ] as well to keep everything behind
a login. When it starts webserver writes a line to its log, beginning access:,
that says which paths need a login and which are limited to a list, or that every
path needs a login; read it after you change the file.

A route covers a whole directory name: /private covers /private and /private/x
and not /privatefoo. The request path is cleaned before it is compared, so
/public/../private/x is /private/x and is protected. Case does not matter:
/PRIVATE/x is protected by /private too, on every system, because a file system
that does not tell A from a (macOS and Windows) would serve private/x for it.
Where it does tell them apart, /Private/ is protected as well, which is the safe
side. This is for routes and route_users only; response_headers and cors_routes
match with case.

## Limiting a path to some users

route_users, a table in the access file, gives a path and the users who may use
it. It is for a site where each application admits different people, as the
applications behind Apache and Shibboleth do, with the web root left open. The
access file example is in the ACCESS FILE topic of webaccess(1).

A user who can log in but is not on the list of the path gets 403, not 401: the
password was right, so the browser is not asked for it again. A wrong or missing
password is always 401, so the answer does not say whether a user exists. The
list covers everything webserver serves under the path: files, a proxied
service and redirects. A refused request never reaches the service, and the log
says who was refused and where.

When two paths cover a request, the longer one decides: /apps/ limited to alice
and /apps/cold/ limited to bob means bob alone may use /apps/cold/ and alice may
use the rest of /apps/. A route in routes, which lets in any user, never widens a
list that covers the same path. A list that names a user the access file does
not have, or is empty, is exit 78, as is a path without its leading slash, and
so are two paths that are the same route (/cold/ and /Cold/, or /cold and
/cold/). User names match exactly, with case.

## The login

The browser shows the realm, auth_name in the access file, in its login box.
The realm goes in an HTTP header, so it must be printable ASCII; anything else,
such as an accented letter, is a configuration error (exit 78) when the file is
loaded. A quote or backslash in it is escaped. A request without a valid login
is answered 401 with a WWW-Authenticate header, and the answer is never cached.

## Passwords

The access file holds a hash for each user, never the password. How it is made,
and what to do when the settings change, are in the PASSWORDS topic of
webaccess(1). An access file written by an earlier version, or one that names
md5 or sha512, does not load: set each password again with webaccess update.

## Use HTTPS

Basic authentication sends the password with every request, only encoded, so
protect paths on an https service.

~~~toml
access_file = "access.toml"

[https]
cert_pem = "/etc/ssl/site/fullchain.pem"
key_pem = "/etc/ssl/site/privkey.pem"
~~~

Restrict the access file's permissions (webaccess writes it mode 0600).

## Order

CORS comes first, so a preflight, which carries no credentials, is answered
before a login is asked for. Redirects, the reverse proxy and the files come
after the login, so what is protected stays protected.

## Testing

~~~bash
curl -I http://localhost:8000/admin/
curl -I -u username:password http://localhost:8000/admin/
~~~

# SEE ALSO

webserver(1)
