// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

type RankedArticle struct {
	Article string `json:"article"`
	Views *int64 `json:"views"`
	Rank int `json:"rank"`
}

type TopResponse struct {
	Items []struct {
		Project string `json:"project"`
		Access string `json:"access"`
		Year string `json:"year"`
		Month string `json:"month"`
		Day string `json:"day"`
		Articles []RankedArticle `json:"articles"`
	} `json:"items"`
}

type TopReport struct {
	Meta Metadata `json:"metadata"`
	Date string `json:"date_utc"`
	Access string `json:"access"`
	Matched int `json:"matched"`
	Returned int `json:"returned"`
	Articles []RankedArticle `json:"articles"`
}

type ViewRecord struct {
	Project string `json:"project"`
	Article string `json:"article"`
	Access string `json:"access"`
	Agent string `json:"agent"`
	Granularity string `json:"granularity"`
	Timestamp string `json:"timestamp"`
	Views *int64 `json:"views"`
}

type ViewsResponse struct {
	Items []ViewRecord `json:"items"`
}

type DailyViews struct {
	Date string `json:"date_utc"`
	Views int64 `json:"views"`
}

type ViewsReport struct {
	Meta Metadata `json:"metadata"`
	Article string `json:"article"`
	Access string `json:"access"`
	Agent string `json:"agent"`
	Start string `json:"start_utc"`
	End string `json:"end_utc"`
	ExpectedDays int `json:"expected_days"`
	ReportedDays int `json:"reported_days"`
	MissingDays []string `json:"missing_days"`
	TotalViews int64 `json:"total_reported_views"`
	MeanViews *float64 `json:"mean_views_on_reported_days"`
	Peak *DailyViews `json:"peak_day"`
	Days []DailyViews `json:"days"`
}

func parseTop(response TopResponse, options Options, date time.Time) ([]RankedArticle, error) {
	if len(response.Items) != 1 {
		return nil, errors.New("expected exactly one daily ranking")
	}
	item := response.Items[0]
	wanted := date.Format("20060102")
	if item.Year+item.Month+item.Day != wanted ||
		item.Project != options.Language+".wikipedia" && item.Project != options.Language+".wikipedia.org" ||
		item.Access != options.Access {
		return nil, errors.New("ranking response does not match requested date, project or access")
	}
	if item.Articles == nil {
		return nil, errors.New("missing articles collection")
	}
	result := make([]RankedArticle, 0, len(item.Articles))
	seen := make(map[int]bool)
	for _, article := range item.Articles {
		if article.Article == "" || article.Views == nil || *article.Views < 0 ||
			article.Rank < 1 || seen[article.Rank] {
			return nil, errors.New("invalid or duplicate ranked article")
		}
		seen[article.Rank] = true
		if options.Search != "" && !strings.Contains(
			strings.ToLower(strings.ReplaceAll(article.Article, "_", " ")),
			strings.ToLower(options.Search)) {
			continue
		}
		result = append(result, article)
	}
	sort.SliceStable(result, func(i, j int) bool {
		return result[i].Rank < result[j].Rank
	})
	return result, nil
}

func parseViews(response ViewsResponse, options Options, start, end time.Time) (ViewsReport, error) {
	report := ViewsReport{
		Article: articleTitle(options.Article), Access: options.Access, Agent: options.Agent,
		Start: start.Format("2006-01-02"), End: end.Format("2006-01-02"),
		ExpectedDays: int(end.Sub(start).Hours()/24)+1,
		MissingDays: make([]string, 0), Days: make([]DailyViews, 0),
	}
	if response.Items == nil {
		return report, errors.New("missing pageview items")
	}

	byDate := make(map[string]int64)
	for _, entry := range response.Items {
		if entry.Views == nil || *entry.Views < 0 ||
			entry.Access != options.Access || entry.Agent != options.Agent ||
			entry.Granularity != "daily" ||
			(entry.Project != options.Language+".wikipedia" && entry.Project != options.Language+".wikipedia.org") ||
			articleTitle(entry.Article) != articleTitle(options.Article) {
			return report, errors.New("invalid or mismatched pageview record")
		}
		date, err := time.Parse("2006010215", entry.Timestamp)
		if err != nil || date.Hour() != 0 || date.Before(start) || date.After(end) {
			return report, fmt.Errorf("unexpected daily timestamp %q", entry.Timestamp)
		}
		key := date.Format("2006-01-02")
		if _, exists := byDate[key]; exists {
			return report, fmt.Errorf("duplicate daily timestamp %q", key)
		}
		byDate[key] = *entry.Views
	}

	// Walk the requested calendar, rather than assuming missing days have
	// zero views. This also produces chronological output.
	for date := start; !date.After(end); date = date.AddDate(0, 0, 1) {
		key := date.Format("2006-01-02")
		count, exists := byDate[key]
		if !exists {
			report.MissingDays = append(report.MissingDays, key)
			continue
		}
		record := DailyViews{Date:key, Views:count}
		report.Days = append(report.Days, record)
		if count > int64(^uint64(0)>>1)-report.TotalViews {
			return report, errors.New("pageview total overflow")
		}
		report.TotalViews += count
		if report.Peak == nil || count > report.Peak.Views {
			peak := record
			report.Peak = &peak
		}
	}
	report.ReportedDays = len(report.Days)
	if report.ReportedDays != 0 {
		mean := float64(report.TotalViews) / float64(report.ReportedDays)
		report.MeanViews = &mean
	}
	return report, nil
}
