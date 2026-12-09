% webtzconv-exit_status(1) webtzconv user manual | version 0.1.4 74a1e1a
% R. S. Doiel
% 2026-12-09

# NAME

webtzconv-exit_status - The exit codes are the workspace's (sysexits based) command line tool codes.

# SYNOPSIS

webtzconv -help exit_status

# DESCRIPTION

The exit codes are the workspace's (sysexits based) command line tool codes.

0
: success; also what -help, -version and -license return

2
: usage: an unknown option, word or help topic, more than one URL, an https URL,
  or a URL with a path or a port that is not a number from 0 to 65535

69
: unavailable: the address could not be listened on for a reason other than
  being in use (for example, it is not an address of this machine)

70
: internal: a bug, or an error nothing classified

75
: try again later: the port is already in use

77
: no permission: the operating system refused to let the service listen (a port
  below 1024, for example)

# SEE ALSO

webtzconv(1)
