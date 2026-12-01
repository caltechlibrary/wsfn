% webserver-content_types(1) webserver user manual | version 0.1.1 5692403
% R. S. Doiel
% 2026-12-01

# NAME

webserver-content_types - The type a file is sent with comes from its extension. [content_types] sets it for the extensions...

# SYNOPSIS

webserver -help content_types

# DESCRIPTION

The type a file is sent with comes from its extension. [content_types] sets it
for the extensions you name, and wins over the built-in ones.

~~~toml
[content_types]
".wasm" = "application/wasm"
"toml" = "text/plain; charset=utf-8"
".tar.gz" = "application/gzip"
~~~

## Rules

The extension is matched without regard to case and may be written with or
without its dot (XML, xml and .xml are one; naming one extension twice is an
error). When more than one matches, the longest wins, so .tar.gz beats .gz. The
type is type/subtype, with parameters if you want them (text/plain;
charset=utf-8), and ASCII, because it goes in an HTTP header. A type that
cannot be sent is exit 78 when the configuration loads.

# SEE ALSO

webserver(1)
