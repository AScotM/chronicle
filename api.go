// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	version = "1.0.0"
	analyticsBase = "https://wikimedia.org/api/rest_v1/metrics/pageviews"
	maxResponseBytes = 32 * 1024 * 1024
)

type Client struct {
	HTTP *http.Client
	UserAgent string
}

func newClient(timeout time.Duration, contact string) Client {
	agent := "Chronicle/1.0.0 (interactive Wikipedia research CLI)"
	if strings.TrimSpace(contact) != "" {
		agent = "Chronicle/1.0.0 (" + strings.TrimSpace(contact) + ")"
	}
	return Client{
		HTTP: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 || req.URL.Scheme != "https" ||
					req.URL.Hostname() != via[0].URL.Hostname() {
					return errors.New("unexpected API redirect")
				}
				return nil
			},
		},
		UserAgent: agent,
	}
}

func decodeBounded(reader io.Reader, target any) error {
	body, err := io.ReadAll(io.LimitReader(reader, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if len(body) > maxResponseBytes {
		return errors.New("response exceeds 32 MiB limit")
	}
	if err := json.Unmarshal(body, target); err != nil {
		return fmt.Errorf("decode JSON: %w", err)
	}
	return nil
}

func (c Client) GetJSON(ctx context.Context, endpoint string, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", c.UserAgent)
	request.Header.Set("Accept", "application/json")
	response, err := c.HTTP.Do(request)
	if err != nil {
		return fmt.Errorf("Wikimedia request: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		if response.StatusCode == http.StatusTooManyRequests {
			return errors.New("Wikimedia rate limit reached (HTTP 429); wait before retrying")
		}
		if response.StatusCode == http.StatusNotFound {
			return errors.New("Wikimedia returned HTTP 404; the requested content or analytics may be unavailable")
		}
		return fmt.Errorf("Wikimedia returned HTTP %d", response.StatusCode)
	}
	return decodeBounded(response.Body, target)
}

// A saved raw API response can be replayed offline for repeatable research.
func loadJSON(ctx context.Context, client Client, endpoint, input string, target any) error {
	if input == "" {
		return client.GetJSON(ctx, endpoint, target)
	}
	file, err := os.Open(input)
	if err != nil {
		return err
	}
	defer file.Close()
	return decodeBounded(file, target)
}

func historyURL(language, category string, date time.Time) string {
	return fmt.Sprintf("https://%s.wikipedia.org/api/rest_v1/feed/onthisday/%s/%02d/%02d",
		language, category, date.Month(), date.Day())
}

func topURL(language, access string, date time.Time) string {
	return fmt.Sprintf("%s/top/%s.wikipedia.org/%s/%04d/%02d/%02d",
		analyticsBase, language, access, date.Year(), date.Month(), date.Day())
}

func articleTitle(title string) string {
	return strings.ReplaceAll(strings.TrimSpace(title), " ", "_")
}

func viewsURL(language, access, agent, title string, start, end time.Time) string {
	return fmt.Sprintf("%s/per-article/%s.wikipedia.org/%s/%s/%s/daily/%s/%s",
		analyticsBase, language, access, agent, url.PathEscape(articleTitle(title)),
		start.Format("20060102"), end.Format("20060102"))
}
