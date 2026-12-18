package main

import (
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
	}}, since: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)}
	items := reader.items([]feedSource{{URL: "feed"}}, "g", 5)
	if len(items) != 2 || items[0].ID != "g1" || items[1].Title != "Undated" {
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
	for _, language := range []string{"de", "en", "es", "fr", "id", "it", "nl", "pt"} {
		if _, ok := intentionOpenings[language]; !ok || languageNames[language] == "" {
			t.Errorf("no intention form for %s", language)
		}
	}
}
