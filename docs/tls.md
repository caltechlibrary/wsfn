% webserver TLS/HTTPS Configuration
% R. S. Doiel
% 2026-12-03

# NAME

tls - HTTPS/TLS configuration for secure connections

# SYNOPSIS

~~~toml
[https]
cert_pem = CERTIFICATE_PATH
key_pem = PRIVATE_KEY_PATH
host = HOSTNAME
port = PORT

[http]
redirect_to_https = true
~~~

# DESCRIPTION

HTTPS encrypts what passes between a browser and webserver, using an X.509
certificate and its private key, each in a PEM file. The manual pages for the
topics, `webserver help tls_and_certbot`
([webserver-tls_and_certbot(1)](webserver-tls_and_certbot.1.md)) and
`webserver help http_and_https`
([webserver-http_and_https(1)](webserver-http_and_https.1.md)), are the full
reference.

A host that is not set is `localhost`, and a port that is not set is 8443 for
`[https]` (8000 for `[http]`). To listen on every interface write the address,
`host = "0.0.0.0"`. A port below 1024 may need privileges on your system.

# CHECKED WHEN IT STARTS

The pair is checked when webserver starts. A file that is missing is exit 66.
Files that are not a certificate and its private key, or that are not a pair,
are exit 78. `https` set without both `cert_pem` and `key_pem` is exit 78 too.

# A CERTIFICATE FOR DEVELOPMENT

~~~bash
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes \
  -days 30 -subj "/CN=localhost" \
  -addext "subjectAltName=DNS:localhost,IP:127.0.0.1" \
  -keyout key.pem -out cert.pem

webserver start webserver.toml
~~~

~~~toml
[https]
cert_pem = "cert.pem"
key_pem = "key.pem"
port = "8443"
~~~

Open https://localhost:8443/. A browser will not trust a certificate you made
yourself until you tell it to.

# LET'S ENCRYPT

certbot keeps the current certificate in `/etc/letsencrypt/live/NAME/` as
`fullchain.pem` and `privkey.pem`, links into `/etc/letsencrypt/archive/` that a
renewal repoints. webserver follows the links:

~~~toml
[https]
host = "0.0.0.0"
port = "443"
cert_pem = "/etc/letsencrypt/live/example.org/fullchain.pem"
key_pem = "/etc/letsencrypt/live/example.org/privkey.pem"
~~~

## A renewed certificate needs no restart

webserver checks both files at each handshake and loads them again when either
has changed. A renewal caught half way (the new certificate written and its key
not yet) leaves the certificate in use as it is; the files that could not be
loaded are logged once, and loading is tried again when they change again.

## Reading the files

The directories under `/etc/letsencrypt` are readable only by root on most
systems. Either run webserver with permission to read them, or copy the files to
a directory the service's user can read, each time certbot renews, with a deploy
hook (see certbot's documentation for where hooks go on your system):

~~~bash
#!/bin/sh
# certbot sets RENEWED_LINEAGE to the live directory of the renewed certificate
install -o webserver -m 600 "$RENEWED_LINEAGE/privkey.pem"   /etc/webserver/privkey.pem
install -o webserver -m 600 "$RENEWED_LINEAGE/fullchain.pem" /etc/webserver/fullchain.pem
~~~

Then name `/etc/webserver/` in `cert_pem` and `key_pem`.

## Getting a certificate while webserver runs

`certbot --webroot` puts a token file in `/.well-known/acme-challenge/` under the
document root, and Let's Encrypt fetches it over http on port 80. webserver
serves it: a file directly in that directory at the top of the site, named with
letters, digits, `-` and `_` only. Nothing else in `.well-known` is served and
the directory is not listed. The service must answer on port 80 for the
validation.

~~~bash
certbot certonly --webroot -w /www/htdocs -d example.org
~~~

certbot's own documentation says how to test a renewal without making one
(`certbot renew --dry-run`). webserver does not get certificates itself.

# HTTP AND HTTPS TOGETHER

Set both services and both run:

~~~toml
[http]
port = "80"

[https]
cert_pem = "/etc/certs/cert.pem"
key_pem = "/etc/certs/key.pem"
port = "443"
~~~

# REDIRECT HTTP TO HTTPS

Set `redirect_to_https` in `[http]`:

~~~toml
[http]
host = "0.0.0.0"
port = "80"
redirect_to_https = true

[https]
host = "0.0.0.0"
port = "443"
cert_pem = "/etc/certs/cert.pem"
key_pem = "/etc/certs/key.pem"
~~~

The http service then answers every request with a 308 to the https service,
with the path and query as sent (and without the port when it is 443), so a
POST stays a POST. No login is asked for over http. The address is the https
service's host and port, not the `Host` header; when the host is `0.0.0.0` or
`::` the host of the request is used, if it is a plain host name or address, and
anything else is a 400. The token files of an ACME challenge are not
redirected, so `certbot --webroot` still works on port 80. It needs an
`[https]` service and belongs in `[http]`: either mistake is exit 78. See
`webserver help http_and_https`.

A reverse proxy in front of webserver (nginx, Apache) can do this instead; then
leave `redirect_to_https` off.

# SECURITY

- use HTTPS for every production site
- keep the certificate current (Let's Encrypt certificates last 90 days)
- restrict the key file: `chmod 600 key.pem`
- the cipher suites are Go's defaults

# TESTING

~~~bash
openssl s_client -connect localhost:8443 -servername localhost
curl -I https://localhost:8443/
curl -I http://localhost:80/    # 308 with redirect_to_https set
~~~

# TROUBLESHOOTING

webserver does not start:

- exit 66: `cert_pem` or `key_pem` names a file that is not there
- exit 78: the files are not a certificate and its key, they do not match, or
  `redirect_to_https` is set without an `[https]` service or outside `[http]`

A handshake fails or a browser warns:

- the certificate is expired, or is not valid for the host name
- the certificate chain is incomplete (use `fullchain.pem`, not `cert.pem`)
- the certificate is self-signed and the browser does not trust it

The port is in use:

~~~bash
sudo lsof -i :443
~~~

# SEE ALSO

config-file, reverse-proxy, static-website
