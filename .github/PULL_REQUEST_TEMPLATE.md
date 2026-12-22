## Summary

<!-- Briefly describe what this PR changes and why. -->

## Type of Change

- [ ] Bug fix
- [ ] New feature / enhancement
- [ ] File category / extension update (`default_categories.json`)
- [ ] Cleanup rule update (`resources/rules/`)
- [ ] Documentation / UI polish

## Verification Checklist

- [ ] I ran `gofmt`, `go vet ./...`, and `go test -race ./...` locally
- [ ] Automated tests use only isolated `t.TempDir()` fixtures (no real user filesystem mutations)
- [ ] No external CDNs, telemetry, analytics, paid APIs, or cloud calls were added
- [ ] No unsafe `innerHTML`/`eval`, `rm -rf`, or `sh -c` calls were introduced
- [ ] Backward compatibility preserved for user `categories.json`, config, and SQLite data (if applicable)
- [ ] Added my name to `CONTRIBUTORS.md` (if this is my first contribution)
