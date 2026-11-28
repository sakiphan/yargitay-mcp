// SPDX-License-Identifier: AGPL-3.0-only
package yargitay

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func TestNewAPIFiltersAndPageTranslation(t *testing.T) {
	calls := 0
	c := testClient(t, func(req *http.Request) (*http.Response, error) {
		calls++
		want := url.Values{"searchText": {`"sentetik ifade"`}, "page": {"1"}, "size": {"3"}, "sortOrder": {"tarih_desc"}, "daireIds": {"a2691887-8ff0-40be-aef7-13e3728c7665"}, "esasYilMin": {"2024"}, "esasYilMax": {"2024"}, "esasSiraMin": {"100"}, "esasSiraMax": {"200"}, "kararYilMin": {"2025"}, "kararYilMax": {"2025"}, "kararSiraMin": {"400"}, "kararSiraMax": {"500"}, "kararTarihiMin": {"2025-01-01"}, "kararTarihiMax": {"2025-12-31"}}
		if req.URL.Scheme != "https" || req.URL.Host != strings.TrimPrefix(APIOrigin, "https://") || req.URL.Path != "/api/kararlar" || req.Method != "GET" || !reflect.DeepEqual(req.URL.Query(), want) {
			t.Fatal("API request lost or broadened filters")
		}
		return searchFixtureResponse(req), nil
	})
	out, e := c.Search(context.Background(), SearchRequest{Query: ptr("sentetik ifade"), Unit: ptr("9. Hukuk Dairesi"), CaseYear: ptr(2024), CaseFrom: ptr(100), CaseTo: ptr(200), DecisionYear: ptr(2025), DecisionFrom: ptr(400), DecisionTo: ptr(500), DateFrom: ptr("2025-01-01"), DateTo: ptr("2025-12-31"), Page: ptr(2), PageSize: ptr(3)})
	if e != nil || calls != 1 || out.Page != 2 || len(out.Results) != 1 {
		t.Fatal("single page failed", e)
	}
	row := out.Results[0]
	if *row.CaseNumber != "2024/123" || *row.DecisionNumber != "2025/456" || *row.DecisionDate != "2025-04-21" || row.SourceURL != BaseURL+"/kararlar/"+row.ID {
		t.Fatal("metadata or official link changed")
	}
}

func TestNewAPISchemaDrift(t *testing.T) {
	r := SearchRequest{Query: ptr("sentetik")}
	_ = r.Normalize()
	for _, mutation := range []func(map[string]any){
		func(v map[string]any) { v["number"] = 1 }, func(v map[string]any) { delete(v, "number") }, func(v map[string]any) { v["size"] = 20 },
		func(v map[string]any) { v["number"] = nil },
		func(v map[string]any) { v["totalElements"] = "1" }, func(v map[string]any) { v["content"] = nil },
		func(v map[string]any) { v["content"] = []any{nil} },
		func(v map[string]any) { v["content"].([]any)[0].(map[string]any)["id"] = "123456" },
		func(v map[string]any) { v["content"].([]any)[0].(map[string]any)["daireAdi"] = 3 },
		func(v map[string]any) { v["content"].([]any)[0].(map[string]any)["dosyaYil"] = "2024" },
		func(v map[string]any) { v["content"].([]any)[0].(map[string]any)["kararTarihi"] = "21.04.2025" },
	} {
		var v map[string]any
		_ = json.Unmarshal([]byte(searchFixture), &v)
		mutation(v)
		b, _ := json.Marshal(v)
		if _, e := parseSearch(b, r); e != ErrSchema {
			t.Fatal("changed API schema accepted", e)
		}
	}
	var v map[string]any
	_ = json.Unmarshal([]byte(searchFixture), &v)
	v["content"].([]any)[0].(map[string]any)["dosyaSira"] = nil
	b, _ := json.Marshal(v)
	out, e := parseSearch(b, r)
	if e != nil || out.Results[0].CaseNumber != nil {
		t.Fatal("fabricated incomplete case number")
	}
}

func TestNewAPIDocumentIdentityAndLegacyRejection(t *testing.T) {
	const id = "00000000-0000-4000-8000-000000000001"
	calls := 0
	c := testClient(t, func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "GET" || req.URL.Path != "/api/kararlar/karar/"+id || req.URL.RawQuery != "" {
			t.Fatal("wrong document endpoint")
		}
		if calls == 1 {
			return response(200, strings.Replace(documentFixture, id, "00000000-0000-4000-8000-000000000002", 1)), nil
		}
		return response(200, documentFixture), nil
	})
	for _, bad := range []string{"123456", "../" + id, id + "?x=1", id + "/extra", "https://example.com"} {
		if _, e := c.GetDecision(context.Background(), bad); e != ErrInvalid {
			t.Fatal("unsafe or legacy ID accepted")
		}
	}
	if calls != 0 {
		t.Fatal("invalid ID generated traffic")
	}
	if _, e := c.GetDecision(context.Background(), id); e != ErrSchema {
		t.Fatal("mismatched document accepted")
	}
	doc, e := c.GetDecision(context.Background(), id)
	if e != nil || calls != 2 || strings.Contains(doc.Text, "bad()") || doc.SourceURL != BaseURL+"/kararlar/"+id {
		t.Fatal("failed response cached or document corrupted", e)
	}
}

func TestPortalConstraintsFailBeforeNetwork(t *testing.T) {
	for _, r := range []SearchRequest{
		{Query: ptr(strings.Repeat("a", 249))}, {Query: ptr(strings.Repeat("abc ", 31))},
		{Query: ptr("sentetik"), SortBy: ptr("case_number")}, {Query: ptr("sentetik"), SortBy: ptr("decision_number")},
		{Query: ptr("sentetik"), SortDirection: ptr("asc")},
	} {
		if r.Normalize() == nil {
			t.Fatal("unsupported portal option accepted")
		}
	}
	r := SearchRequest{Query: ptr(strings.Repeat("a", 248)), SortBy: ptr("relevance")}
	if e := r.Normalize(); e != nil {
		t.Fatal(e)
	}
	if searchParams(r).Has("sortOrder") {
		t.Fatal("relevance order overridden")
	}
}

func TestNewAPIEndpointAllowlist(t *testing.T) {
	c := testClient(t, func(*http.Request) (*http.Response, error) { t.Fatal("invalid endpoint sent"); return nil, nil })
	for _, path := range []string{"/getDokuman", "/aramadetaylist", "/api/kararlar/karar/123", "/api/kararlar/karar/../x", "https://example.com"} {
		if _, e := c.request(context.Background(), "GET", path, nil, nil); e != ErrInvalid {
			t.Fatal("unapproved endpoint")
		}
	}
	if _, e := c.request(context.Background(), "POST", "/api/kararlar", nil, nil); e != ErrInvalid {
		t.Fatal("unapproved method")
	}
}
