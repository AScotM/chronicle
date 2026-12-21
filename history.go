// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

var historyCategories = []string{"selected", "events", "births", "deaths", "holidays"}

type WikiPage struct {
	Title string `json:"title"`
	Titles struct {
		Normalized string `json:"normalized"`
	} `json:"titles"`
	ContentURLs struct {
		Desktop struct {
			Page string `json:"page"`
		} `json:"desktop"`
	} `json:"content_urls"`
}

type FeedEntry struct {
	Year *int `json:"year"`
	Text string `json:"text"`
	Pages []WikiPage `json:"pages"`
}

type Reference struct {
	Title string `json:"title"`
	URL string `json:"url,omitempty"`
}

type Event struct {
	Category string `json:"category"`
	Year *int `json:"year"`
	Text string `json:"text"`
	References []Reference `json:"references"`
}

type HistoryReport struct {
	Meta Metadata `json:"metadata"`
	MonthDay string `json:"month_day"`
	Category string `json:"category"`
	Matched int `json:"matched"`
	Returned int `json:"returned"`
	Events []Event `json:"events"`
}

func validCategory(category string) bool {
	if category == "all" {
		return true
	}
	for _, name := range historyCategories {
		if category == name {
			return true
		}
	}
	return false
}

// Interpret only documented feed categories. Missing categories are not
// silently converted into an empty successful result.
func parseHistory(raw map[string]json.RawMessage, category string) ([]Event, error) {
	result := make([]Event, 0)
	found := false
	for _, name := range historyCategories {
		if category != "all" && category != name {
			continue
		}
		encoded, exists := raw[name]
		if !exists {
			continue
		}
		found = true
		if string(encoded) == "null" {
			return nil, fmt.Errorf("history category %q is null", name)
		}
		var entries []FeedEntry
		if err := json.Unmarshal(encoded, &entries); err != nil {
			return nil, fmt.Errorf("history category %q: %w", name, err)
		}
		if entries == nil {
			return nil, fmt.Errorf("history category %q does not contain an array", name)
		}
		for _, entry := range entries {
			if strings.TrimSpace(entry.Text) == "" {
				return nil, fmt.Errorf("history category %q contains an entry without text", name)
			}
			event := Event{
				Category: name, Year: entry.Year,
				Text: strings.TrimSpace(entry.Text),
				References: make([]Reference, 0, len(entry.Pages)),
			}
			for _, page := range entry.Pages {
				title := page.Titles.Normalized
				if title == "" {
					title = page.Title
				}
				if title == "" {
					continue
				}
				event.References = append(event.References, Reference{
					Title: title, URL: page.ContentURLs.Desktop.Page,
				})
			}
			result = append(result, event)
		}
	}
	if !found {
		return nil, errors.New("response has no requested history category")
	}
	return result, nil
}

func filterEvents(events []Event, options Options) []Event {
	filtered := make([]Event, 0, len(events))
	for _, event := range events {
		if options.FromYear != nil && (event.Year == nil || *event.Year < *options.FromYear) {
			continue
		}
		if options.ToYear != nil && (event.Year == nil || *event.Year > *options.ToYear) {
			continue
		}
		if options.Search != "" && !strings.Contains(
			strings.ToLower(event.Text), strings.ToLower(options.Search)) {
			continue
		}
		filtered = append(filtered, event)
	}
	if options.Order != "source" {
		sort.SliceStable(filtered, func(i, j int) bool {
			a, b := filtered[i].Year, filtered[j].Year
			// Holidays and other undated entries stay at the end.
			if a == nil {
				return false
			}
			if b == nil {
				return true
			}
			if options.Order == "newest" {
				return *a > *b
			}
			return *a < *b
		})
	}
	return filtered
}

func yearLabel(year *int) string {
	if year == nil {
		return "—"
	}
	if *year < 0 {
		return fmt.Sprintf("%d BCE", -*year)
	}
	if *year == 0 {
		return "0 (source)"
	}
	return fmt.Sprintf("%d", *year)
}
