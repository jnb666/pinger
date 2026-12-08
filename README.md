# pinger

A simple ping server + SDL3 client to monitor network health.

![screenshot](screenshot.png "Screenshot")

## Usage

`pingerd` pings a remote host (Cloudflare 1.1.1.1 by default) once a minute, saves the stats to `~/.config/pinger/stats.db`
and serves them over HTTP. `pingmon` fetches the stats from that web service and graphs latency and packet loss for the
last 24 hours - use the left / right cursor keys to page back through history.

Both default to host `pingmon` port `9876` - add an entry for `pingmon` in `/etc/hosts` pointing at the server, or use the
`-host` and `-port` flags. Run `pingerd -host ""` to listen on all interfaces.

The web service has a single endpoint which returns a JSON array of stats records:

    GET /stats?start=2026-12-07T00:00:00Z&end=2026-12-08T00:00:00Z
