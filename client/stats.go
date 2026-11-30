package client

import (
	"context"
	"net/http"
	"time"
)

// CategoryStats is one category's counts in GET /stats.
type CategoryStats struct {
	Category string `json:"category"` // "" for mail sent without a category
	Sent     int    `json:"sent"`
	Failed   int    `json:"failed"`
	Cap      int    `json:"cap"` // daily cap for this category; 0 = none
}

// Stats is the response from GET /stats: the authenticated merchant's counts
// since the start of the UTC+8 day.
type Stats struct {
	Since      time.Time       `json:"since"`
	Until      time.Time       `json:"until"`     // zero unless the stats were requested for a date
	DailyCap   int             `json:"daily_cap"` // 0 = unlimited
	Sent       int             `json:"sent"`
	Failed     int             `json:"failed"`
	Categories []CategoryStats `json:"categories"`
}

// Stats returns today's sent/failed counts per category (UTC+8 day).
func (c *Client) Stats(ctx context.Context) (*Stats, error) {
	return c.getStats(ctx, "/stats")
}

// dateLayout is the wire format of a day; days are Ulaanbaatar (UTC+8) days.
const dateLayout = "2006-01-02"

var ulaanbaatar = time.FixedZone("Asia/Ulaanbaatar", 8*3600)

// day formats t as the UTC+8 calendar day it falls in.
func day(t time.Time) string { return t.In(ulaanbaatar).Format(dateLayout) }

// StatsOn returns sent/failed counts per category for the UTC+8 day that
// contains date.
func (c *Client) StatsOn(ctx context.Context, date time.Time) (*Stats, error) {
	return c.getStats(ctx, "/stats?date="+day(date))
}

func (c *Client) getStats(ctx context.Context, path string) (*Stats, error) {
	resp, err := c.do(ctx, http.MethodGet, path, nil, true)
	if err != nil {
		return nil, err
	}
	var env struct {
		Data Stats `json:"data"`
	}
	if err := decodeJSON(resp, &env); err != nil {
		return nil, err
	}
	return &env.Data, nil
}

// DayStats is one UTC+8 day of GET /stats/daily.
type DayStats struct {
	Date       string          `json:"date"` // YYYY-MM-DD
	Sent       int             `json:"sent"`
	Failed     int             `json:"failed"`
	Categories []CategoryStats `json:"categories"`
}

// DailyStats is the response from GET /stats/daily.
type DailyStats struct {
	From     string     `json:"from"`
	To       string     `json:"to"`
	DailyCap int        `json:"daily_cap"` // 0 = unlimited
	Days     []DayStats `json:"days"`
}

// DailyStats returns per-day, per-category counts for the inclusive UTC+8
// day range from..to (at most 92 days). Every day appears, zero days included.
func (c *Client) DailyStats(ctx context.Context, from, to time.Time) (*DailyStats, error) {
	resp, err := c.do(ctx, http.MethodGet, "/stats/daily?from="+day(from)+"&to="+day(to), nil, true)
	if err != nil {
		return nil, err
	}
	var env struct {
		Data DailyStats `json:"data"`
	}
	if err := decodeJSON(resp, &env); err != nil {
		return nil, err
	}
	return &env.Data, nil
}
