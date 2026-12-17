package main

import (
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"
)

func TestWritePublication(t *testing.T) {
	dir := t.TempDir()
	result := publication{
		serviceDay: serviceDay{Date: "2027-01-03", audience: audience{Calendar: "nz", Tradition: "roman-catholic", Language: "en"}, Liturgy: liturgy{Events: json.RawMessage("[]")}},
		Reflection: reflection{editionVerse: editionVerse{Reference: "Galatians 6:2", Text: "Bear one another's burdens."}, Translation: "Edition", Why: "First."},
	}
	for _, why := range []string{"First.", "Second."} {
		result.Reflection.Why = why
		if err := writePublication(dir, result); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(filepath.Join(dir, "nz", "en"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "2027-01-03.json" {
		t.Fatalf("got files %v", entries)
	}
	content, err := os.ReadFile(filepath.Join(dir, "nz", "en", "2027-01-03.json"))
	if err != nil {
		t.Fatal(err)
	}
	// The website reads these fields.
	var page struct {
		Language   string
		Reflection struct{ Text, Reference, Translation, Why string }
	}
	if err := json.Unmarshal(content, &page); err != nil {
		t.Fatal(err)
	}
	if page.Language != "en" || page.Reflection.Why != "Second." || page.Reflection.Reference != "Galatians 6:2" || page.Reflection.Translation != "Edition" {
		t.Errorf("got %+v", page)
	}

	result.Calendar = "../../outside"
	if err := writePublication(dir, result); err == nil {
		t.Error("a calendar name left the directory")
	}
}

func TestPreferFresh(t *testing.T) {
	recent, fresh := candidate{ID: "recent", Recent: true}, candidate{ID: "fresh"}
	if got := preferFresh([]candidate{recent, fresh}); len(got) != 1 || got[0].ID != "fresh" {
		t.Errorf("got %v", got)
	}
	if got := preferFresh([]candidate{recent}); len(got) != 1 {
		t.Error("a small pool must still offer a verse")
	}
}

func TestPublishTarget(t *testing.T) {
	valid := []publishTarget{{days: 1}, {dir: "out", days: 31, allCalendars: true}}
	for _, target := range valid {
		if err := target.validate(false); err != nil {
			t.Errorf("%+v: %v", target, err)
		}
	}
	invalid := []publishTarget{{days: 2}, {days: 1, allCalendars: true}, {dir: "out", days: 0}, {dir: "out", days: 32}}
	for _, target := range invalid {
		if target.validate(false) == nil {
			t.Errorf("%+v was accepted", target)
		}
	}
	if (publishTarget{dir: "out", days: 1}).validate(true) == nil {
		t.Error("-plan was accepted with -publish")
	}
}

func TestSelectionSchemaPairsThemesWithTheirVerse(t *testing.T) {
	pool := []candidate{{ID: "a", Themes: []string{"hope", "rest"}}, {ID: "b", Themes: []string{"peace"}}}
	content, err := json.Marshal(selectionSchema(pool))
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		AnyOf []struct {
			Properties struct {
				CandidateID struct{ Const string } `json:"candidate_id"`
				Theme       struct{ Enum []string }
			}
		}
	}
	if err := json.Unmarshal(content, &schema); err != nil {
		t.Fatal(err)
	}
	if len(schema.AnyOf) != len(pool) {
		t.Fatalf("got %d choices", len(schema.AnyOf))
	}
	for i, choice := range schema.AnyOf {
		if choice.Properties.CandidateID.Const != pool[i].ID || !slices.Equal(choice.Properties.Theme.Enum, pool[i].Themes) {
			t.Errorf("choice %d is %+v", i, choice)
		}
	}
}

func TestFormatReference(t *testing.T) {
	for expected, passage := range map[string]editionVerse{
		"Isaiah 9:2":           {Book: "ISA", Chapter: 9, Verse: 2},
		"1 Corinthians 13:4-7": {Book: "1CO", Chapter: 13, Verse: 4, LastVerse: 7},
	} {
		if got := formatReference(passage); got != expected {
			t.Errorf("got %s, expected %s", got, expected)
		}
	}
}

// Bible verses can end in the middle of a sentence. The list joins those into one passage.
func TestThemeListHasCompleteSentences(t *testing.T) {
	file, err := os.Open("../../themes/en.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	rows, err := csv.NewReader(file).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	complete := regexp.MustCompile(`^[“‘]?[A-Z].*[.!?][”’\x{00A0}]*$`)
	for _, row := range rows[1:] {
		number := func(column int) int {
			value, _ := strconv.Atoi(row[column])
			return value
		}
		if reference := formatReference(editionVerse{Book: row[5], Chapter: number(6), Verse: number(7), LastVerse: number(8)}); row[1] != reference {
			t.Errorf("the row for %s points to %s", row[1], reference)
		}
		if !complete.MatchString(row[3]) {
			t.Errorf("%s isn't a complete sentence: %s", row[1], row[3])
		}
	}
}
