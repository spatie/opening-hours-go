---
title: Installation and setup
weight: 2
---

Requires Go 1.27 or newer.

```sh
go get github.com/spatie/opening-hours-go@v0.1.0
```

Import the package as `openinghours`:

```go
import openinghours "github.com/spatie/opening-hours-go"
```

There are no runtime dependencies, external binaries or prerequisite Spatie packages.

IANA timezone names use the host's timezone database. On minimal systems without one, import `_ "time/tzdata"` in your application to embed Go's database. `time.FixedZone` provides a fixed numeric offset without daylight-saving rules.
