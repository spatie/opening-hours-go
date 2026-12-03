# A helper to query and format a set of opening hours

[![Latest version](https://img.shields.io/github/v/release/spatie/opening-hours-go?style=flat-square)](https://github.com/spatie/opening-hours-go/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/spatie/opening-hours-go/ci.yml?branch=main&style=flat-square)](https://github.com/spatie/opening-hours-go/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/spatie/opening-hours-go.svg)](https://pkg.go.dev/github.com/spatie/opening-hours-go)

With `opening-hours-go` you create a schedule that describes a business' opening hours, which you can query for open or closed on days or specific dates, or use to present the times per day.

A set of opening hours contains a regular schedule, a list of exceptions and optional date filters. The package uses the Go standard library and has no runtime dependencies.

## Support us

[<img src="https://spatie.be/github-ad-image/opening-hours-go.jpg" alt="Support Spatie's open source work" width="419px" />](https://spatie.be/github-ad-click/opening-hours-go)

We invest a lot of resources into creating [best in class open source packages](https://spatie.be/open-source). You can support us by [buying one of our paid products](https://spatie.be/open-source/support-us).

We highly appreciate you sending us a postcard from your hometown, mentioning which of our package(s) you are using. You'll find our address on [our contact page](https://spatie.be/about-us). We publish all received postcards on [our virtual postcard wall](https://spatie.be/open-source/postcards).

## Installation

Requires Go 1.27 or newer.

```sh
go get github.com/spatie/opening-hours-go@v0.1.0
```

## Usage

```go
import (
	"fmt"
	"time"

	openinghours "github.com/spatie/opening-hours-go"
)

func showHours() error {
	hours, err := openinghours.ParseJSON([]byte(`{
    "monday to friday": ["09:00-12:00", "13:00-18:00"],
    "saturday": ["09:00-12:00"],
    "exceptions": {
        "2016-12-25": [],
        "01-01": []
    }
}`))
	if err != nil {
		return err
	}

	fmt.Println(hours.IsOpenAt(time.Date(2016, 9, 26, 10, 0, 0, 0, time.UTC))) // true
	open, err := hours.IsOpenOn("sunday")
	if err != nil {
		return err
	}
	fmt.Println(open) // false
	return nil
}
```

Use `New(Config)` for typed definitions, custom date filters, arbitrary metadata and an injected clock. Overnight ranges, recurring exceptions, timezone conversion, next and previous boundaries, open and closed durations, and schema.org structured data are supported.

See the [documentation](https://spatie.be/docs/opening-hours-go/v1/introduction) or read the [repository docs](docs/introduction.md).

## Testing

```sh
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
go test -race ./...
```

## Changelog

Please see [CHANGELOG](CHANGELOG.md) for more information on what has changed recently.

## Contributing

Please see [CONTRIBUTING](CONTRIBUTING.md) for details. Coding agents should read [AGENTS.md](AGENTS.md) and load the relevant skills in `.agents/skills/`.

## Security Vulnerabilities

Please review [our security policy](SECURITY.md) on how to report security vulnerabilities.

## Credits

- [Sebastian De Deyne](https://github.com/sebastiandedeyne)
- [Kyle Katarn](https://github.com/kylekatarnls)
- [Freek Van der Herten](https://github.com/freekmurze)
- [All Contributors](https://github.com/spatie/opening-hours-go/graphs/contributors)

## License

The MIT License (MIT). Please see [License File](LICENSE.md) for more information.
