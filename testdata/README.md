# PHP parity fixtures

`php-parity.json` is copied unchanged from `spatie/opening-hours-rust` at `d9b1e30`, file `tests/fixtures/php-parity.json`. The fixture records the PHP source revision `afc0eecf115fc4e4f93c0ca6113cdd75e84dcbaf` that produced its expected values.

It contains 1,176 date/time cases across seven schedules. Each stores the input instant, open state, resolved daily hours, next opening, next closing, previous opening and previous closing. Null boundaries mean the search reached its maximum horizon.

The schedules cover ordinary hours, exceptions, midnight continuity, overnight overflow, always-open and always-closed schedules, Europe/Brussels DST, and separate America/New_York input and Europe/Oslo output timezones.

The current PHP source and tests were reviewed at `3a11406ff515fbea683035566edf2469cb73c0a8`. Additional Go tests cover customization, validation, merging, metadata, nanosecond precision and structured data. Fixture values are expectations from PHP, not values calculated by the Go implementation.

PHP and Rust sources are MIT licensed by Spatie. See the package's `LICENSE.md`.
