package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStats(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/stats" || r.Method != http.MethodGet || r.Header.Get("X-API-Key") != "key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte(`{"ok":true,"code":"OK","data":{"since":"2026-11-16T00:00:00+08:00","daily_cap":0,"sent":469,"failed":3,
"categories":[{"category":"ebarimt","sent":412,"failed":3,"cap":0},{"category":"auth","sent":57,"failed":0,"cap":500}]}}`))
	}))
	defer server.Close()

	got, err := New(server.URL, "key").Stats(context.Background())
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	if got.Sent != 469 || got.Failed != 3 || got.DailyCap != 0 || len(got.Categories) != 2 {
		t.Fatalf("Stats = %+v", got)
	}
	if got.Since.Format("2006-01-02T15:04:05Z07:00") != "2026-11-16T00:00:00+08:00" {
		t.Errorf("Since = %v", got.Since)
	}
	if c := got.Categories[1]; c.Category != "auth" || c.Sent != 57 || c.Cap != 500 {
		t.Errorf("Categories[1] = %+v", c)
	}
}

func TestStats_APIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "code": "UNAUTHORIZED", "error": "unauthorized"})
	}))
	defer server.Close()

	got, err := New(server.URL, "bad").Stats(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) || got != nil {
		t.Fatalf("Stats: got %v, err %v, want *APIError", got, err)
	}
	if apiErr.StatusCode != 401 || apiErr.Code != "UNAUTHORIZED" {
		t.Errorf("apiErr = %+v", apiErr)
	}
}

func TestStatsOn_SendsUTC8Date(t *testing.T) {
	var gotQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		w.Write([]byte(`{"ok":true,"code":"OK","data":{"since":"2026-11-30T00:00:00+08:00","until":"2026-11-30T23:59:59+08:00","daily_cap":0,"sent":1,"failed":0,"categories":[]}}`))
	}))
	defer server.Close()

	// 17:00 UTC on the 29th is already the 30th in UTC+8.
	got, err := New(server.URL, "key").StatsOn(context.Background(), time.Date(2026, 11, 29, 17, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if gotQuery != "date=2026-11-30" {
		t.Errorf("query = %q, want date=2026-11-30", gotQuery)
	}
	if got.Sent != 1 || got.Until.IsZero() {
		t.Errorf("Stats = %+v", got)
	}
}

func TestDailyStats(t *testing.T) {
	var gotPath, gotQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.Path, r.URL.RawQuery
		w.Write([]byte(`{"ok":true,"code":"OK","data":{"from":"2026-11-29","to":"2026-11-30","daily_cap":2000,"days":[
{"date":"2026-11-29","sent":0,"failed":0,"categories":[]},
{"date":"2026-11-30","sent":209,"failed":1,"categories":[{"category":"ebarimt","sent":189,"failed":1,"cap":1500},{"category":"","sent":20,"failed":0,"cap":0}]}]}}`))
	}))
	defer server.Close()

	ub := time.FixedZone("ub", 8*3600)
	got, err := New(server.URL, "key").DailyStats(context.Background(),
		time.Date(2026, 11, 29, 9, 0, 0, 0, ub), time.Date(2026, 11, 30, 23, 0, 0, 0, ub))
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/stats/daily" || gotQuery != "from=2026-11-29&to=2026-11-30" {
		t.Errorf("request = %s?%s", gotPath, gotQuery)
	}
	if got.DailyCap != 2000 || len(got.Days) != 2 || got.Days[0].Sent != 0 {
		t.Fatalf("DailyStats = %+v", got)
	}
	if d := got.Days[1]; d.Sent != 209 || len(d.Categories) != 2 || d.Categories[1].Category != "" || d.Categories[0].Cap != 1500 {
		t.Errorf("Days[1] = %+v", d)
	}
}

func TestDailyStats_APIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"ok":false,"code":"VALIDATION_ERROR","error":"range must be at most 92 days"}`))
	}))
	defer server.Close()
	var apiErr *APIError
	_, err := New(server.URL, "key").DailyStats(context.Background(), time.Now(), time.Now())
	if !errors.As(err, &apiErr) || apiErr.Code != "VALIDATION_ERROR" {
		t.Fatalf("err = %v, want APIError VALIDATION_ERROR", err)
	}
}

func TestLogs_NewFilters(t *testing.T) {
	var gotQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		w.Write([]byte(`{"ok":true,"code":"OK","data":{"count":1,"logs":[{"id":"1","sent_at":"2026-11-30T01:00:00Z","status":"failed","error":"boom","category":"ebarimt","to":["a@t.com"]}]}}`))
	}))
	defer server.Close()

	c := New(server.URL, "key")
	logs, count, err := c.Logs(context.Background(), LogsFilter{
		Since: time.Date(2026, 11, 30, 0, 0, 0, 0, time.FixedZone("ub", 8*3600)),
		Until: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Category: "ebarimt", Status: "failed",
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotQuery != "category=ebarimt&since=2026-11-29T16%3A00%3A00Z&status=failed&until=2026-12-01T00%3A00%3A00Z" {
		t.Errorf("query = %q", gotQuery)
	}
	if count != 1 || len(logs) != 1 || logs[0].Category != "ebarimt" || logs[0].Error != "boom" {
		t.Errorf("logs = %+v count = %d", logs, count)
	}

	if _, _, err := c.Logs(context.Background(), LogsFilter{UncategorisedOnly: true}); err != nil || gotQuery != "category=" {
		t.Errorf("uncategorised: query = %q err = %v", gotQuery, err)
	}
}

func TestSendAndLogs_Ref(t *testing.T) {
	var gotBody, gotQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			b, _ := io.ReadAll(r.Body)
			gotBody = string(b)
			w.Write([]byte(`{"ok":true,"code":"SENT"}`))
			return
		}
		gotQuery = r.URL.RawQuery
		w.Write([]byte(`{"ok":true,"code":"OK","data":{"count":1,"logs":[{"id":"1","sent_at":"2026-11-30T01:00:00Z","status":"sent","category":"ebarimt","ref":"invoice:abc-1","to":["a@t.com"]}]}}`))
	}))
	defer server.Close()
	c := New(server.URL, "key")

	if err := c.Send(context.Background(), SendRequest{To: []string{"a@t.com"}, Subject: "S", BodyText: "B", Ref: "invoice:abc-1"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotBody, `"ref":"invoice:abc-1"`) {
		t.Errorf("send body = %s, want ref on the wire", gotBody)
	}
	if err := c.Send(context.Background(), SendRequest{To: []string{"a@t.com"}, Subject: "S", BodyText: "B"}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(gotBody, `"ref"`) {
		t.Errorf("send body without Ref = %s, must omit ref", gotBody)
	}

	logs, _, err := c.Logs(context.Background(), LogsFilter{Ref: "invoice:abc-1"})
	if err != nil {
		t.Fatal(err)
	}
	if gotQuery != "ref=invoice%3Aabc-1" || len(logs) != 1 || logs[0].Ref != "invoice:abc-1" {
		t.Errorf("query = %q logs = %+v", gotQuery, logs)
	}
}
