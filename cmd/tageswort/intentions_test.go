package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseFeed(t *testing.T) {
	rss := `<?xml version="1.0" encoding="UTF-8"?><rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/"><channel>
<item><title>Storms &amp; floods</title><link>https://example.org/a</link><description><![CDATA[<p>People need <b>help</b>.</p>]]></description><pubDate>Thu, 17 Dec 2026 08:00:00 +0100</pubDate></item>
<item><title>No link</title></item></channel></rss>`
	atom := `<feed xmlns="http://www.w3.org/2005/Atom"><entry><title>Peace talks</title><link rel="alternate" href="https://example.org/b"/><summary>Leaders meet.</summary><updated>2026-12-16T10:00:00Z</updated></entry></feed>`
	rdf := `<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns="http://purl.org/rss/1.0/" xmlns:dc="http://purl.org/dc/elements/1.1/"><item><title>Harvest</title><link>https://example.org/c</link><dc:date>2026-12-15T09:00:00+01:00</dc:date></item></rdf:RDF>`
	for name, test := range map[string]struct {
		feed, title, link, summary string
	}{
		"rss":  {rss, "Storms & floods", "https://example.org/a", "People need help ."},
		"atom": {atom, "Peace talks", "https://example.org/b", "Leaders meet."},
		"rdf":  {rdf, "Harvest", "https://example.org/c", ""},
	} {
		items, err := parseFeed(strings.NewReader(test.feed), "Outlet")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(items) != 1 || items[0].Title != test.title || items[0].Link != test.link || items[0].Summary != test.summary || items[0].Published.IsZero() {
			t.Errorf("%s: got %+v", name, items)
		}
	}
}

func TestOldNewsIsLeftOut(t *testing.T) {
	reader := newsReader{cache: map[string][]newsItem{"feed": {
		{Title: "This week", Published: time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)},
		{Title: "Last month", Published: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)},
		{Title: "Undated"},
	}}, since: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC), now: time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)}
	items, err := reader.items([]feedSource{{URL: "feed"}}, "g", 5)
	if err != nil || len(items) != 2 || items[0].ID != "g1" || items[1].Title != "Undated" {
		t.Errorf("got %+v", items)
	}
}

func TestAcceptableIntention(t *testing.T) {
	prefixes := intentionOpenings["id"].prefixes
	good := "Bagi saudara-saudari kita yang terdampak banjir, semoga mereka mendapat pertolongan dan penghiburan."
	for text, expected := range map[string]bool{
		good: true,
		"Untuk para korban gempa bumi, semoga Tuhan memberikan kekuatan dan penghiburan bagi mereka.": true,
		"Bagi para korban.": false,
		"Bagi 120 korban gempa bumi, semoga Tuhan memberikan kekuatan dan penghiburan bagi mereka.": false,
		"Semoga Tuhan memberikan kekuatan dan penghiburan bagi para korban gempa bumi di sana.":     false,
		good + " Lihat https://example.org": false,
	} {
		if acceptableIntention(text, prefixes) != expected {
			t.Errorf("%q: expected %v", text, expected)
		}
	}
}

func TestEveryLanguageHasAnIntentionForm(t *testing.T) {
	for _, language := range []string{"de", "en", "es", "fil", "fr", "id", "it", "nl", "pt"} {
		if _, ok := intentionOpenings[language]; !ok || languageNames[language] == "" {
			t.Errorf("no intention form for %s", language)
		}
	}
}

// newsServer answers as two feeds and as the model. A feed or the drafts can be made to fail.
type newsServer struct {
	brokenFeed, badDrafts bool
	category              string
	// What the check answers for each section: a reason, or nothing for no answer at all.
	verdicts map[string]string
	asked    int
}

