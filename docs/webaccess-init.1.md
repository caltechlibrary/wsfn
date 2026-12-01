% webaccess-init(1) webaccess user manual | version 0.1.1 5692403
% R. S. Doiel
% 2026-12-01

# NAME

webaccess-init - creates an access file, access.toml if no name is given.

# SYNOPSIS

webaccess init [CONFIG_FILE]

# DESCRIPTION

creates an access file, access.toml if no name is given. It has the Basic
  authentication type, the default encryption (argon2id), no users and no
  routes. Give it a name ending in .toml or .json.

# SEE ALSO

webaccess(1)
