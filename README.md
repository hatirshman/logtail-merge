# logtail-merge

Merge timestamped lines from several log files into one ordered stream. Standard library only, so a plain Go toolchain builds it without downloading modules.

    go run . /var/log/a.log /var/log/b.log --follow

Lines must start with an RFC 3339 stamp or a `YYYY-MM-DD HH:MM:SS` prefix; anything else is counted as skipped. Follow mode starts at the end of each file unless `--from-start` is set. Pass `--status-addr 127.0.0.1:8077` to serve `/healthz` and `/stats` while the tailer runs.

Tests: `go test ./...`

Source: https://github.com/hatirshman/logtail-merge
