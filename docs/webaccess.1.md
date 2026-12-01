% webaccess(1) webaccess user manual | version 0.1.0 c734ad4
% R. S. Doiel
% 2026-01-05

# NAME

webaccess - User access manager for wsfn webserver

# SYNOPSIS

webaccess [OPTIONS]

webaccess VERB CONFIG_FILE [PARAMETER]

# DESCRIPTION

A nimble user access manager for the wsfn webserver.

webaccess is a command line utility for setting up and managing
user authentication and authorization for web services using the wsfn
web server framework.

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

init CONFIG_FILE
: creates an access control configuration file

add CONFIG_FILE USERNAME
: adds a user and prompts for password

update CONFIG_FILE USERNAME
: updates a user's password

remove CONFIG_FILE USERNAME
: removes a user

list CONFIG_FILE
: lists all users

test CONFIG_FILE USERNAME
: test a login for USERNAME (will prompt for password)

routes VERB CONFIG_FILE [ROUTE ...]
: manage routes (update, list, remove)

# EXAMPLES

Create access control file:

~~~
webaccess init access.toml
~~~

Add a user (will prompt for a password), or change a user's password:

~~~
webaccess update access.toml alice
~~~

Remove a user:

~~~
webaccess remove access.toml bob
~~~

List users defined in access.toml.

~~~
webaccess list access.toml 
~~~

Test a login for Jane.Doe (will prompt for password)

~~~
webaccess test access.toml Jane.Doe
~~~

Routes follow a similar pattern of update, list, remove.
(note you can update or remove more than one route at a time)

~~~
webaccess routes update access.toml "/api/" "/private"

webaccess routes list access.toml

webaccess routes remove access.toml "/private/"
~~~

# EXIT STATUS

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
: configuration: the access file is present but wrong, or names an encryption
  this program does not support

# TOPICS

Available help topics:

access-control    Access control concepts and configuration
users             Managing users
encryption        Password encryption options
config            Configuration file format

Use 'webaccess help TOPIC' or 'webaccess -help TOPIC' for more information.

