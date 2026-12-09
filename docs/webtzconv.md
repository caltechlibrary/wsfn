% webtzconv, a time zone conversion web service
% R. S. Doiel
% 2026-12-09

# NAME

webtzconv - A time zone conversion web service, an example of a service built with wsfn and of a service webserver can sit in front of

# SYNOPSIS

webtzconv [URL]

# DESCRIPTION

`webtzconv` converts a time from one time zone to others, and answers as Markdown,
HTML or JSON. It has two jobs besides converting time zones.

1. It is the **worked example of a service built with wsfn**. The program is one
   file of command line handling, one of content negotiation and one of handlers,
   on the same server that `webserver` is: logging, error pages, response headers
   and a clean shutdown come from wsfn.
2. It is a **real service for `webserver` to proxy to**. It is strict about the
   `Host` header and builds links from the forwarded headers, which is what the
   reverse proxy's `host`, `strip_prefix` and `match` options are for. The end to
   end tests that prove those options start `webtzconv` behind a real wsfn proxy.

It uses only the Go standard library and wsfn. The time zone database is built
into the program (`time/tzdata`), so it needs no files and writes none, and it
works on Windows. The manual page is [webtzconv(1)](webtzconv.1.md), with the
topics [api](webtzconv-api.1.md), [content negotiation](webtzconv-content_negotiation.1.md),
[behind a proxy](webtzconv-behind_a_proxy.1.md) and [exit status](webtzconv-exit_status.1.md).

# QUICK START

```bash
webtzconv &
curl "http://localhost:8001/convert?time=2026-12-09T09:00:00&from=America/Los_Angeles&to=Europe/London,Asia/Tokyo"
```

```markdown
# Time conversion

| Role | Zone | Time | Offset | Abbreviation |
|---|---|---|---|---|
| from | `America/Los_Angeles` | `2026-12-09T09:00:00-08:00` | `-08:00` | `PST` |
| to | `Europe/London` | `2026-12-09T17:00:00Z` | `+00:00` | `GMT` |
| to | `Asia/Tokyo` | `2026-12-10T02:00:00+09:00` | `+09:00` | `JST` |
```

With no URL it listens on `http://localhost:8001`, not `webserver`'s port 8000, so
both run at once. `webtzconv http://localhost:9090` listens elsewhere. The URL is
http only and has no path; for https put `webtzconv` behind `webserver`.

# THE FEATURES

## The conversion

`/convert?time=TIME&from=ZONE&to=ZONE[,ZONE...]`

- `to` is one or more IANA zone names, in the order the answer lists them.
- `from` is the zone `time` is in; the default is `UTC`.
- `time` is RFC 3339 with an offset or `Z`, which names one instant, or a local
  time in `from` (`2026-12-09T09:00:00`). Leave it out for now. A time with an
  offset and a `from` is refused, because which one wins would be a guess.
- A local time that does not exist (the clocks skip it when daylight saving
  begins) or that happens twice (they repeat it when it ends) is a 400 that says
  to give an offset. A service that converts times should never guess.

## Content negotiation

Every answer is Markdown, HTML or JSON. The `Accept` header chooses, as RFC 9110
says: the most specific matching range gives a type its q value, the highest q
wins, `q=0` excludes, and a tie goes to the service's order (Markdown, HTML,
JSON). So `curl`, which sends `*/*`, gets Markdown, a browser gets HTML, and
`Accept: application/json` gets JSON. A client that accepts none of them gets a
406. A suffix, `/convert.json`, `/convert.html` or `/convert.md`, chooses by
itself. A negotiated answer has `Vary: Accept` and `Link: rel="alternate"`
headers to the other forms, with relative URLs so they stay right under any prefix.
Errors are sent in the type the client asked for.

## The Host check

The service answers only the host and port it listens on (on loopback, also
`localhost`, `127.0.0.1` and `[::1]`). Any other `Host` is 421 Misdirected
Request. That is a real protection for a service on a laptop, against a web page
that DNS rebinding has pointed at it, and it is why a reverse proxy must send the
service's own host (below).

## The index page and the base URL

`/` describes the service and shows its **base URL**: the scheme and host the
client used. Through a proxy that sets `X-Forwarded-Proto` and `X-Forwarded-Host`
those win, but only when they are well formed (a host name or address with an
optional port; `http` or `https`); the first value of a comma separated list is
used; anything else falls back to `Host`. It shows how a backend sees the client
through a proxy, and it is the observable the header tests use. A service that
trusts these headers must not be reachable except through the proxy, because
anyone who can reach it directly can set them.

# HOW IT IS BUILT WITH WSFN

The whole service is a wsfn `WebService` with no files to serve and one handler
mounted at the root (`cmd/webtzconv/webtzconv.go`):

```go
ws := &wsfn.WebService{
    NoStatic: true, // serve no files
    Http:     &wsfn.Service{Scheme: "http", Host: host, Port: port},
    Mounts: map[string]wsfn.Mount{
        "/": {Handler: newHandler(net.JoinHostPort(host, port))},
    },
}
err := ws.Run() // blocks; nil after ws.Shutdown(ctx)
```

