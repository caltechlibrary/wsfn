% webtzconv-api(1) webtzconv user manual | version 0.1.4 1119972
% R. S. Doiel
% 2026-12-09

# NAME

webtzconv-api - The service answers three kinds of request, all with GET (and HEAD). ## /convert...

# SYNOPSIS

webtzconv -help api

# DESCRIPTION

The service answers three kinds of request, all with GET (and HEAD).

## /convert

/convert?time=TIME&from=ZONE&to=ZONE[,ZONE...]

to
: one or more zone names, separated by commas, in the order the answer should
  list them. Required.

from
: the zone TIME is in, an IANA name such as America/Los_Angeles. The default is
  UTC.

time
: the time to convert. Either RFC 3339 with an offset or Z
  (2026-12-09T09:00:00-08:00, 2026-12-09T17:00:00Z), which names one instant, or
  a local time in from (2026-12-09T09:00:00, 2026-12-09T09:00 or
  "2026-12-09 09:00:00"). Leave it out for now. In a query a plus sign is a
  space: write the offset +01:00 as %2B01:00. A time with an offset and a from
  is refused, because which of them wins would be a guess.

A local time that does not exist (the clocks skip it when daylight saving
begins) or that happens twice (the clocks repeat it when it ends) is refused
with 400, and the message says to give an offset. The answer lists the time in
from first, then in each of the to zones, with the zone name, the time as RFC 3339,
the offset and the zone's abbreviation. In JSON:

~~~
{"from":{"zone":"America/Los_Angeles","time":"2026-12-09T09:00:00-08:00","offset":"-08:00","abbreviation":"PST"},
 "to":[{"zone":"Europe/London","time":"2026-12-09T17:00:00Z","offset":"+00:00","abbreviation":"GMT"}]}
~~~

## /convert.json, /convert.html, /convert.md

The same answer in one representation, whatever Accept says.

## /

A short page about the service with its base URL (see CONTENT NEGOTIATION for
the representations). The base URL is the scheme and host the client used. When
the request came through a proxy that sets X-Forwarded-Proto and X-Forwarded-Host
they win, if they are well formed; otherwise it is the Host header. Anyone who
can reach the service directly can set those headers, so a service that is used
this way should not be reachable except through the proxy.

## Names, errors and the Host check

Zones are IANA names (America/Los_Angeles, Europe/London, Asia/Tokyo, UTC), and
the names are case sensitive. The name Local is refused. A wrong or missing
parameter is 400, an unknown path 404 (/convert/ is not /convert), a method
other than GET and HEAD 405 with an Allow header, and a client that accepts none
of the representations 406.

The service answers only the Host it listens on: with the default that is
localhost:8001, 127.0.0.1:8001 and [::1]:8001. Any other Host is 421 Misdirected
Request, which protects a service on a laptop from a web page that has been
pointed at it by DNS rebinding. A reverse proxy that sends the client's own Host
therefore gets 421; use webserver's host = "backend" (see BEHIND A PROXY).

# SEE ALSO

webtzconv(1)
