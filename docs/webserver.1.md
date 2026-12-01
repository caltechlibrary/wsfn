% webserver(1) webserver user manual | version 0.1.0 c734ad4
% R. S. Doiel
% 2026-01-05

# NAME

webserver - A nimble web server

# SYNOPSIS

webserver [OPTIONS]

webserver VERB [PARAMETERS]

webserver start [CONFIG_FILE] [DOCROOT] [URL]

# DESCRIPTION

A nimble web server for developing and testing static websites.

webserver serves a directory of files over HTTP or HTTPS using Go's standard
HTTP library (HTTP/2 over HTTPS). It also

- refuses to serve dot files such as .git and .htaccess
- serves Markdown pages to Markdown Web browsers (help topic markdown-web)
- applies a CORS policy (cors)
- protects routes with Basic authentication (auth)
- serves HTTPS (tls)
- forwards routes to other services (reverse-proxy)

It is configured with a TOML or JSON file (config-file). With no
configuration it serves the current directory at http://localhost:8000.

# OPTIONS

-help [TOPIC]
: display help (this message) or help for TOPIC

-license
: display license

-version
: display version

-o FILE
: write output to FILE

# VERBS

help [TOPIC]
: display help (this message) or help for TOPIC

init CONFIG_FILE
: creates a configuration file. Give it a name ending in .toml or .json.
  start loads webserver.toml or webserver.json from the current directory
  when it finds one.

start [CONFIG_FILE] [DOCROOT] [URL]
: starts the web server. An argument ending in .toml or .json is a
  configuration file, one containing :// is a URL (http or https), and
  anything else is the document root. With no arguments it serves the
  current directory at http://localhost:8000.

htdocs CONFIG_FILE DOCROOT
: sets the document root in configuration

url CONFIG_FILE URL
: sets the URL to listen on

cert_pem CONFIG_FILE PATH
: sets TLS certificate file path

key_pem CONFIG_FILE PATH
: sets TLS key file path

access CONFIG_FILE FILE
: sets the access control file, written by the webaccess command (see the
  auth topic)

# EXAMPLES

Serve the current directory at http://localhost:8000:

~~~
webserver start
~~~

Serve a directory:

~~~
webserver start /www/htdocs
~~~

Serve a directory on another port:

~~~
webserver start /www/htdocs http://localhost:8080
~~~

Use a configuration file:

~~~
webserver start /etc/webserver.toml
~~~

Create a configuration file, set its document root and address, then start
(with no file named, start loads webserver.toml from the current directory):

~~~
webserver init webserver.toml
webserver htdocs webserver.toml ./public
webserver url webserver.toml http://localhost:8080
webserver start
~~~

# EXIT STATUS

The exit codes are the workspace's (sysexits based) command line tool codes.
A script can tell what went wrong from the number alone.

0
: success; also what -help, -version and -license return

2
: usage: no action, an unknown action, option or help topic, the wrong number
  of parameters, or a URL that does not parse or is not http or https

66
: no input: a configuration file, certificate, key or access file you named
  does not exist, or the document root is missing or is not a directory

69
: unavailable: the address could not be listened on for a reason other than
  being in use (for example, it is not an address of this machine)

70
: internal: a bug, or an error nothing classified

73
: cannot create: init found the file already exists, or a configuration file
  or the file given to -o cannot be written

74
: i/o: a read or write failed part way

75
: try again later: the port is already in use

77
: no permission: the operating system refused access to a file

78
: configuration: a configuration file is present but wrong, https is set
  without both cert_pem and key_pem, or the certificate and key are not a
  valid pair

# HTTP STATUS

The service answers with the precise status for each situation (workspace
convention for web services).

200
: a file, or a Markdown page chosen by the Accept header

204
: an OPTIONS request; the Allow header lists GET, HEAD and OPTIONS

301
: a directory requested without its trailing slash, or a configured redirect

304, 416
: a conditional or range request answered by the file server

401
: a protected route without a valid login. The WWW-Authenticate header names
  the scheme and the response is never cached.

403
: a dot path such as .git/ or .htaccess. This is refused whoever asks;
  toc.opml and bonbon.json in a .well-known directory (the site's, or any
  folder's own) are the only exceptions.

404
: no such file

405
: any method but GET, HEAD or OPTIONS on a static path; the Allow header lists
  the methods that work

500
: a bug; the detail goes to the log, not the response

502, 503, 504
: a reverse proxy route whose backend answered with something that is not
  HTTP (502), cannot be reached (503) or timed out (504). Any other status a
  backend sends is passed through unchanged.

An error the service makes itself is a plain page for a browser. A client that
asks for JSON (an Accept header naming application/json and not text/html)
gets {"error": {"status": 403, "outcome": "forbidden", "message":
"Forbidden"}} with the same status. A 404 from the file server is always
plain text.

# TOPICS

Available help topics:

config-file        Configuration file format and options
reverse-proxy      Forward requests to backend services
static-website     Serving static websites
static-with-api    Example: Static site with dynamic API backend
tls                HTTPS/TLS configuration
auth               Authentication setup
cors               Cross-Origin Resource Sharing
redirects          URL redirection rules
markdown-web       Serving Markdown pages to Markdown Web browsers

Use 'webserver help TOPIC' or 'webserver -help TOPIC' for more information.

