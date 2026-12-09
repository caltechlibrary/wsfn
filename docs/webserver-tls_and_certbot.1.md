% webserver-tls_and_certbot(1) webserver user manual | version 0.1.4 1119972
% R. S. Doiel
% 2026-12-09

# NAME

webserver-tls_and_certbot - HTTPS needs a certificate and its private key, each in a PEM file. ~~~toml [https] host =...

# SYNOPSIS

webserver -help tls_and_certbot

# DESCRIPTION

HTTPS needs a certificate and its private key, each in a PEM file.

~~~toml
[https]
host = "example.org"
port = "443"
cert_pem = "/etc/ssl/site/fullchain.pem"
key_pem = "/etc/ssl/site/privkey.pem"
~~~

The pair is checked when webserver starts: a file that is missing is exit 66,
and files that are not a certificate and its key are exit 78. The certificate
is presented through a loader that checks both files at each handshake and
loads them again when either has changed (its modification time or size). A
renewed certificate is therefore served without a restart. A renewal caught
half way (the new certificate written and its key not yet, or a file cut short)
leaves the certificate in use as it is; the files that could not be loaded are
logged once, and loading is tried again when they change again.

## A certificate for development

~~~bash
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes \
  -days 30 -subj "/CN=localhost" \
  -addext "subjectAltName=DNS:localhost,IP:127.0.0.1" \
  -keyout key.pem -out cert.pem
~~~

A browser will not trust it until you tell it to.

## Let's Encrypt and certbot

certbot keeps the current certificate in /etc/letsencrypt/live/NAME/ as
fullchain.pem and privkey.pem. They are links into /etc/letsencrypt/archive/:
a renewal writes new files there and repoints the links, and webserver
follows the links. Point the service at the live files:

~~~toml
[https]
host = "example.org"
port = "443"
cert_pem = "/etc/letsencrypt/live/example.org/fullchain.pem"
key_pem = "/etc/letsencrypt/live/example.org/privkey.pem"
~~~

### Reading the files

The directories under /etc/letsencrypt are readable only by root on most
systems, so a server that does not run as root cannot read them. Either run
webserver with permission to read them, or copy the files to a directory the
service's user can read each time certbot renews, with a deploy hook (check
certbot's documentation for where hooks go on your system):

~~~bash
#!/bin/sh
# certbot sets RENEWED_LINEAGE to the live directory of the renewed certificate
install -o webserver -m 600 "$RENEWED_LINEAGE/privkey.pem"   /etc/webserver/privkey.pem
install -o webserver -m 600 "$RENEWED_LINEAGE/fullchain.pem" /etc/webserver/fullchain.pem
~~~

and name /etc/webserver/ in cert_pem and key_pem. webserver picks the new
pair up when it is complete; it does not need to be restarted.

### Getting a certificate with webserver running

certbot --webroot puts a token file in /.well-known/acme-challenge/ under the
document root, and Let's Encrypt fetches it over http on port 80. webserver
serves it: a file directly in /.well-known/acme-challenge/ at the top of the
site, named with letters, digits, - and _ only. Nothing else in .well-known is
served, and the directory is not listed. The service has to answer on port 80
for the validation.

~~~bash
certbot certonly --webroot -w /www/htdocs -d example.org
~~~

certbot's own documentation says how to test a renewal without making one.

## Not provided

webserver does not get certificates itself. It redirects http to https only
when redirect_to_https is set in [http] (see HTTP AND HTTPS).

# SEE ALSO

webserver(1)
