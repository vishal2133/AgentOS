package main

import (
	"agentos.local/api/internal/db"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"
)

type webSource struct {
	Title     string `json:"title"`
	Link      string `json:"link"`
	Publisher string `json:"publisher"`
	Text      string `json:"text"`
	Date      string `json:"date,omitempty"`
	Kind      string `json:"kind"`
}
type researchSelection struct {
	ID    string `json:"id"`
	Picks []int  `json:"picks"`
}

func (s researchSelection) valid() bool {
	if !validWorkflowID(s.ID) || len(s.Picks) < 1 || len(s.Picks) > 4 {
		return false
	}
	seen := map[int]bool{}
	for _, n := range s.Picks {
		if n < 0 || n >= 20 || seen[n] {
			return false
		}
		seen[n] = true
	}
	return true
}

var markup = regexp.MustCompile("<[^>]*>")

func cleanSource(s string, n int) string {
	s = strings.Join(strings.Fields(html.UnescapeString(markup.ReplaceAllString(s, " "))), " ")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	chars := []rune(s)
	return string(chars[:min(len(chars), n)])
}

var publicHost = regexp.MustCompile(`^[a-zA-Z0-9.-]+[.][a-zA-Z]{2,}$`)

func sourceHost(link string) string {
	u, err := url.Parse(link)
	if err != nil || len(link) > 2048 || u.Scheme != "https" || u.User != nil || u.Port() != "" || !publicHost.MatchString(u.Hostname()) || net.ParseIP(u.Hostname()) != nil || strings.ContainsAny(link, "<>\\\r\n") {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	for _, suffix := range []string{".localhost", ".internal", ".local", ".lan", ".home", ".test"} {
		if strings.HasSuffix(host, suffix) {
			return ""
		}
	}
	return host
}

// Only fixed provider endpoints receive the typed query. Never fetch a result URL.
func searchProvider(ctx context.Context, client *http.Client, kind, query, key string) ([]webSource, error) {
	q := url.QueryEscape(query)
	target := map[string]string{
		"India News": "https://news.google.com/rss/search?hl=en-IN&gl=IN&ceid=IN:en&q=" + q,
		"Remotive":   "https://remotive.com/api/remote-jobs?limit=12&search=" + q,
		"Europe PMC": "https://www.ebi.ac.uk/europepmc/webservices/rest/search?format=json&resultType=core&pageSize=4&query=" + q,
		"Wikipedia":  "https://en.wikipedia.org/w/api.php?action=query&format=json&formatversion=2&generator=search&gsrlimit=4&prop=extracts&exintro=1&explaintext=1&exchars=900&exlimit=4&gsrsearch=" + q,
		"News":       "https://news.google.com/rss/search?hl=en-US&gl=US&ceid=US:en&q=" + q,
		"Crossref":   "https://api.crossref.org/works?rows=4&filter=has-abstract:true&select=title,DOI,abstract,publisher,issued&query.bibliographic=" + q,
		"Brave":      "https://api.search.brave.com/res/v1/web/search?count=4&q=" + q,
	}[kind]
	req, err := http.NewRequestWithContext(ctx, "GET", target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "AgentOS/1.0 (local research client)")
	if kind == "Brave" {
		req.Header.Set("X-Subscription-Token", key)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, errors.New("provider unavailable")
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1024*1024+1))
	if err != nil || len(raw) > 1024*1024 {
		return nil, errors.New("oversized response")
	}
	var out []webSource
	add := func(title, link, publisher, text, date, format string) {
		host := sourceHost(link)
		title = cleanSource(title, 180)
		text = cleanSource(text, 850)
		if host == "" || title == "" || len(out) >= 12 || (len(out) >= 4 && kind != "Remotive" && kind != "India News") {
			return
		}
		if publisher == "" {
			publisher = host
		}
		if text == "" {
			format = "Title only"
		}
		out = append(out, webSource{title, link, cleanSource(publisher, 90), text, cleanSource(date, 50), format})
	}
	switch kind {
	case "Wikipedia":
		var data struct {
			Query struct {
				Pages []struct {
					Title, Extract string
					PageID         int
				}
			}
		}
		if err = json.Unmarshal(raw, &data); err == nil {
			for _, v := range data.Query.Pages {
				if v.PageID > 0 {
					add(v.Title, fmt.Sprintf("https://en.wikipedia.org/?curid=%d", v.PageID), "Wikipedia", v.Extract, "", "Introduction")
				}
			}
		}
	case "Europe PMC":
		var data struct {
			ResultList struct {
				Result []struct{ Title, AbstractText, JournalTitle, FirstPublicationDate, DOI string }
			}
		}
		if err = json.Unmarshal(raw, &data); err == nil {
			for _, v := range data.ResultList.Result {
				if strings.HasPrefix(v.DOI, "10.") && v.AbstractText != "" {
					add(v.Title, "https://doi.org/"+v.DOI, v.JournalTitle, v.AbstractText, v.FirstPublicationDate, "Abstract")
				}
			}
		}
	case "Crossref":
		var data struct {
			Message struct {
				Items []struct {
					Title                    []string
					DOI, Publisher, Abstract string
					Issued                   struct {
						Parts [][]int `json:"date-parts"`
					}
				}
			}
		}
		if err = json.Unmarshal(raw, &data); err == nil {
			for _, v := range data.Message.Items {
				if len(v.Title) > 0 && strings.HasPrefix(v.DOI, "10.") {
					date := ""
					if len(v.Issued.Parts) > 0 && len(v.Issued.Parts[0]) > 0 {
						date = fmt.Sprint(v.Issued.Parts[0][0])
					}
					add(v.Title[0], "https://doi.org/"+v.DOI, v.Publisher, v.Abstract, date, "Abstract")
				}
			}
		}
	case "Remotive":
		var data struct {
			Jobs []struct {
				Title, URL, Description string
				Company                 string `json:"company_name"`
				Location                string `json:"candidate_required_location"`
				Date                    string `json:"publication_date"`
			}
		}
		if err = json.Unmarshal(raw, &data); err == nil {
			for _, v := range data.Jobs {
				if strings.HasPrefix(v.URL, "https://remotive.com/remote-jobs/") {
					add(v.Title+" - "+v.Company, v.URL, "Remotive", "Location: "+v.Location+". "+v.Description, v.Date, "Job listing")
				}
			}
		}
	case "News", "India News":
		var data struct {
			Items []struct {
				Title  string `xml:"title"`
				Link   string `xml:"link"`
				Date   string `xml:"pubDate"`
				Source string `xml:"source"`
			} `xml:"channel>item"`
		}
		if err = xml.Unmarshal(raw, &data); err == nil {
			for _, v := range data.Items {
				if sourceHost(v.Link) == "news.google.com" {
					add(v.Title, v.Link, v.Source, "", v.Date, "Headline")
				}
			}
		}
	case "Brave":
		var data struct {
			Web struct {
				Results []struct{ Title, URL, Description, Age string }
			}
		}
		if err = json.Unmarshal(raw, &data); err == nil {
			for _, v := range data.Web.Results {
				add(v.Title, v.URL, "", v.Description, v.Age, "Snippet")
			}
		}
	}
	return out, err
}

