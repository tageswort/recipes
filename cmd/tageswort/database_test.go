package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// testDatabase connects to a disposable database that holds the Verse seed. These tests
// replace its themes, so they never use DATABASE_URL.
func testDatabase(t *testing.T) *pgx.Conn {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to a disposable database with the Verse seed")
	}
	db, err := pgx.Connect(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close(context.Background()) })
	return db
}

// importThemes runs themes/import.sql on a copy of the theme list that change can alter.
func importThemes(t *testing.T, change func(string) string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "themes"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"en.csv", "import.sql"} {
		content, err := os.ReadFile(filepath.Join("../../themes", name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "en.csv" && change != nil {
			changed := change(string(content))
			if changed == string(content) {
				t.Fatal("the change to the theme list had no effect")
			}
			content = []byte(changed)
		}
		if err := os.WriteFile(filepath.Join(dir, "themes", name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	command := exec.Command("psql", os.Getenv("TEST_DATABASE_URL"), "-X", "-q", "-v", "ON_ERROR_STOP=1", "-f", "themes/import.sql")
	command.Dir = dir
	output, err := command.CombinedOutput()
	return string(output), err
}

func TestThemeImport(t *testing.T) {
	db := testDatabase(t)
	if output, err := importThemes(t, nil); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	pool := func() (count int, sum string) {
		err := db.QueryRow(context.Background(), `SELECT count(*), md5(string_agg(t::text, '|' ORDER BY t::text)) FROM verse.verse_themes t`).Scan(&count, &sum)
		if err != nil {
			t.Fatal(err)
		}
		return count, sum
	}
	count, sum := pool()
	if count == 0 {
		t.Fatal("the pool is empty")
	}
	// Psalm 23 has six verses, so a passage to verse 9 shows the same words as one to verse 6.
	line := func(content, start string) string {
		for _, line := range strings.Split(content, "\n") {
			if strings.HasPrefix(line, start) {
				return line
			}
		}
		t.Fatalf("no row %s", start)
		return ""
	}
	for name, test := range map[string]struct {
		change  func(string) string
		problem string
	}{
		"a passage past the end of its chapter": {func(content string) string {
			var text string
			if err := db.QueryRow(context.Background(), `SELECT text FROM verse.bible_verses WHERE edition_id = 'eng-web-c' AND book = 'PSA' AND chapter = 23 AND verse = 6`).Scan(&text); err != nil {
				t.Fatal(err)
			}
			return content + `yes,Psalm 23:6-9,hope,"` + strings.ReplaceAll(text, `"`, `""`) + "\",eng-web-c,PSA,23,6,9\n"
		}, "Psalm 23:6-9 names verses the edition doesn't have"},
		"an approved row without a reference and with other words": {func(content string) string {
			row := line(content, "yes,Psalm 23:4,")
			return strings.Replace(content, row, strings.Replace(strings.Replace(row, "Psalm 23:4", "", 1), "I will fear no evil", "I will fear", 1), 1)
		}, "(no reference) is approved without a reference"},
		"other words": {func(content string) string { return strings.Replace(content, "I will fear no evil", "I will fear", 1) }, "Psalm 23:4 differs from the Bible edition"},
	} {
		output, err := importThemes(t, test.change)
		if err == nil || !strings.Contains(output, test.problem) {
			t.Errorf("%s: got %v\n%s", name, err, output)
		}
		if after, afterSum := pool(); after != count || afterSum != sum {
			t.Errorf("%s: the failed import changed the pool", name)
		}
	}
}

func TestFreshVersesReachTheShortlist(t *testing.T) {
	db := testDatabase(t)
	ctx := context.Background()
	if output, err := importThemes(t, nil); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	if _, err := db.Exec(ctx, "BEGIN"); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, "ROLLBACK")
	const date = "2027-06-15"
	nz := audience{Calendar: "nz", Language: "en"}
	shortlist, err := readCandidates(ctx, db, date, nz, nil, true)
	if err != nil || len(shortlist) != 24 {
		t.Fatalf("got %d candidates, %v", len(shortlist), err)
	}
	// The verses that would fill the whole shortlist were all used in the last two weeks or are planned soon.
	for i, verse := range shortlist {
		if _, err := db.Exec(ctx, `INSERT INTO verse.daily_reflections (profile, civil_date, language, edition_id, book, chapter, verse, last_verse, verse_text, why)
			VALUES ('nz', $1::text::date - 12 + $2::int, 'en', $3, $4, $5, $6, nullif($7::int, 0), 'text', 'why')`,
			date, i, verse.EditionID, verse.Book, verse.Chapter, verse.Verse, verse.LastVerse); err != nil {
			t.Fatal(err)
		}
	}
	daily, err := readCandidates(ctx, db, date, nz, nil, true)
	if err != nil || len(daily) != 24 || daily[0].Recent || daily[23].Recent {
		t.Errorf("the daily shortlist should start with fresh verses, got %+v, %v", daily[:min(1, len(daily))], err)
	}
	planning, err := readCandidates(ctx, db, date, nz, nil, false)
	if err != nil || len(planning) != 24 || !planning[0].Recent {
		t.Errorf("planning keeps its own order, got %v", err)
	}
}
