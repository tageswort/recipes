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

// editionVerse is a passage of one or more verses in a chapter.
type editionVerse struct {
	EditionID string `json:"-"`
	Book      string `json:"book"`
	Chapter   int    `json:"chapter"`
	Verse     int    `json:"verse"`
	LastVerse int    `json:"last_verse,omitempty"`
	Reference string `json:"reference"`
	Text      string `json:"text"`
}

type candidate struct {
	editionVerse
	ID          string   `json:"id"`
	Themes      []string `json:"themes"`
	Translation string   `json:"-"`
	// Recent marks a verse this calendar already published within two weeks of the date.
	Recent bool `json:"-"`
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

type serviceDay struct {
	Date string `json:"date"`
	audience
	Liturgy liturgy `json:"liturgy"`
}

type publication struct {
	serviceDay
	Reflection reflection `json:"reflection"`
}

type recipeFiles struct {
	news, weights string
}

func main() {
	date := flag.String("date", "", "civil date (YYYY-MM-DD)")
	var settings audience
	flag.StringVar(&settings.Calendar, "calendar", "", "explicit calendar profile, including regional variants")
	flag.StringVar(&settings.Country, "country", "", "two-letter country code (default NZ)")
	flag.StringVar(&settings.Tradition, "tradition", "", "Christian tradition (default roman-catholic)")
	flag.StringVar(&settings.Language, "language", "en", "reflection language")
	var files recipeFiles
	flag.StringVar(&files.news, "news", "", "private file containing a JSON array of news summaries")
	flag.StringVar(&files.weights, "theme-weights", "", "private JSON object mapping approved themes to weights")
	plan := flag.Bool("plan", false, "suggest several themes for planning a service")
	var target publishTarget
	flag.StringVar(&target.dir, "publish", "", "write reflections for the website below this directory")
	flag.IntVar(&target.days, "days", 1, "with -publish, the number of days starting at -date")
	flag.BoolVar(&target.allCalendars, "all-calendars", false, "with -publish, every calendar with a Bible edition in the language")
	draftIntentionsFlag := flag.Bool("intentions", false, "with -publish, draft news-based prayer intentions for the Sunday given by -date")
	feeds := flag.String("feeds", "news-feeds.json", "with -intentions, the file listing the news feeds")
	intentionLanguages := flag.String("languages", "", "with -intentions, comma-separated languages (default all in the feeds file)")
	intentionCalendars := flag.String("calendars", "", "with -intentions, comma-separated calendars (default all in the feeds file)")
	flag.Parse()
	log.SetFlags(0)

	if *draftIntentionsFlag {
		split := func(value string) []string {
			return strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' })
		}
		if err := runIntentions(intentionTarget{dir: target.dir, date: *date, feeds: *feeds, languages: split(*intentionLanguages), calendars: split(*intentionCalendars)}); err != nil {
			log.Fatal(err)
		}
		return
	}

	if err := run(*date, settings, files, *plan, target); err != nil {
		log.Fatal(err)
	}
}

func run(date string, settings audience, files recipeFiles, plan bool, target publishTarget) error {
	if err := target.validate(plan); err != nil {
		return err
	}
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

	if target.allCalendars {
		audiences, err := readAudiences(ctx, db, settings.Language)
		if err != nil {
			return err
		}
		return publishReflections(db, date, audiences, files, target)
	}
	settings, err = resolveAudience(ctx, db, settings)
	if err != nil {
		return err
	}
	if target.dir != "" {
		return publishReflections(db, date, []audience{settings}, files, target)
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if plan {
		day, err := readLiturgy(ctx, db, date, settings.Calendar)
		if err != nil {
			return err
		}
		service := serviceDay{Date: date, audience: settings, Liturgy: day}
		options, err := planService(ctx, db, service, files)
		if err != nil {
			return err
		}
		return encoder.Encode(servicePlan{serviceDay: service, Alternatives: options})
	}
	result, err := reflectionFor(ctx, db, date, settings, files)
	if err != nil {
		return err
	}
	return encoder.Encode(result)
}

// reflectionFor returns the saved reflection for a date, or chooses and saves one.
func reflectionFor(ctx context.Context, db *pgx.Conn, date string, settings audience, files recipeFiles) (publication, error) {
	day, err := readLiturgy(ctx, db, date, settings.Calendar)
	if err != nil {
		return publication{}, err
	}
	service := serviceDay{Date: date, audience: settings, Liturgy: day}
	pick, err := readReflection(ctx, db, date, settings)
	if errors.Is(err, pgx.ErrNoRows) {
		pick, err = chooseReflection(ctx, db, service, files)
	}
	if err != nil {
		return publication{}, err
	}
	return publication{serviceDay: service, Reflection: pick}, nil
}

func chooseReflection(ctx context.Context, db *pgx.Conn, service serviceDay, files recipeFiles) (reflection, error) {
	input, err := modelInputs(ctx, db, service, files, true)
	if err != nil {
		return reflection{}, err
	}
	input.Candidates = preferFresh(input.Candidates)
	var selected selection
	if err := completeQwen(ctx, selectionPrompt, input, selectionSchema(input.Candidates), 128, &selected); err != nil {
		return reflection{}, err
	}
	verse, err := validateSelection(selected, input.Candidates)
	if err != nil {
		return reflection{}, err
	}
	why := strings.Join(strings.Fields(selected.Theme), " ")
	base, _ := language.Make(service.Language).Base()
	if base.String() == "en" {
		why = "A reflection on " + strings.TrimSuffix(why, ".") + "."
	}
	if err := saveReflection(ctx, db, service.Date, service.audience, verse.editionVerse, why); err != nil {
		return reflection{}, err
	}
	return readReflection(ctx, db, service.Date, service.audience)
}
