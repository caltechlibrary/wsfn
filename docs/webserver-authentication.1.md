% webserver-authentication(1) webserver user manual | version 0.1.0 c734ad4
% R. S. Doiel
% 2026-01-05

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

The access file's routes say which paths need a login. With no routes every
path is protected. A route covers a whole directory name: /private covers
/private and /private/x and not /privatefoo. The request path is cleaned
before it is compared, so /public/../private/x is /private/x and is protected.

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
