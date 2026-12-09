% webtzconv-content_negotiation(1) webtzconv user manual | version 0.1.3 0789dd0
% R. S. Doiel
% 2026-12-03

# NAME

webtzconv-content_negotiation - Every answer can be Markdown (text/markdown), HTML (text/html) or JSON (application/json).

# SYNOPSIS

webtzconv -help content_negotiation

# DESCRIPTION

Every answer can be Markdown (text/markdown), HTML (text/html) or JSON
(application/json). The Accept header chooses, as RFC 9110 says: each type has
the q value of the most specific range that matches it (text/markdown, then
text/*, then */*), the highest q wins, and q=0 excludes a type. When two are
equal, the service's order decides: Markdown, then HTML, then JSON. That also
makes Markdown the answer to a request with no Accept header and to */*, as curl
sends, which reads well in a terminal. A browser's Accept names text/html first
and gets HTML.

An Accept that matches none of the three is 406, with a JSON body. Errors are
sent in the representation the client asked for, JSON when it asked for none we
have. A suffix (/convert.json) chooses the representation by itself and Accept
is ignored.

A negotiated answer carries Vary: Accept, so a cache keeps the three apart, and
a Link header with rel="alternate" for each representation. The links are
relative (convert.json?time=...), so they stay right under any prefix a proxy
adds.

# SEE ALSO

webtzconv(1)
