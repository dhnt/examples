---
name: garage-sale
description: Local garage sale checks with stand-in payments.
type: dag
default: e2e
---

## Tasks

### e2e
Run from the garage-sale folder. Uses only local services and fresh test data.
Effects: read, write, exec, net
Band: none

```bash
unset BASHY_FLEET_TOKEN
export GOWORK=off GOPROXY=off BASHY_OFFLINE=1 BASHY_ADAPTER_INPROC=1
export BASHY_HINTS=off BASHY_OTEL_SPOOL=/dev/null
cd e2e
go test -count=1 -v ./...
```
