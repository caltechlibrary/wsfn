% webserver-exit_status(1) webserver user manual | version 0.1.1 9058d90
% R. S. Doiel
% 2026-12-01

# NAME

webserver-exit_status - The exit codes are the workspace's (sysexits based) command line tool codes.

# SYNOPSIS

webserver -help exit_status

# DESCRIPTION

The exit codes are the workspace's (sysexits based) command line tool codes.
A script can tell what went wrong from the number alone.

0
: success; also what -help, -version and -license return

2
: usage: no action, an unknown action, option or help topic, the wrong number
  of parameters, or a URL that does not parse or is not http or https

66
: no input: a configuration, certificate, key, access or redirects file you
  named does not exist, or the document root is missing or is not a directory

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
: configuration: a configuration file is present but wrong, or names a CORS
  policy, redirect, content type, host, port or realm that cannot work, or an
  access file in the old format or with a retired encryption; https is set
  without both cert_pem and key_pem, or the certificate and key are not a
  valid pair

# SEE ALSO

webserver(1)
