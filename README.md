# Chronicle

**Wikipedia History and Readership Observatory · 1.0.0**

Chronicle is a terminal-oriented Go tool for exploring historical calendar events and public Wikipedia readership analytics. It connects directly to public Wikimedia APIs and uses the Go standard library exclusively.

## Features

- Historical events, selected anniversaries, births, deaths and holidays.
- Calendar-date selection, text search, year-range filters and chronological sorting.
- Daily most-viewed Wikipedia pages with source ranks.
- Individual article pageview time series, totals, means and peak days.
- Explicit tracking of missing analytics dates, distinct from reported zero views.
- Multiple Wikipedia language editions.
- Table, JSON and CSV export.
- Offline replay of saved raw API responses.
- Bounded HTTP requests, descriptive User-Agent, request timeouts and signal-aware cancellation.
- Synthetic fixtures and offline unit tests.

## Build

Requires Go 1.27. No third-party Go modules.

```bash
go version
go build -trimpath -o chronicle .
./chronicle help
```

Fedora users with the desired Go toolchain already installed can build directly.

## Historical exploration

```bash
# Today's historical events (host-local calendar)
./chronicle history

# Events on a specified date
./chronicle history -date 03-11 -limit 30

# Selected anniversaries only
./chronicle history -category selected -date 07-06

# Births and deaths are separate categories
./chronicle history -category births -date 12-21

# Search historical entries
./chronicle history -search astronomy -limit 0

# Historical period and chronological ordering
./chronicle history -from-year 1800 -to-year 1900 -sort oldest

# Export structured historical entries
./chronicle history -category all -format json > history.json
```

Supported categories: `events`, `selected`, `births`, `deaths`, `holidays`, `all`.

The application uses a leap-year calendar to validate MM-DD dates. Negative source years are displayed as BCE. Undated entries are not assigned an artificial year. When querying all categories, some selected anniversaries may also appear in events; categories are preserved rather than deduplicated.

## Wikipedia activity

```bash
# Most-viewed pages for the default completed day (UTC minus two days)
./chronicle top -limit 15

# Lithuanian Wikipedia
./chronicle top -lang lt -limit 25

# Ranking for an explicit day
./chronicle top -date 2025-01-15 -format csv > top.csv

# Daily pageviews for an article
./chronicle views -article Vilnius

# A selected time period
./chronicle views -article Vilnius -start 2025-01-01 -end 2025-01-31

# Mobile web traffic for a selected article
./chronicle views -article Vilnius -access mobile-web -format json

# Export a series with missing dates explicitly marked
./chronicle views -article Vilnius -format csv > vilnius-views.csv
```

Analytics dates use UTC and must be completed dates on or after 2015-07-01. The default end date is two days before today's UTC date to allow for publication delays. A view range is limited to 366 days inclusive. Recent data may still be unavailable.

Pageviews are requests as defined by Wikimedia, not unique visitors or real-time measurements. Top rankings preserve original provider ranks, including non-article pages if they are returned by the source. Search and limit apply only to the API's returned ranking, not all Wikipedia articles.

Article statistics aggregate known daily counts. Missing days remain missing and are excluded from the mean. Explicit zero counts are included. A missing-only series has no mean or peak. API error responses are not interpreted as zero activity.

## Options

Use subcommand-specific help:

```bash
./chronicle history -help
./chronicle top -help
./chronicle views -help
```

All commands support `-lang`, `-format`, `-input`, `-timeout` and `-contact`.

- `history`: `-date`, `-category`, `-search`, `-from-year`, `-to-year`, `-sort`, `-limit`.
- `top`: `-date`, `-access`, `-search`, `-limit`.
- `views`: `-article`, `-start`, `-end`, `-access`, `-agent`.

Supported formats: table, JSON and CSV. CSV contains source text and titles; import these fields as text in spreadsheet tools. JSON preserves source metadata and references.

## API sources and responsible access

Chronicle uses:

- Wikifeeds API: https://www.mediawiki.org/wiki/Wikifeeds_API
- Wikimedia Analytics API: https://doc.wikimedia.org/generated-data-platform/aqs/analytics-api/
- Daily history: `https://en.wikipedia.org/api/rest_v1/feed/onthisday/events/03/11`
- Top pages: `https://wikimedia.org/api/rest_v1/metrics/pageviews/top/en.wikipedia.org/all-access/2025/01/15`
- Article pageviews: `https://wikimedia.org/api/rest_v1/metrics/pageviews/per-article/en.wikipedia.org/all-access/user/Vilnius/daily/20250115/20250118`

No API key is required for these public endpoints. Language support may differ between historical feeds and analytics projects; unsupported editions can return errors.

Wikimedia requests informative User-Agent identification. Supply your actual operator contact URL, email or wiki account identifier via `-contact` or the `CHRONICLE_CONTACT` environment variable, particularly for automated use. Do not copy a browser User-Agent or use invented contact details. If no contact is set, Chronicle uses its descriptive interactive CLI identifier; requests may be rejected.

See https://foundation.wikimedia.org/wiki/Policy:Wikimedia_Foundation_User-Agent_Policy and https://www.mediawiki.org/wiki/API:Etiquette.

Chronicle makes one API request per command. It does not automatically retry, bypass rate limits or poll continuously. HTTP 429 means wait before attempting another request.

Historical text is sourced from Wikipedia contributors and remains subject to applicable content licensing (typically CC BY-SA). The CLI preserves reference titles, article URLs when returned, source endpoint and provider attribution. Review the referenced pages and their attribution requirements before republishing the text. Wikimedia analytics data is subject to its own terms. Chronicle's GPL license governs its code, not source content.

Historical entries reflect Wikipedia's current editorial content, not independently verified historical research.

## Offline mode and testing

The included JSON fixtures contain synthetic data, not archived real events or real analytics measurements.

```bash
./chronicle history -date 01-15 -input testdata/history.json
./chronicle top -date 2025-01-15 -input testdata/top.json
./chronicle views -article Vilnius -start 2025-01-15 -end 2025-01-18 -input testdata/views.json
```

`-input` expects the original API response schema, not a Chronicle export. For history, supply the calendar date and category corresponding to the saved response; the history feed itself may not contain the requested date. Analytics validates the returned project and requested dates against the command options. Offline metadata indicates file input and records the local read time, not the original download time.

```bash
gofmt -w *.go
go test -v ./...
go test -race ./...
go vet ./...
```

The test suite covers date validation, history filters, missing days, output formats, URL encoding, mocked HTTP failures and invalid/oversized responses.

## Project layout

```text
chronicle/
├── main.go       CLI and command dispatch
├── api.go        API transport and URL construction
├── history.go    Historical feed parsing and filtering
├── analytics.go  Pageview analysis and rankings
├── output.go     Table, JSON and CSV rendering
├── main_test.go
├── testdata/
├── go.mod
├── Makefile
├── .gitignore
├── README.md
└── LICENSE
```

## License

GNU General Public License, version 3 or (at your option) any later version.
