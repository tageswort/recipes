package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestHostedModelWritesIntentions(t *testing.T) {
	texts := []string{
		"Para sa mga kapatid natin sa Gaza, nawa makatagpo sila ng kanlungan at pag-asa.",
		"Para sa mga nasalanta ng baha, nawa makatanggap sila ng tulong at pagdamay.",
		"Para sa mga lumikas, nawa makahanap sila ng ligtas na tahanan sa lalong madaling panahon.",
	}
	stop := "end_turn"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		for _, keyword := range []string{"minItems", "maxItems", "maxLength", "temperature"} {
			if strings.Contains(string(body), `"`+keyword+`"`) {
				t.Errorf("the request holds %s, which the service refuses", keyword)
			}
		}
		if r.URL.Path != "/v1/messages" || r.Header.Get("Authorization")+r.Header.Get("X-Api-Key") == "" || !strings.Contains(string(body), "Tagalog") {
			t.Errorf("unexpected request to %s: %s", r.URL.Path, body)
		}
		world := []map[string]string{}
		for i, text := range texts {
			world = append(world, map[string]string{"source": fmt.Sprintf("g%d", i+1), "text": text})
		}
		answer, _ := json.Marshal(map[string]any{"world": world})
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-haiku-5-5", "stop_reason": stop,
			"content": []map[string]string{{"type": "thinking", "thinking": "", "signature": "s"}, {"type": "text", "text": string(answer)}},
			"usage":   map[string]int{"input_tokens": 1, "output_tokens": 1},
		})
	}))
	defer server.Close()
	t.Setenv("ANTHROPIC_BASE_URL", server.URL)
	t.Setenv("ANTHROPIC_API_KEY", "test-key")

	news := []newsItem{{ID: "g1", Title: "One"}, {ID: "g2", Title: "Two"}, {ID: "g3", Title: "Three"}}
	drafted, err := draftIntentions("fil", news, nil)
	if err != nil || len(drafted.World) != 2 || drafted.World[0].Text != texts[0] || drafted.World[1].Source.Title != "Two" {
		t.Errorf("expected the first two drafts, got %+v, %v", drafted.World, err)
	}

	stop = "refusal"
	if _, err := draftIntentions("fil", news, nil); err == nil || !strings.Contains(err.Error(), "refusal") {
		t.Errorf("a refusal should be reported, got %v", err)
	}
}

func TestLocalModelKeepsItsLanguages(t *testing.T) {
	asked := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Path
		http.Error(w, "{}", http.StatusBadRequest)
	}))
	defer server.Close()
	t.Setenv("ANTHROPIC_BASE_URL", server.URL)
	t.Setenv("QWEN_BASE_URL", server.URL)
	t.Setenv("ANTHROPIC_API_KEY", "test-key")
	for language, expected := range map[string]string{
		"de": "/v1/chat/completions", "en": "/v1/chat/completions", "fr": "/v1/chat/completions", "id": "/v1/chat/completions", "pt": "/v1/chat/completions",
		"es": "/v1/messages", "fil": "/v1/messages", "it": "/v1/messages", "nl": "/v1/messages",
	} {
		if draftIntentions(language, []newsItem{{ID: "g1"}}, nil); asked != expected {
			t.Errorf("%s went to %s", language, asked)
		}
	}
}

func TestNothingIsPublishedWithoutTheCheck(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "")
	dir := t.TempDir()
	err := runIntentions(intentionTarget{dir: dir, date: "2026-12-27", feeds: "../../news-feeds.json"})
	if entries, _ := os.ReadDir(dir); err == nil || !strings.Contains(err.Error(), "ANTHROPIC_API_KEY") || len(entries) != 0 {
		t.Errorf("expected an error and no files, got %v and %v", err, entries)
	}
}
