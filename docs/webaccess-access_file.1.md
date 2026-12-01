% webaccess-access_file(1) webaccess user manual | version 0.1.1 9058d90
% R. S. Doiel
% 2026-12-01

# NAME

webaccess-access_file - The access file is TOML or JSON.

# SYNOPSIS

webaccess -help access_file

# DESCRIPTION

The access file is TOML or JSON. Treat it as a secret: it holds the users and
their password hashes. webaccess writes it with permissions 0600.

~~~toml
auth_type = "basic"
auth_name = "Restricted Area"
encryption = "argon2id"
routes = [ "/private/", "/admin/" ]

[access.alice]
hash = "$argon2id$v=19$m=47104,t=1,p=1$SALT$KEY"
~~~

## Settings

auth_type
: the authentication type; basic

auth_name
: the realm shown by the browser's login box; printable ASCII

encryption
: the algorithm used for new passwords: argon2id (the default) or pbkdf2. It
  does not change what is stored for a user already in the file.

routes
: the paths that need a login; see the ACCESS CONTROL topic

[access.NAME]
: one table for each user, holding the hash of the password

## The old format

An access file written by an earlier version, with a salt and a key for each
user, does not load: it is exit 78, names the user and says to use
webaccess update. Set each password again.

# SEE ALSO

webaccess(1)
