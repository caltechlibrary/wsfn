% webaccess-exit_status(1) webaccess user manual | version 0.1.3 7995cb6
% R. S. Doiel
% 2026-12-03

# NAME

webaccess-exit_status - The exit codes are the workspace's (sysexits based) command line tool codes.

# SYNOPSIS

webaccess -help exit_status

# DESCRIPTION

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

# SEE ALSO

webaccess(1)
