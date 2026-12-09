% webserver-http_status(1) webserver user manual | version 0.1.4 74a1e1a
% R. S. Doiel
% 2026-12-09

# NAME

webserver-http_status - The service answers with the precise status for each situation (workspace convention for web...

# SYNOPSIS

webserver -help http_status

# DESCRIPTION

The service answers with the precise status for each situation (workspace
convention for web services).

200
: a file, or a Markdown page chosen by the Accept header

204
: an OPTIONS request; the Allow header lists GET, HEAD and OPTIONS

301
: a directory requested without its trailing slash, or a configured redirect
  (the default status of one)

302, 307, 308
: a configured redirect given that status (see REDIRECTS); 308 is also what
  the http service answers when redirect_to_https is set

304, 416
: a conditional or range request answered by the file server

400
: with redirect_to_https and an https host of 0.0.0.0 or ::, a request whose
  Host header is not a plain host name or address

401
: a protected route without a valid login. The WWW-Authenticate header names
  the scheme and the response is never cached, whatever Cache-Control the
  configuration sets.

403
: a dot path such as .git/ or .htaccess. This is refused whoever asks;
  toc.opml and bonbon.json in a .well-known directory (the site's, or any
  folder's own) and the ACME challenge files are the only exceptions.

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

# SEE ALSO

webserver(1)