func publicSearch(ctx context.Context, query string) ([]webSource, []string) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	providers := []string{"Wikipedia", "Crossref", "Europe PMC", "News"}
	key := os.Getenv("BRAVE_SEARCH_API_KEY")
	if key != "" {
		providers = append([]string{"Brave"}, providers...)
	}
	type result struct {
		kind  string
		items []webSource
		err   error
	}
	ch := make(chan result, len(providers))
	for _, provider := range providers {
		go func(k string) { items, err := searchProvider(ctx, client, k, query, key); ch <- result{k, items, err} }(provider)
	}
	groups := map[string][]webSource{}
	failed := []string{}
	for range providers {
		r := <-ch
		if r.err != nil {
			failed = append(failed, r.kind)
		} else {
			groups[r.kind] = r.items
		}
	}
	sources := []webSource{}
	seen := map[string]bool{}
	for i := 0; i < 4; i++ {
		for _, k := range providers {
			if i < len(groups[k]) {
				v := groups[k][i]
				if !seen[v.Link] {
					seen[v.Link] = true
					sources = append(sources, v)
				}
			}
		}
	}
	return sources, failed
}

func (a *authAPI) research(w http.ResponseWriter, r *http.Request, p principal) {
	agent, ok := agentID(w, r)
	if !ok {
		return
	}
	var in struct{ Query string }
	if !decodeBounded(w, r, &in, 2048) {
		return
	}
	in.Query = strings.TrimSpace(in.Query)
	if len(in.Query) < 2 || len(in.Query) > 300 || strings.IndexFunc(in.Query, unicode.IsControl) >= 0 {
		reject(w, 400)
		return
	}
	ctx := r.Context()
	var id string
	err := pgx.BeginFunc(ctx, a.store, func(tx pgx.Tx) error {
		var locked pgtype.UUID
		if err := tx.QueryRow(ctx, "SELECT id FROM agents WHERE user_id=$1 AND id=$2 AND archived_at IS NULL FOR UPDATE", p.owner, agent).Scan(&locked); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM research_searches WHERE created_at<now()-interval '30 minutes'"); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `INSERT INTO research_searches(agent_id) SELECT $1 WHERE
 (SELECT count(*) FROM research_searches WHERE agent_id=$1 AND created_at>now()-interval '1 minute')<6 RETURNING id::text`, agent).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errKeyConflict
		}
		if err != nil {
			return err
		}
		return auditSecurity(ctx, db.New(tx), p, "research.search", map[string]any{"agent_id": agent.String(), "search_id": id})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		reject(w, 404)
		return
	}
	if errors.Is(err, errKeyConflict) {
		reject(w, 429)
		return
	}
	if err != nil {
		reject(w, 503)
		return
	}
	items, failed := publicSearch(ctx, in.Query)
	raw, _ := json.Marshal(items)
	if _, err = a.store.Exec(ctx, "UPDATE research_searches SET results=$1 WHERE id=$2", raw, id); err != nil {
		reject(w, 503)
		return
	}
	respond(w, 200, map[string]any{"id": id, "items": items, "failed": failed})
}

func loadResearch(ctx context.Context, tx pgx.Tx, agent pgtype.UUID, s researchSelection) (json.RawMessage, error) {
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT results FROM research_searches WHERE agent_id=$1 AND id=$2 AND created_at>now()-interval '30 minutes' AND results IS NOT NULL`, agent, s.ID).Scan(&raw)
	if err != nil {
		return nil, err
	}
	var all, chosen []webSource
	if err = json.Unmarshal(raw, &all); err != nil {
		return nil, err
	}
	for _, i := range s.Picks {
		if i >= len(all) {
			return nil, pgx.ErrNoRows
		}
		chosen = append(chosen, all[i])
	}
	return json.Marshal(chosen)
}
