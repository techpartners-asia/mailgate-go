package client

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// LogsFilter is the query for GET /logs.
type LogsFilter struct {
	Status string // "sent" or "failed"; empty = all
	Limit  int    // max results (server caps at 500); 0 = server default
	Offset int
	// Since (inclusive) and Until (exclusive) bound sent_at; zero = open.
	Since time.Time
	Until time.Time
	// Category narrows to one category. Empty = all categories; use
	// UncategorisedOnly for rows sent without a category.
	Category string
	// UncategorisedOnly selects rows with no category (overrides Category).
	UncategorisedOnly bool
	// Ref narrows to mails sent with exactly this ref. Combine with Since to
	// keep the query on the server's time index.
	Ref string
}

// LogEntry is one entry from GET /logs.
type LogEntry struct {
	ID           string    `json:"id"`
	SentAt       time.Time `json:"sent_at"`
	MerchantName string    `json:"merchant_name"`
	To           []string  `json:"to"`
	Subject      string    `json:"subject"`
	Status       string    `json:"status"`
	Error        string    `json:"error,omitempty"`
	DurationMS   int64     `json:"duration_ms"`
	// Category is only filled when the request used Since, Until or Category.
	Category string `json:"category,omitempty"`
	// Ref is only filled when the request used Since, Until, Category or Ref.
	Ref string `json:"ref,omitempty"`
}

// LogsResponse is the response from GET /logs.
type LogsResponse struct {
	Logs  []LogEntry `json:"logs"`
	Count int        `json:"count"`
}

// Logs returns send log entries. count is the number of entries in this page.
func (c *Client) Logs(ctx context.Context, filter LogsFilter) (logs []LogEntry, count int, err error) {
	q := url.Values{}
	if filter.Status != "" {
		q.Set("status", filter.Status)
	}
	if filter.Limit > 0 {
		q.Set("limit", strconv.Itoa(filter.Limit))
	}
	if filter.Offset > 0 {
		q.Set("offset", strconv.Itoa(filter.Offset))
	}
	if !filter.Since.IsZero() {
		q.Set("since", filter.Since.UTC().Format(time.RFC3339))
	}
	if !filter.Until.IsZero() {
		q.Set("until", filter.Until.UTC().Format(time.RFC3339))
	}
	if filter.UncategorisedOnly {
		q.Set("category", "")
	} else if filter.Category != "" {
		q.Set("category", filter.Category)
	}
	if filter.Ref != "" {
		q.Set("ref", filter.Ref)
	}
	path := "/logs"
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	resp, err := c.do(ctx, http.MethodGet, path, nil, true)
	if err != nil {
		return nil, 0, err
	}
	// The server wraps the page in the usual {ok, code, data} envelope; older
	// test servers returned it bare, so accept both.
	var out struct {
		LogsResponse
		Data *LogsResponse `json:"data"`
	}
	if err := decodeJSON(resp, &out); err != nil {
		return nil, 0, err
	}
	if out.Data != nil {
		return out.Data.Logs, out.Data.Count, nil
	}
	return out.Logs, out.Count, nil
}
