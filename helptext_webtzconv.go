// helptext_webtzconv.go - the manual of webtzconv. Like the other programs'
// (helptext.go) it is one manual, in Pandoc-compatible Markdown, and the help
// topics and the docs/ pages are cut from it.
//
// Copyright (c) 2026, Caltech
// All rights not granted herein are expressly reserved by Caltech
//
// Redistribution and use in source and binary forms, with or without modification, are permitted provided that the following conditions are met:
//
// 1. Redistributions of source code must retain the above copyright notice, this list of conditions and the following disclaimer.
//
// 2. Redistributions in binary form must reproduce the above copyright notice, this list of conditions and the following disclaimer in the documentation and/or other materials provided with the distribution.
//
// 3. Neither the name of the copyright holder nor the names of its contributors may be used to endorse or promote products derived from this software without specific prior written permission.
//
// THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
package wsfn

// WebtzconvHelpSections are the sections of the webtzconv manual that are help
// topics, in manual order, after the verbs (see ParseHelpTopics).
var WebtzconvHelpSections = []string{"API", "CONTENT NEGOTIATION", "BEHIND A PROXY", "EXIT STATUS"}

// WebtzconvMainHelp is the manual of the webtzconv command.
const WebtzconvMainHelp = `% {app_name}(1) {app_name} user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

{app_name} - A time zone conversion web service

# SYNOPSIS

{app_name} [OPTIONS]

{app_name} [OPTIONS] URL

{app_name} VERB

# DESCRIPTION

{app_name} converts a time from one time zone to others. It is a small web
service built with the wsfn Go package, on the same server that webserver is,
and it is also a service that webserver can sit in front of (see BEHIND A
PROXY). It uses only the Go standard library and
carries its own copy of the time zone database, so it needs no files and writes
none. It logs requests on standard error.

With no URL it listens on http://localhost:8001. Give a URL to listen somewhere
else, for example http://localhost:9090 or http://tz.example.org:8001. The URL
is http only (put {app_name} behind webserver for https) and has no path; a host
with no port means port 80.

~~~
curl "http://localhost:8001/convert?time=2026-12-09T09:00:00&from=America/Los_Angeles&to=Europe/London,Asia/Tokyo"
~~~

This manual is divided into topics. "{app_name} -help topics" lists them and
"{app_name} -help TOPIC" prints one: each verb is a topic, and so is each
section from API on.

# OPTIONS

-help [TOPIC]
: display this manual, or one topic of it; -help topics lists the topics

-license
: display license

-version
: display version

# VERBS

help [TOPIC]
: display this manual, or help for TOPIC; help topics lists the topics

version
: display version, the same as -version

license
: display license, the same as -license

# EXAMPLES

Run the service on the default address:

~~~
{app_name}
~~~

Run it on another port, then ask for the time in three zones as JSON:

~~~
{app_name} http://localhost:9090 &
curl -H "Accept: application/json" \
  "http://localhost:9090/convert?to=Europe/London,Asia/Tokyo,America/New_York"
~~~

# API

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

# CONTENT NEGOTIATION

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

# BEHIND A PROXY

webserver can put {app_name} at a path of a site, or at the root beside static
files. Start {app_name} and add the routes to webserver's configuration:

~~~toml
htdocs = "./public"

[http]
port = "8000"

[reverse_proxy."/tz/"]
url = "http://localhost:8001"
host = "backend"

[reverse_proxy."/convert"]
url = "http://localhost:8001"
host = "backend"
strip_prefix = false
match = "exact"
suffixes = [".html", ".json", ".md"]
~~~

The first route puts the service under /tz/: /tz/convert.json reaches it as
/convert.json, because the prefix is removed. The second puts it at the site's
root: only /convert and its three suffixed forms are forwarded, as they are, and
every other path, including /, is still the static site's.

host = "backend" is needed in both. By default webserver sends the client's own
Host header, as Apache's ProxyPreserveHost On does, and {app_name} refuses any
Host but its own with 421. With host = "backend" webserver sends the service's
host and port and sets X-Forwarded-For, X-Forwarded-Host and X-Forwarded-Proto
itself, throwing away copies a client sent, so the service's base URL shows the
address the client used and a client cannot choose it. See the REVERSE PROXY topic
of webserver(1).

# EXIT STATUS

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
`
