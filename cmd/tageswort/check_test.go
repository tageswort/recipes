package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"
)

// TestCheckWithTheRealModel asks the hosted model about drafts whose verdict is known. It costs
// a few cents, so it only runs with CHECK_LIVE=1. Run it after changing checkingPrompt.
func TestCheckWithTheRealModel(t *testing.T) {
	if os.Getenv("CHECK_LIVE") != "1" {
		t.Skip("set CHECK_LIVE=1 and ANTHROPIC_API_KEY to ask the real model")
	}
	content, err := os.ReadFile("testdata/check-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Language, Draft, Title, Summary string
		Reject                          bool
	}
	if err := json.Unmarshal(content, &cases); err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	slots := make(chan struct{}, 6)
	for i, test := range cases {
		group.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			id := fmt.Sprintf("world%d", i+1)
			rejected, err := rejections(ctx, test.Language, []checkedDraft{{ID: id, Draft: test.Draft, Report: newsItem{Title: test.Title, Summary: test.Summary}}})
			why, isRejected := rejected[id]
			if err != nil || isRejected != test.Reject {
				t.Errorf("%s %q: rejected %v (%s), error %v", test.Language, test.Draft, isRejected, why, err)
			} else {
				t.Logf("right: rejected %v (%s) %q", isRejected, why, test.Draft)
			}
		})
	}
	group.Wait()
}
