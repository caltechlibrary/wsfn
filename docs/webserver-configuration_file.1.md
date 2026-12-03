% webserver-configuration_file(1) webserver user manual | version 0.1.2 abe831e
% R. S. Doiel
% 2026-12-02

# NAME

webserver-configuration_file - webserver is configured with a TOML or JSON file. start loads webserver.toml or webserver.json...

# SYNOPSIS

webserver -help configuration_file

# DESCRIPTION

webserver is configured with a TOML or JSON file. start loads webserver.toml
or webserver.json from the current directory when it finds one, or the file
named on the command line. init writes a commented template of every setting.

~~~toml
htdocs = "./public"

[http]
host = "localhost"
port = "8000"

[cors]
origins = [ "https://app.example.org" ]

[redirects]
"/old/" = "/new/"

[content_types]
".wasm" = "application/wasm"

[reverse_proxy]
"/api/" = "http://localhost:9000/"
~~~

## Settings

htdocs
: the document root, a directory. A relative path is relative to the current
  directory. The default is the current directory.

no_static
: true serves no files at all; see the STATIC WEBSITE topic

access_file
: the access control file; see the AUTHENTICATION topic

redirects_csv
: a CSV file of redirects; see the REDIRECTS topic

[http] and [https]
: the addresses to listen on; see the HTTP AND HTTPS and TLS AND CERTBOT topics

[cors]
: which origins may read what is served; see the CORS topic

[cors_routes]
: a CORS policy, or none, for a path; see the CORS topic

[redirects]
: paths to redirect; see the REDIRECTS topic

[content_types]
: the content type for a file extension; see the CONTENT TYPES topic

[response_headers]
: headers added to every response under a path; see the RESPONSE HEADERS topic

[reverse_proxy]
: paths forwarded to other services; see the REVERSE PROXY topic

remote_user_header
: the header that proxied services get the logged in user in; see the REVERSE
  PROXY topic

## Mistakes

A setting that cannot work is refused when the file is loaded: exit 78, with a
message that names the file and the setting. So is a name webserver does not
know, in a configuration file and in an access file: exit 78, naming every such
key by its full path (access.route_user), so a misspelt setting never goes
unnoticed. (A JSON file names only the first.) Compare the file with the
template that init writes.

# SEE ALSO

webserver(1)
