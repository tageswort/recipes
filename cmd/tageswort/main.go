package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/text/language"
)

type audience struct {
	Calendar  string `json:"calendar"`
	Country   string `json:"country,omitempty"`
	Tradition string `json:"tradition"`
	Language  string `json:"language"`
}

type editionVerse struct {
	EditionID string `json:"-"`
	Book      string `json:"book"`
	Chapter   int    `json:"chapter"`
	Verse     int    `json:"verse"`
	Reference string `json:"reference"`
	Text      string `json:"text"`
}

type candidate struct {
	editionVerse
	ID     string   `json:"id"`
	Themes []string `json:"themes"`
}

type liturgy struct {
	Season       string          `json:"season,omitempty"`
	SundayCycle  string          `json:"sunday_cycle,omitempty"`
	WeekdayCycle string          `json:"weekday_cycle,omitempty"`
	Events       json.RawMessage `json:"events"`
	Coverage     string          `json:"coverage"`
	Source       string          `json:"source"`
}

type reflection struct {
	editionVerse
	Translation string `json:"translation"`
	Why         string `json:"why"`
}

type publication struct {
	Date string `json:"date"`
	audience
	Liturgy    liturgy    `json:"liturgy"`
	Reflection reflection `json:"reflection"`
}

func main() {
	date := flag.String("date", "", "civil date (YYYY-MM-DD)")
	var settings audience
	flag.StringVar(&settings.Calendar, "calendar", "", "explicit calendar profile, including regional variants")
	flag.StringVar(&settings.Country, "country", "", "two-letter country code (default NZ)")
	flag.StringVar(&settings.Tradition, "tradition", "", "Christian tradition (default roman-catholic)")
	flag.StringVar(&settings.Language, "language", "en", "reflection language")
	newsFile := flag.String("news", "", "private file containing a JSON array of news summaries")
	flag.Parse()
	log.SetFlags(0)

	if err := run(*date, settings, *newsFile); err != nil {
		log.Fatal(err)
	}
}

func run(date string, settings audience, newsFile string) error {
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		return fmt.Errorf("give -date as YYYY-MM-DD")
	}
	tag, err := language.Parse(strings.TrimSpace(settings.Language))
	if err != nil {
		return fmt.Errorf("give -language as a language tag such as en or de")
	}
	settings.Language = tag.String()
	settings.Country = strings.ToUpper(strings.TrimSpace(settings.Country))
	settings.Tradition = strings.ToLower(strings.TrimSpace(settings.Tradition))
	if settings.Calendar == "" {
		if settings.Country == "" {
			settings.Country = "NZ"
		}
		if settings.Tradition == "" {
			settings.Tradition = "roman-catholic"
		}
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return fmt.Errorf("set DATABASE_URL for the Verse database")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db, err := pgx.Connect(ctx, dsn)
	if err != nil {
		// Connection errors can contain the connection string.
		return fmt.Errorf("could not connect to the configured PostgreSQL database")
	}
	defer db.Close(context.Background())

	settings, err = resolveAudience(ctx, db, settings)
	if err != nil {
		return err
	}
	day, err := readLiturgy(ctx, db, date, settings.Calendar)
	if err != nil {
		return err
	}
	pick, err := readReflection(ctx, db, date, settings)
	if errors.Is(err, pgx.ErrNoRows) {
		pick, err = chooseReflection(ctx, db, date, settings, day, newsFile)
	}
	if err != nil {
		return err
	}

	result := publication{Date: date, audience: settings, Liturgy: day, Reflection: pick}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(result)
}

func chooseReflection(ctx context.Context, db *pgx.Conn, date string, settings audience, day liturgy, newsFile string) (reflection, error) {
	pool, err := readCandidates(ctx, db, date, settings)
	if err != nil {
		return reflection{}, err
	}
	if len(pool) == 0 {
		return reflection{}, fmt.Errorf("calendar %s has no approved tagged verses for language %s", settings.Calendar, settings.Language)
	}
	var news []string
	if newsFile != "" {
		content, err := os.ReadFile(newsFile)
		if err != nil {
			return reflection{}, fmt.Errorf("read private news input: %w", err)
		}
		if err := json.Unmarshal(content, &news); err != nil {
			return reflection{}, fmt.Errorf("news input must be a JSON array of strings")
		}
	}
	selected, err := askQwen(ctx, date, settings, day, news, pool)
	if err != nil {
		return reflection{}, err
	}
	verse, err := validateSelection(selected, pool)
	if err != nil {
		return reflection{}, err
	}
	why := strings.Join(strings.Fields(selected.Theme), " ")
	base, _ := language.Make(settings.Language).Base()
	if base.String() == "en" {
		why = "A reflection on " + strings.TrimSuffix(why, ".") + "."
	}
	if err := saveReflection(ctx, db, date, settings, verse, why); err != nil {
		return reflection{}, err
	}
	return readReflection(ctx, db, date, settings)
}
