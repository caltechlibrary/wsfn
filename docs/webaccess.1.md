% webaccess(1) webaccess user manual | version 0.1.3 7995cb6
% R. S. Doiel
% 2026-12-03

# NAME

webaccess - User access manager for the wsfn webserver

# SYNOPSIS

webaccess [OPTIONS]

webaccess VERB CONFIG_FILE [PARAMETER]

# DESCRIPTION

A nimble user access manager for the wsfn webserver.

webaccess sets up and manages the users and the paths that webaccess's
companion, webserver, protects with HTTP Basic authentication. It writes an
access file; the web service's configuration names that file.

This manual is divided into topics. "webaccess -help topics" lists them and
"webaccess -help TOPIC" prints one: each verb is a topic, and so is each
section from ACCESS CONTROL on.

# OPTIONS

-help [TOPIC]
: display this manual, or one topic of it; -help topics lists the topics

-license
: display license

-version
: display version

-o FILE
: write the output to FILE

# VERBS

help [TOPIC]
: display this manual, or help for TOPIC; help topics lists the topics

init [CONFIG_FILE]
: creates an access file, access.toml if no name is given. It has the Basic
  authentication type, the default encryption (argon2id), no users and no
  routes. Give it a name ending in .toml or .json.

update CONFIG_FILE USERNAME
: adds a user, or changes the password of a user that exists. It asks for the
  password on the terminal; what you type is not shown. The username is
  required.

remove CONFIG_FILE USERNAME
: removes a user. It exits 1 if there is no such user, and changes nothing.

list CONFIG_FILE
: lists the users, one on each line, sorted

test CONFIG_FILE USERNAME
: asks for a password on the terminal and says OK if it is that user's. It
  exits 1 if it is not. If the login works but the user's hash was made with
  older settings than a new password gets, it also says so on standard error.

routes VERB CONFIG_FILE [ROUTE ...]
: manages the routes, the paths that need a login. VERB is update (add routes),
  list or remove. You can update or remove more than one route at a time.

# EXAMPLES

Create an access file, add a user and a route:

~~~
webaccess init access.toml
webaccess update access.toml alice
webaccess routes update access.toml /private/
~~~

Check a login:

~~~
webaccess test access.toml alice
~~~

List the users and the routes:

~~~
webaccess list access.toml
webaccess routes list access.toml
~~~

Remove a user and a route:

~~~
webaccess remove access.toml alice
webaccess routes remove access.toml /private/
~~~

# ACCESS CONTROL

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

# ACCESS FILE

The access file is TOML or JSON. Treat it as a secret: it holds the users and
their password hashes. webaccess writes it with permissions 0600.

~~~toml
auth_type = "basic"
auth_name = "Restricted Area"
encryption = "argon2id"
routes = [ "/private/", "/admin/" ]

[access.alice]
hash = "$argon2id$v=19$m=47104,t=1,p=1$SALT$KEY"

[access.bob]
hash = "$argon2id$v=19$m=47104,t=1,p=1$SALT$KEY"

[route_users]
"/admin/" = [ "alice" ]
~~~

Here anyone in the file may use /private/, and only alice may use /admin/.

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

[route_users]
: a table from a path to the users who may use it; the others get 403. With no
  routes, only these paths need a login; see the ACCESS CONTROL topic

[access.NAME]
: one table for each user, holding the hash of the password

## The old format

An access file written by an earlier version, with a salt and a key for each
user, does not load: it is exit 78, names the user and says to use
webaccess update. Set each password again.

# PASSWORDS

A password is never stored. webaccess stores a hash of it, made with a
password hash function and a salt of its own, and follows OWASP's Password
Storage Cheat Sheet.

## The two algorithms

argon2id
: the default. Argon2id with 46 MiB (47104 KiB) of memory, 1 iteration and 1
  degree of parallelism, a 16 byte salt and a 32 byte key.

pbkdf2
: for places that need a FIPS-140 validated function. PBKDF2 with HMAC-SHA-256
  and 600000 iterations, a 16 byte salt and a 32 byte key.

Set the one for new passwords with encryption in the access file. A file may
hold both: each hash says which it is.

## How a hash is stored

Each user's hash is one string that carries its algorithm, its parameters and
its salt (the PHC string format), with the salt and key in base64 without
padding:

~~~
$argon2id$v=19$m=47104,t=1,p=1$SALT$KEY
$pbkdf2-sha256$i=600000$SALT$KEY
~~~

A password is checked with the parameters written in its own hash, in constant
time. That is what lets the settings be raised in a later version without
locking anyone out. A hash that asks for more than 1 GiB of memory, 64
passes or 64 threads (Argon2id), or 10 million iterations (PBKDF2), is
refused.

## Older settings

A hash made with other settings than a new password gets still works, and is
reported: test says so on standard error, and the web service logs it once for
each user. To store the password with the current settings, set it again:

~~~
webaccess update access.toml alice
~~~

The web service does not rewrite the access file, so it cannot do this for you
at login.

## What is not supported

The md5 and sha512 methods of earlier versions are gone. md5 was not salted,
and sha512 stored the password itself, so neither protected a password. An
access file that names one does not load (exit 78); use argon2id or pbkdf2 and
set each password again. Passwords are hashed as they are typed, with no
Unicode normalisation.

# EXIT STATUS

The exit codes are the workspace's (sysexits based) command line tool codes.
A script can tell what went wrong from the number alone.

0
: success; also what -help, -version and -license return

1
: no, a correct run whose answer is no: remove or test named a user that does
  not exist, test was given the wrong password, a route collides with one
  already defined, or a route to remove does not exist. Nothing is changed.

2
: usage: no action, an unknown action, option or help topic, the wrong number
  of parameters, no username where one is needed, or a file name that is not
  .toml or .json

66
: no input: the access file you named does not exist

70
: internal: a bug, or an error nothing classified

73
: cannot create: init found the file already exists, or the access file or the
  file given to -o cannot be written

74
: i/o: the password could not be read from the terminal, or a read or write
  failed part way

77
: no permission: the operating system refused access to a file

78
: configuration: the access file is present but wrong, in the old format, has
  a key this program does not know (a misspelt one), two route_users prefixes
  that are the same route, or names an encryption this program does not
  support

