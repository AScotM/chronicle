// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type Metadata struct {
	ToolVersion string `json:"tool_version"`
	Provider string `json:"provider"`
	SourceURL string `json:"source_url"`
	Language string `json:"language"`
	RetrievedAt time.Time `json:"retrieved_at_utc"`
	InputKind string `json:"input_kind"`
}

type Options struct {
	Command string
	Language string
	Format string
	Input string
	Contact string
	Timeout time.Duration
	Date string
	Category string
	Order string
	Search string
	Limit int
	FromYear *int
	ToYear *int
	Access string
	Agent string
	Article string
	Start string
	End string
}

var languagePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,19}$`)
var earliestAnalytics = time.Date(2015, time.July, 1, 0, 0, 0, 0, time.UTC)

func usage(w io.Writer) {
	fmt.Fprintln(w, "CHRONICLE — Wikipedia history and readership observatory")
	fmt.Fprintln(w, "Usage: chronicle [history|top|views] [options]")
	fmt.Fprintln(w, "       chronicle version")
	fmt.Fprintln(w, "Run chronicle history -help, chronicle top -help, or chronicle views -help.")
	fmt.Fprintln(w, "With no subcommand, Chronicle runs history.")
}

func addYearFlag(fs *flag.FlagSet, destination **int, name, description string) {
	fs.Func(name, description, func(s string) error {
		n, err := strconv.Atoi(s)
		if err != nil || n < -100000 || n > 10000 {
			return errors.New("year must be an integer between -100000 and 10000")
		}
		*destination = &n
		return nil
	})
}

func parseOptions(args []string, now time.Time, stderr io.Writer) (Options, error) {
	opts := Options{Command:"history"}
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		opts.Command = args[0]
		args = args[1:]
	}

	defaultEnd := now.UTC().AddDate(0, 0, -2)
	fs := flag.NewFlagSet(opts.Command, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: chronicle %s [options]\n", opts.Command)
		fs.PrintDefaults()
	}
	fs.StringVar(&opts.Language, "lang", "en", "Wikipedia language code")
	fs.StringVar(&opts.Format, "format", "table", "table, json, or csv")
	fs.StringVar(&opts.Input, "input", "", "parse a saved raw API JSON response")
	fs.StringVar(&opts.Contact, "contact", os.Getenv("CHRONICLE_CONTACT"), "operator contact URL or email for Wikimedia User-Agent")
	fs.DurationVar(&opts.Timeout, "timeout", 20*time.Second, "HTTP timeout")

	switch opts.Command {
	case "history":
		fs.StringVar(&opts.Date, "date", now.Format("01-02"), "calendar date MM-DD (local today by default)")
		fs.StringVar(&opts.Category, "category", "events", "all, selected, events, births, deaths, holidays")
		fs.StringVar(&opts.Order, "sort", "newest", "newest, oldest, or source")
		fs.StringVar(&opts.Search, "search", "", "case-insensitive substring in event text")
		fs.IntVar(&opts.Limit, "limit", 20, "maximum events (0 means all)")
		addYearFlag(fs, &opts.FromYear, "from-year", "minimum source year (negative for BCE)")
		addYearFlag(fs, &opts.ToYear, "to-year", "maximum source year")
	case "top":
		fs.StringVar(&opts.Date, "date", defaultEnd.Format("2006-01-02"), "UTC ranking date YYYY-MM-DD")
		fs.StringVar(&opts.Access, "access", "all-access", "all-access, desktop, mobile-web, mobile-app")
		fs.StringVar(&opts.Search, "search", "", "case-insensitive substring in article title")
		fs.IntVar(&opts.Limit, "limit", 20, "maximum articles (0 means all returned by API)")
	case "views":
		fs.StringVar(&opts.Article, "article", "", "Wikipedia article title")
		fs.StringVar(&opts.Start, "start", defaultEnd.AddDate(0,0,-6).Format("2006-01-02"), "first UTC day YYYY-MM-DD")
		fs.StringVar(&opts.End, "end", defaultEnd.Format("2006-01-02"), "last UTC day YYYY-MM-DD, inclusive")
		fs.StringVar(&opts.Access, "access", "all-access", "all-access, desktop, mobile-web, mobile-app")
		fs.StringVar(&opts.Agent, "agent", "user", "user, spider, automated, all-agents")
	default:
		return opts, fmt.Errorf("unknown command %q", opts.Command)
	}
	if err := fs.Parse(args); err != nil {
		return opts, err
	}
	if fs.NArg() != 0 {
		return opts, errors.New("unexpected positional arguments")
	}
	opts.Language = strings.ToLower(strings.TrimSpace(opts.Language))
	if !languagePattern.MatchString(opts.Language) || strings.HasSuffix(opts.Language, "-") {
		return opts, errors.New("invalid Wikipedia language code")
	}
	switch opts.Format {
	case "table", "json", "csv":
	default:
		return opts, errors.New("format must be table, json, or csv")
	}
	if opts.Timeout <= 0 || opts.Timeout > 5*time.Minute {
		return opts, errors.New("timeout must be positive and at most 5m")
	}
	if strings.ContainsAny(opts.Contact, "\r\n") || len(opts.Contact) > 300 {
		return opts, errors.New("invalid contact value")
	}
	if opts.Limit < 0 {
		return opts, errors.New("limit cannot be negative")
	}

	if opts.Command == "history" {
		if _, err := time.Parse("2006-01-02", "2000-"+opts.Date); err != nil || len(opts.Date) != 5 {
			return opts, errors.New("history date must be a valid MM-DD")
		}
		if !validCategory(opts.Category) {
			return opts, errors.New("unknown history category")
		}
		switch opts.Order {
		case "newest", "oldest", "source":
		default:
			return opts, errors.New("sort must be newest, oldest, or source")
		}
		if opts.FromYear != nil && opts.ToYear != nil && *opts.FromYear > *opts.ToYear {
			return opts, errors.New("from-year exceeds to-year")
		}
	} else {
		switch opts.Access {
		case "all-access", "desktop", "mobile-web", "mobile-app":
		default:
			return opts, errors.New("invalid access method")
		}
	}
	if opts.Command == "top" {
		if _, err := analyticsDate(opts.Date, now); err != nil {
			return opts, err
		}
	}
	if opts.Command == "views" {
		opts.Article = strings.TrimSpace(opts.Article)
		if opts.Article == "" || opts.Article == "." || opts.Article == ".." ||
			strings.ContainsAny(opts.Article, "\r\n") || len(opts.Article) > 1024 {
			return opts, errors.New("provide a valid article title using -article")
		}
		switch opts.Agent {
		case "user", "spider", "automated", "all-agents":
		default:
			return opts, errors.New("invalid agent category")
		}
		start, err := analyticsDate(opts.Start, now)
		if err != nil {
			return opts, err
		}
		end, err := analyticsDate(opts.End, now)
		if err != nil {
			return opts, err
		}
		if end.Before(start) || end.Sub(start) > 365*24*time.Hour {
			return opts, errors.New("date range must be ordered and at most 366 days inclusive")
		}
	}
	return opts, nil
}

func analyticsDate(value string, now time.Time) (time.Time, error) {
	date, err := time.Parse("2006-01-02", value)
	if err != nil || date.Before(earliestAnalytics) || date.Format("2006-01-02") != value {
		return time.Time{}, errors.New("analytics dates must be YYYY-MM-DD on or after 2015-07-01")
	}
	// The API reports complete historical UTC dates, not today's activity.
	today := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0,0,0,0,time.UTC)
	if !date.Before(today) {
		return time.Time{}, errors.New("analytics date must precede today's UTC date")
	}
	return date, nil
}

func metadata(options Options, endpoint string) Metadata {
	kind := "api"
	if options.Input != "" {
		kind = "file"
	}
	return Metadata{
		ToolVersion:version, Provider:"Wikimedia / Wikipedia contributors",
		SourceURL:endpoint, Language:options.Language,
		RetrievedAt:time.Now().UTC(), InputKind:kind,
	}
}

func limited[T any](items []T, limit int) []T {
	if limit > 0 && len(items) > limit {
		return items[:limit]
	}
	return items
}

func execute(ctx context.Context, options Options, w io.Writer) error {
	client := newClient(options.Timeout, options.Contact)
	switch options.Command {
	case "history":
		date, _ := time.Parse("2006-01-02", "2000-"+options.Date)
		endpoint := historyURL(options.Language, options.Category, date)
		var raw map[string]json.RawMessage
		if err := loadJSON(ctx, client, endpoint, options.Input, &raw); err != nil {
			return err
		}
		events, err := parseHistory(raw, options.Category)
		if err != nil {
			return err
		}
		events = filterEvents(events, options)
		matched := len(events)
		events = limited(events, options.Limit)
		return writeHistory(w, options.Format, HistoryReport{
			Meta:metadata(options, endpoint), MonthDay:options.Date, Category:options.Category,
			Matched:matched, Returned:len(events), Events:events,
		})

	case "top":
		date, _ := time.Parse("2006-01-02", options.Date)
		endpoint := topURL(options.Language, options.Access, date)
		var raw TopResponse
		if err := loadJSON(ctx, client, endpoint, options.Input, &raw); err != nil {
			return err
		}
		articles, err := parseTop(raw, options, date)
		if err != nil {
			return err
		}
		matched := len(articles)
		articles = limited(articles, options.Limit)
		return writeTop(w, options.Format, TopReport{
			Meta:metadata(options,endpoint), Date:options.Date, Access:options.Access,
			Matched:matched, Returned:len(articles), Articles:articles,
		})

	case "views":
		start, _ := time.Parse("2006-01-02", options.Start)
		end, _ := time.Parse("2006-01-02", options.End)
		endpoint := viewsURL(options.Language, options.Access, options.Agent, options.Article, start, end)
		var raw ViewsResponse
		if err := loadJSON(ctx, client, endpoint, options.Input, &raw); err != nil {
			return err
		}
		report, err := parseViews(raw, options, start, end)
		if err != nil {
			return err
		}
		report.Meta = metadata(options, endpoint)
		return writeViews(w, options.Format, report)
	}
	return errors.New("unknown command")
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && (args[0] == "version" || args[0] == "-version" || args[0] == "--version") {
		fmt.Fprintln(stdout, "chronicle", version)
		return 0
	}
	if len(args) > 0 && (args[0] == "help" || args[0] == "-help" || args[0] == "--help") {
		usage(stdout)
		return 0
	}
	options, err := parseOptions(args, time.Now(), stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintln(stderr, "chronicle:", terminalText(err.Error()))
		return 2
	}
	buffer := bufio.NewWriter(stdout)
	if err := execute(ctx, options, buffer); err != nil {
		fmt.Fprintln(stderr, "chronicle:", terminalText(err.Error()))
		return 1
	}
	if err := buffer.Flush(); err != nil {
		fmt.Fprintln(stderr, "chronicle: output:", terminalText(err.Error()))
		return 1
	}
	return 0
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}