- `NoStatic` keeps an empty document root from publishing the working directory.
- `Mounts` is wsfn's way for a program to give the server its own handler; the
  handler gets the request as the client sent it, and wsfn's access control,
  response headers and request log apply to it. A mount sends no CORS headers
  unless it is given a policy, so the service is closed to other origins.
- `Run` returns when the service stops. `run` in `webtzconv.go` starts a goroutine
  that calls `Shutdown` on SIGINT or SIGTERM, which stops listening and lets the
  requests being answered finish.
- `newHandler` in `handler.go` is a plain `http.Handler`, so it is tested with
  `httptest` and no network. `negotiate` in `negotiate.go` is a pure function.
- Exit codes are wsfn's: `wsfn.UsageError` for a bad command line (2), and a port
  already in use is 75, both from `wsfn.ExitCode`. `-help`, `help TOPIC`,
  `-version` and `-license`, and the `help`, `version` and `license` verbs, work
  as they do in `webserver`; the manual is written once, in `helptext_webtzconv.go`,
  and the manual page, the topic pages and `-help` are all cut from it.

# BEHIND WEBSERVER

Start `webtzconv`, then add routes to `webserver`'s configuration. The requests
below use the default addresses: `webserver` on 8000 and `webtzconv` on 8001.

## Under a path of the site

```toml
htdocs = "./public"

[http]
port = "8000"

[reverse_proxy."/tz/"]
url = "http://localhost:8001"
host = "backend"
```

`/tz/convert.json?...` reaches the service as `/convert.json?...`: the prefix is
removed, which is the default. `/tz/` alone is the service's index page. The links
the service sends (`convert.json?...`) are relative, so they point at `/tz/` again.
The base URL shown on the index page is the host the client used, without `/tz/`;
a service cannot know a prefix that was removed before it saw the request.

## At the root of the site, beside the static files

```toml
htdocs = "./public"

[http]
port = "8000"

[reverse_proxy."/convert"]
url = "http://localhost:8001"
host = "backend"
strip_prefix = false
match = "exact"
suffixes = [".html", ".json", ".md"]
```

Only `/convert`, `/convert.html`, `/convert.json` and `/convert.md` are forwarded,
and as they are. Every other path, including `/`, is answered by `webserver`, and
the service's other paths cannot be reached through it. This is what the exact
route is for.

If you also proxy `/` itself (an exact route `"/"` shows the service's index page
at the site's root), remember that the file server redirects `/index.html` to `/`,
so the site's own home page is no longer served. Leave `/` to the static site and
use `/tz/` for the service's index.

## Why host = "backend"

Without it, `webserver` sends the client's own `Host`, `localhost:8000` or your
site's name, as Apache's `ProxyPreserveHost On` does, and `webtzconv` refuses it
with 421. With it, `webserver` sends `localhost:8001`, and sets
`X-Forwarded-For`, `X-Forwarded-Host` and `X-Forwarded-Proto` itself, discarding
any copies a client sent. The service then shows the client's real host in its base
URL, and a client who sends `X-Forwarded-Host: evil.example` is ignored. nginx and
Apache default to sending the service's own host; `webserver` keeps the client's so
a site that works today is not changed by an upgrade. The REVERSE PROXY topic
([webserver-reverse_proxy(1)](webserver-reverse_proxy.1.md)) has the comparison.

# HOW IT IS TESTED

`cmd/webtzconv/webtzconv_test.go` tests the handler and the command line without a
network: 25 `Accept` headers, winter and summer conversions across zones, the
local times that do not exist or are ambiguous, zone names that are paths, the
Host check, the base URL, every error status, and the command line's exit codes.

`cmd/webtzconv/webtzconv_proxy_test.go` starts the real service and a real wsfn
reverse proxy in front of it, on free ports, and checks what a client sees:

- the default `host` option is refused by the service with 421;
- `host = "backend"` works under `/tz/` and under `/api/v1/tz/`, with the prefix
  removed;
- `strip_prefix = false` sends `/tz/convert.json` to the service unchanged, and
  the service answers 404, which shows the path was not touched;
- exact routes at the root forward only the listed paths, and the static files
  and unlisted paths stay the front end's;
- `Accept`, `Vary` and `Link` pass through the proxy;
- the base URL shows the client's host, and a client's own `X-Forwarded-*` headers
  never reach the service.

These are the proofs of the reverse proxy options that stub backends cannot give.

# LIMITS

- There is no list of zone names: Go cannot list its time zone database and a
  hand kept list would go stale. Names are IANA names and case sensitive; `Local`
  is refused, so the server's own zone is never revealed.
- It converts instants and wall clock times. It does not parse free text such as
  "tomorrow at noon", and it does not do ranges or recurring events.
- It is http only, has no access control of its own, and logs to standard error.
  Put it behind `webserver` for https and for a login (see `webserver help
  authentication`); the proxy's `remote_user_header` tells it who logged in, though
  it does not use that.

# SEE ALSO

[webtzconv(1)](webtzconv.1.md), [webserver reverse proxy](webserver-reverse_proxy.1.md),
[static website with an API](static-with-api.md), [embedding wsfn in a Go program](embedding.md)
