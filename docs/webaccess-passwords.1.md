% webaccess-passwords(1) webaccess user manual | version 0.1.2 d103683
% R. S. Doiel
% 2026-12-02

# NAME

webaccess-passwords - A password is never stored. webaccess stores a hash of it, made with a password hash function and...

# SYNOPSIS

webaccess -help passwords

# DESCRIPTION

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

# SEE ALSO

webaccess(1)
