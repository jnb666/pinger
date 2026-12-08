# pinger

## Overview

A simple ping server + SDL3 client to monitor network health for my home network:

- `pingerd/pinger.go` - server program to poll network and update `~/.config/pinger/stats.db` database - checks Cloudflare 1.1.1.1 DNS server by default. Also runs a net/http web service (default `pingmon:9876`, set with `-host` / `-port`) with a `GET /stats?start=<RFC3339>&end=<RFC3339>` endpoint returning a JSON array of stats records
- `pingmon/pingmon.go` - client GUI program to fetch stats from the pingerd web service (`-host` / `-port` flags) and show graph with latency and packet loss for last 24 hours with option to page back to view history using cursor keys
- `gui/gui.go` - SDL3 gui functions used by pingmon main program

## Tech stack

Standard go app tooling. Uses:

- `github.com/prometheus-community/pro-bing` to ping remote address and collect stats for packet loss and round trip time
- `github.com/mattn/go-sqlite3` provides go sqllite drivers
- `github.com/sirupsen/logrus` for logging
- `github.com/Zyko0/go-sdl3/sdl` wraps SDL3 library for window functions
- `github.com/Zyko0/go-sdl3/ttf` for rendering Truetype text

## Build process

Linux - just run go install ./... to build and install

MacOS - Makefile - make generates a pingmon.app bundle to run the pingmon client (a bit hacky but it works)

## TODO

Nothing outstanding.