func (server *newsServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		if server.brokenFeed && r.URL.Path == "/regional" {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		fmt.Fprintf(w, `<rss version="2.0"><channel><item><title>Flood %s</title><link>https://example.org%s</link><pubDate>%s</pubDate></item></channel></rss>`,
			r.URL.Path, r.URL.Path, time.Now().Format(time.RFC1123Z))
		return
	}
	if r.URL.Path == "/v1/messages" {
		server.check(w, r)
		return
	}
	var request struct {
		Messages []struct {
			Content string `json:"content"`
		} `json:"messages"`
	}
	json.NewDecoder(r.Body).Decode(&request)
	answer := map[string]any{}
	if input := request.Messages[len(request.Messages)-1].Content; strings.Contains(input, `"news"`) {
		id, category := "g1", "disaster"
		if strings.Contains(input, `"r1"`) {
			id, category = "r1", server.category
		}
		answer["items"] = []map[string]any{{"id": id, "category": category, "local": true}}
	} else {
		text := "For people who lost their homes in the flood, that they may find help and hope."
		if server.badDrafts {
			text = "Too short"
		}
		if strings.Contains(input, `"g1"`) {
			answer["world"] = []map[string]string{{"source": "g1", "text": text}}
		}
		if strings.Contains(input, `"r1"`) {
			answer["needs"] = []map[string]string{{"source": "r1", "text": text}}
		}
	}
	content, _ := json.Marshal(answer)
	json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"finish_reason": "stop", "message": map[string]string{"content": string(content)}}}})
}

// check answers as the hosted model that reads the drafts.
func (server *newsServer) check(w http.ResponseWriter, r *http.Request) {
	server.asked++
	if server.verdicts == nil {
		http.Error(w, `{"type":"error","error":{"type":"invalid_request_error","message":"no credit"}}`, http.StatusBadRequest)
		return
	}
	body, _ := io.ReadAll(r.Body)
	verdicts := []map[string]string{}
	for section, reason := range server.verdicts {
		if strings.Contains(string(body), section+"1") {
			verdicts = append(verdicts, map[string]string{"id": section + "1", "reason": reason, "why": "Because."})
		}
	}
	answer, _ := json.Marshal(map[string]any{"verdicts": verdicts})
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-haiku-5-5", "stop_reason": "end_turn",
		"content": []map[string]string{{"type": "text", "text": string(answer)}}, "usage": map[string]int{"input_tokens": 1, "output_tokens": 1}})
}

var bothAccepted = map[string]string{"world": "none", "needs": "none"}

// newsRun publishes the intentions of one calendar and language with a stand-in for feeds and models.
func newsRun(t *testing.T, handler *newsServer) (run func() error, read func() intentionFile, dir string) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	t.Setenv("QWEN_BASE_URL", server.URL)
	t.Setenv("ANTHROPIC_BASE_URL", server.URL)
	t.Setenv("ANTHROPIC_API_KEY", "test-key")
	dir = t.TempDir()
	feeds := filepath.Join(dir, "feeds.json")
	config := fmt.Sprintf(`{"global":{"en":[{"outlet":"World","url":"%[1]s/global"}]},"regional":{"nz":[{"outlet":"Home","url":"%[1]s/regional"}]}}`, server.URL)
	if err := os.WriteFile(feeds, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	sunday := time.Now()
	for sunday.Weekday() != time.Sunday {
		sunday = sunday.AddDate(0, 0, 1)
	}
	target := intentionTarget{dir: dir, date: sunday.Format(time.DateOnly), feeds: feeds}
	like := intentionFile{Calendar: "nz", Language: "en", Date: target.date}
	return func() error { return runIntentions(target) }, func() intentionFile { return readIntentions(dir, like) }, dir
}

func TestOnlyAcceptedDraftsArePublished(t *testing.T) {
	handler := &newsServer{category: "disaster", verdicts: map[string]string{"world": "none", "needs": "saints"}}
	run, read, _ := newsRun(t, handler)
	if err := run(); err != nil {
		t.Errorf("a rejected draft isn't a failure: %v", err)
	}
	if got := read(); len(got.World) != 1 || len(got.Needs) != 0 || got.Sections["needs"].Outcome != outcomeRefused || !got.Sections["world"].Checked {
		t.Errorf("got %+v", got)
	}

	// Later news brings nothing better, so the accepted draft stays.
	handler.verdicts = map[string]string{"world": "report", "needs": "none"}
	if err := run(); err != nil {
		t.Error(err)
	}
	if got := read(); len(got.World) != 1 || got.Sections["world"].Outcome != outcomeEarlier || len(got.Needs) != 1 || got.Sections["needs"].Outcome != outcomeNew {
		t.Errorf("got %+v", got)
	}
}

