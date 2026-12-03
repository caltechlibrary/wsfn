% webserver-start(1) webserver user manual | version 0.1.3 0789dd0
% R. S. Doiel
% 2026-12-03

# NAME

webserver-start - starts the web server.

# SYNOPSIS

webserver start [CONFIG_FILE] [DOCROOT] [URL]

# DESCRIPTION

starts the web server. An argument ending in .toml or .json is a
  configuration file, one containing :// is a URL (http or https), and
  anything else is the document root. With no arguments it serves the
  current directory at http://localhost:8000. A URL with no port means the
  port of its scheme, 80 or 443.

# SEE ALSO

webserver(1)
