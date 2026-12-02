% webaccess-test(1) webaccess user manual | version 0.1.2 d103683
% R. S. Doiel
% 2026-12-02

# NAME

webaccess-test - asks for a password on the terminal and says OK if it is that user's.

# SYNOPSIS

webaccess test CONFIG_FILE USERNAME

# DESCRIPTION

asks for a password on the terminal and says OK if it is that user's. It
  exits 1 if it is not. If the login works but the user's hash was made with
  older settings than a new password gets, it also says so on standard error.

# SEE ALSO

webaccess(1)
