package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type researchTransport func(*http.Request) (*http.Response, error)

func (f researchTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestResearchProviders(t *testing.T) {
	for _, tc := range []struct{ k, host, raw, kind string }{
		{"Brave", "api.search.brave.com", `{"web":{"results":[{"title":"X","url":"http://localhost"},{"title":"Topic","url":"https://example.org/guide","description":"<b>Example</b>"}]}}`, "Snippet"},
		{"Europe PMC", "www.ebi.ac.uk", `{"resultList":{"result":[{"doi":"10.123/a","title":"Paper","abstractText":"Text"}]}}`, "Abstract"},
		{"Crossref", "api.crossref.org", `{"message":{"items":[{"DOI":"10.123/a","title":["Paper"],"abstract":"Text"}]}}`, "Abstract"},
		{"Wikipedia", "en.wikipedia.org", `{"query":{"pages":[{"pageid":123,"title":"Topic","extract":"Text"}]}}`, "Introduction"},
		{"News", "news.google.com", `<rss><channel><item><title>News</title><link>https://news.google.com/article</link></item></channel></rss>`, "Title only"},
	} {
		client := &http.Client{Transport: researchTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host != tc.host || r.URL.Scheme != "https" || r.URL.Query().Has("other") || (r.Header.Get("X-Subscription-Token") != "") != (tc.k == "Brave") {
				t.Fatal("outbound request", tc.k)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.raw))}, nil
		})}
		items, err := searchProvider(context.Background(), client, tc.k, "example&other=1", "fixture")
		if err != nil || len(items) != 1 || items[0].Kind != tc.kind || strings.Contains(items[0].Text, "<") {
			t.Fatal(tc.k, items, err)
		}
	}
}

func TestResearchConstraints(t *testing.T) {
	for _, raw := range []string{"http://example.com", "https://localhost", "https://127.0.0.1", "https://example.com@private.local", "javascript:alert(1)", "https://foo.org:9000/path"} {
		if sourceHost(raw) != "" {
			t.Fatal(raw)
		}
	}
	for _, picks := range [][]int{nil, {-1}, {0, 0}, {20}, {1, 2, 3, 4, 5}} {
		if (researchSelection{"88c7d485-aaa1-4c4b-b22b-46f8369dbd65", picks}).valid() {
			t.Fatal(picks)
		}
	}
}