// A file from before the check held drafts that may not stay. When a run has nothing to put
// in their place, the file must not stay public as it was.
func TestUncheckedDraftsAreWithdrawn(t *testing.T) {
	for name, handler := range map[string]*newsServer{
		"every new draft is rejected": {category: "disaster", verdicts: map[string]string{"world": "saints", "needs": "person"}},
		"the check fails":             {category: "disaster"},
	} {
		run, read, dir := newsRun(t, handler)
		like := read()
		if like.Calendar != "" {
			t.Fatalf("expected no file yet, got %+v", like)
		}
		sunday := time.Now()
		for sunday.Weekday() != time.Sunday {
			sunday = sunday.AddDate(0, 0, 1)
		}
		date := sunday.Format(time.DateOnly)
		path := filepath.Join(dir, "nz", "en", date+".json")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		old := fmt.Sprintf(`{"format":"tageswort.intentions/1","date":%q,"calendar":"nz","language":"en",
"world":[{"text":"An old prayer that nobody checked.","source":{"outlet":"Old","title":"Old","url":"https://example.org/old"}}],"needs":[],
"sections":{"world":{"outcome":"new","generated":"2026-12-18T00:00:00Z"}}}`, date)
		if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
			t.Fatal(err)
		}
		run()
		if content, err := os.ReadFile(path); err != nil || strings.Contains(string(content), "nobody checked") {
			t.Errorf("%s: the old prayer is still public: %s %v", name, content, err)
		}
	}
}

func TestDraftsWithoutAVerdictAreNotPublished(t *testing.T) {
	handler := &newsServer{category: "disaster"}
	run, read, dir := newsRun(t, handler)
	if err := run(); err == nil || !strings.Contains(err.Error(), "check") {
		t.Errorf("the failed check wasn't reported: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "nz")); !os.IsNotExist(err) {
		t.Error("a file was published without the check")
	}
	// The check answers for one draft and forgets the other.
	handler.verdicts = map[string]string{"world": "none"}
	if err := run(); err != nil {
		t.Error(err)
	}
	if got := read(); len(got.World) != 1 || len(got.Needs) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestFailedRefreshKeepsEarlierIntentions(t *testing.T) {
	handler := &newsServer{category: "disaster", verdicts: bothAccepted}
	run, read, dir := newsRun(t, handler)

	if err := run(); err != nil {
		t.Fatal(err)
	}
	first := read()
	if len(first.World) != 1 || len(first.Needs) != 1 || first.Sections["needs"].Outcome != outcomeNew {
		t.Fatalf("got %+v", first)
	}

	handler.brokenFeed = true
	if err := run(); err == nil || !strings.Contains(err.Error(), "no feed could be read") {
		t.Errorf("the failed feed wasn't reported: %v", err)
	}
	if kept := read(); len(kept.Needs) != 1 || kept.Sections["needs"].Outcome != outcomeKept || kept.Sections["needs"].Generated != first.Generated || kept.Sections["world"].Outcome != outcomeNew {
		t.Errorf("the earlier local intention should stay with its time, got %+v", kept)
	}

	handler.brokenFeed, handler.badDrafts = false, true
	if err := run(); err == nil {
		t.Error("rejected drafts weren't reported")
	}
	if kept := read(); len(kept.World) != 1 || len(kept.Needs) != 1 {
		t.Errorf("rejected drafts replaced earlier ones: %+v", kept)
	}

	// News that holds nothing to pray for isn't a failure, and the earlier draft stays with its time.
	handler.badDrafts, handler.category = false, "sport"
	if err := run(); err != nil {
		t.Error(err)
	}
	if earlier := read(); len(earlier.Needs) != 1 || earlier.Sections["needs"] != (sectionNote{Outcome: outcomeEarlier, Generated: first.Sections["needs"].Generated, Checked: true}) {
		t.Errorf("got %+v", earlier)
	}
	if err := os.RemoveAll(filepath.Join(dir, "nz")); err != nil {
		t.Fatal(err)
	}
	if err := run(); err != nil {
		t.Error(err)
	}
	if empty := read(); len(empty.Needs) != 0 || len(empty.World) != 1 || empty.Sections["needs"].Outcome != outcomeNothing {
		t.Errorf("got %+v", empty)
	}
}

func TestLatestNewsComesFirst(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	reader := newsReader{cache: map[string][]newsItem{"feed": {
		{Title: "Undated"}, {Title: "Older", Published: now.AddDate(0, 0, -3)}, {Title: "Next year", Published: now.AddDate(1, 0, 0)}, {Title: "Newest", Published: now},
	}}, since: now.AddDate(0, 0, -10), now: now}
	items, err := reader.items([]feedSource{{URL: "feed"}}, "g", 2)
	if err != nil || len(items) != 2 || items[0].Title != "Newest" || items[1].Title != "Older" {
		t.Errorf("got %+v, %v", items, err)
	}
}
