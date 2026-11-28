// SPDX-License-Identifier: AGPL-3.0-only
package yargitay

import (
	"context"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Four bounded calls, no crawling, retries, persisted decisions or body/query logs.
// Normal tests stay offline. CI never opts into this test.
func TestPortalLive(t *testing.T) {
	if os.Getenv("RUN_LIVE_TESTS") != "1" || os.Getenv("CI") != "" {
		t.Skip("explicit local live opt-in required")
	}
	cfg := DefaultConfig()
	cfg.MaxRetries = 0
	cfg.CacheEnabled = false
	c, e := NewClient(cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	// TestMain blocks unmocked dials. Restore only this explicitly opted-in client;
	// TLS, redirects, fixed origins, response limits and the shared limiter remain intact.
	c.http.Transport.(*http.Transport).DialContext = (&net.Dialer{Timeout: 30 * time.Second}).DialContext
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	r := SearchRequest{Query: ptr("fazla çalışma"), Unit: ptr("9. Hukuk Dairesi"), DateFrom: ptr("2025-01-01"), PageSize: ptr(1)}
	first, e := c.Search(ctx, r)
	if e != nil {
		t.Fatal(e)
	}
	if len(first.Results) != 1 {
		t.Fatal("expected one bounded sample")
	}
	row := first.Results[0]
	if row.Unit == nil || *row.Unit != *r.Unit || row.DecisionDate == nil || *row.DecisionDate < *r.DateFrom {
		t.Fatal("unit/date filter mismatch")
	}
	doc, e := c.GetDecision(ctx, row.ID)
	if e != nil {
		t.Fatal(e)
	}
	if !containsPhrase(doc.Text, *r.Query) {
		t.Fatal("literal phrase absent from sample")
	}
	r.Page = ptr(2)
	second, e := c.Search(ctx, r)
	if e != nil {
		t.Fatal(e)
	}
	if len(second.Results) != 1 || second.Results[0].ID == row.ID || second.Page != 2 {
		t.Fatal("second page inconsistent")
	}
	parse := func(s *string) (int, int) {
		t.Helper()
		if s == nil {
			t.Fatal("missing number metadata")
		}
		a, b, ok := strings.Cut(*s, "/")
		if !ok {
			t.Fatal("number format")
		}
		year, e1 := strconv.Atoi(a)
		seq, e2 := strconv.Atoi(b)
		if e1 != nil || e2 != nil {
			t.Fatal("number format")
		}
		return year, seq
	}
	cy, cn := parse(row.CaseNumber)
	dy, dn := parse(row.DecisionNumber)
	exact, e := c.Search(ctx, SearchRequest{Unit: r.Unit, CaseYear: &cy, CaseFrom: &cn, CaseTo: &cn, DecisionYear: &dy, DecisionFrom: &dn, DecisionTo: &dn, DateFrom: row.DecisionDate, DateTo: row.DecisionDate, PageSize: ptr(1)})
	if e != nil {
		t.Fatal(e)
	}
	if len(exact.Results) != 1 || exact.Results[0].ID != row.ID {
		t.Fatal("exact metadata filters failed")
	}
	t.Log("Verified bounded phrase search, full text, UUID, second page and exact unit/year/number/date filters; legal relevance not assessed.")
}
