// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"unicode"
)

func terminalText(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, text)
}

func printJSON(w io.Writer, report any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report)
}

func csvOutput(w io.Writer, header []string, rows [][]string) error {
	writer := csv.NewWriter(w)
	if err := writer.Write(header); err != nil {
		return err
	}
	for _, row := range rows {
		if err := writer.Write(row); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

func writeMeta(w io.Writer, meta Metadata) {
	fmt.Fprintf(w, "Source: %s\nEndpoint: %s\nInput: %s | Read: %s\n",
		terminalText(meta.Provider), terminalText(meta.SourceURL), meta.InputKind,
		meta.RetrievedAt.Format("2006-01-02 15:04:05 UTC"))
}

func writeHistory(w io.Writer, format string, report HistoryReport) error {
	switch format {
	case "json":
		return printJSON(w, report)
	case "csv":
		rows := make([][]string, 0, len(report.Events))
		for _, event := range report.Events {
			year := ""
			if event.Year != nil {
				year = strconv.Itoa(*event.Year)
			}
			references, err := json.Marshal(event.References)
			if err != nil {
				return err
			}
			rows = append(rows, []string{
				report.MonthDay, event.Category, year, event.Text,
				string(references), report.Meta.SourceURL, report.Meta.Provider,
			})
		}
		return csvOutput(w, []string{"month_day","category","year","text","references_json","source_url","provider"}, rows)
	default:
		buffer := bufio.NewWriter(w)
		fmt.Fprintf(buffer, "CHRONICLE %s | ON THIS DAY\n%s | %s | %d matched, %d displayed\n",
			version, report.MonthDay, report.Category, report.Matched, report.Returned)
		writeMeta(buffer, report.Meta)
		fmt.Fprintln(buffer, "\nHistorical text: Wikipedia contributors. Review linked pages for attribution and licensing.")
		for _, event := range report.Events {
			fmt.Fprintf(buffer, "\n%s  [%s] %s\n", yearLabel(event.Year),
				terminalText(event.Category), terminalText(event.Text))
			for _, ref := range event.References {
				fmt.Fprintf(buffer, "  - %s", terminalText(ref.Title))
				if ref.URL != "" {
					fmt.Fprintf(buffer, " — %s", terminalText(ref.URL))
				}
				fmt.Fprintln(buffer)
			}
		}
		return buffer.Flush()
	}
}

func writeTop(w io.Writer, format string, report TopReport) error {
	switch format {
	case "json":
		return printJSON(w, report)
	case "csv":
		rows := make([][]string, 0, len(report.Articles))
		for _, article := range report.Articles {
			rows = append(rows, []string{
				report.Date, report.Meta.Language, report.Access, strconv.Itoa(article.Rank),
				article.Article, strconv.FormatInt(*article.Views,10), report.Meta.SourceURL,
			})
		}
		return csvOutput(w, []string{"date_utc","language","access","rank","article","views","source_url"}, rows)
	default:
		fmt.Fprintf(w,"CHRONICLE %s | MOST-VIEWED PAGES\n%s UTC | %s | %d matched, %d displayed\n",
			version,report.Date,report.Access,report.Matched,report.Returned)
		writeMeta(w, report.Meta)
		table := tabwriter.NewWriter(w,0,4,2,' ',0)
		fmt.Fprintln(table,"\nRANK\tVIEWS\tARTICLE")
		for _, article := range report.Articles {
			fmt.Fprintf(table,"%d\t%d\t%s\n",article.Rank,*article.Views,
				terminalText(strings.ReplaceAll(article.Article,"_"," ")))
		}
		return table.Flush()
	}
}

func writeViews(w io.Writer, format string, report ViewsReport) error {
	switch format {
	case "json":
		return printJSON(w, report)
	case "csv":
		rows := make([][]string, 0, report.ExpectedDays)
		byDate := make(map[string]string)
		for _, day := range report.Days {
			byDate[day.Date] = strconv.FormatInt(day.Views,10)
		}
		// Dates are ISO strings, so lexical ordering is chronological.
		dates := make([]string,0,report.ExpectedDays)
		for _, day := range report.Days {
			dates = append(dates,day.Date)
		}
		dates = append(dates,report.MissingDays...)
		sort.Strings(dates)
		for _, date := range dates {
			value, exists := byDate[date]
			status := "reported"
			if !exists {
				status = "missing"
			}
			rows = append(rows, []string{date,report.Article,report.Meta.Language,
				report.Access,report.Agent,value,status,report.Meta.SourceURL})
		}
		return csvOutput(w, []string{"date_utc","article","language","access","agent","views","status","source_url"}, rows)
	default:
		fmt.Fprintf(w,"CHRONICLE %s | ARTICLE PAGEVIEWS\n%s | %s to %s UTC | %s / %s\n",
			version,terminalText(report.Article),report.Start,report.End,report.Access,report.Agent)
		writeMeta(w, report.Meta)
		fmt.Fprintf(w,"Reported days: %d/%d | Missing days: %d\nTotal reported views: %d\n",
			report.ReportedDays,report.ExpectedDays,len(report.MissingDays),report.TotalViews)
		if report.ReportedDays > 0 {
			fmt.Fprintf(w,"Mean on reported days: %.2f | Peak: %s (%d)\n",
				*report.MeanViews,report.Peak.Date,report.Peak.Views)
		} else {
			fmt.Fprintln(w,"Mean / peak: unavailable")
		}
		if len(report.MissingDays) > 0 {
			fmt.Fprintf(w,"Missing dates: %s\n",strings.Join(report.MissingDays,", "))
		}
		table := tabwriter.NewWriter(w,0,4,2,' ',0)
		fmt.Fprintln(table,"\nDATE (UTC)\tVIEWS")
		for _, day := range report.Days {
			fmt.Fprintf(table,"%s\t%d\n",day.Date,day.Views)
		}
		return table.Flush()
	}
}

