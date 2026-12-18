package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

func resolveAudience(ctx context.Context, db *pgx.Conn, settings audience) (audience, error) {
	var resolved audience
	resolved.Language = settings.Language
	err := db.QueryRow(ctx, `
		SELECT id, coalesce(country, ''), tradition
		FROM verse.calendar_profiles
		WHERE (($1 = '' AND is_default) OR id = $1)
		  AND ($2 = '' OR country = $2)
		  AND ($3 = '' OR tradition = $3)
	`, settings.Calendar, settings.Country, settings.Tradition).Scan(&resolved.Calendar, &resolved.Country, &resolved.Tradition)
	if errors.Is(err, pgx.ErrNoRows) {
		if settings.Calendar != "" {
			return resolved, fmt.Errorf("calendar %s is unknown or does not match the requested country and tradition", settings.Calendar)
		}
		return resolved, fmt.Errorf("no default calendar for country %s and tradition %s", settings.Country, settings.Tradition)
	}
	if err != nil {
		return resolved, fmt.Errorf("resolve calendar profile: %w", err)
	}
	return resolved, nil
}

// readAudiences lists the calendars that have a Bible edition approved in the language.
func readAudiences(ctx context.Context, db *pgx.Conn, language string) ([]audience, error) {
	rows, err := db.Query(ctx, `
		SELECT profile.id, coalesce(profile.country, ''), profile.tradition, $1::text
		FROM verse.calendar_profiles profile
		WHERE EXISTS (
		  SELECT 1 FROM verse.calendar_bible_editions approved
		  JOIN verse.bible_editions edition ON edition.id = approved.edition_id
		  WHERE approved.profile = profile.id AND edition.language = $1
		)
		ORDER BY profile.id
	`, language)
	if err != nil {
		return nil, fmt.Errorf("read calendar profiles: %w", err)
	}
	audiences, err := pgx.CollectRows(rows, pgx.RowToStructByPos[audience])
	if err != nil {
		return nil, fmt.Errorf("read calendar profiles: %w", err)
	}
	if len(audiences) == 0 {
		return nil, fmt.Errorf("no calendar has an approved Bible edition for language %s", language)
	}
	return audiences, nil
}

func readLiturgy(ctx context.Context, db *pgx.Conn, date, calendar string) (liturgy, error) {
	var day liturgy
	err := db.QueryRow(ctx, `
		SELECT coalesce(day.season, ''), coalesce(day.sunday_cycle, ''), coalesce(day.weekday_cycle, ''),
		       day.events, source.scope, source.review_url
		FROM verse.calendar_days day
		JOIN verse.calendar_sources source USING (profile, civil_year)
		WHERE day.profile = $1 AND day.civil_date = $2::text::date
	`, calendar, date).Scan(&day.Season, &day.SundayCycle, &day.WeekdayCycle, &day.Events, &day.Coverage, &day.Source)
	if errors.Is(err, pgx.ErrNoRows) {
		return day, fmt.Errorf("calendar %s has no data for %s", calendar, date)
	}
	if err != nil {
		return day, fmt.Errorf("read liturgy: %w", err)
	}
	return day, nil
}

// readCandidates returns the shortlist for the model: the approved verses with the highest
// weights, drawn by date and calendar among equals. With freshFirst, a verse used within two
// weeks gives its place to any other, so the limit can't cut off the last fresh ones.
func readCandidates(ctx context.Context, db *pgx.Conn, date string, settings audience, weights map[string]float64, freshFirst bool) ([]candidate, error) {
	rows, err := db.Query(ctx, `
		WITH pool AS (
		  SELECT bible.edition_id, bible.book, bible.chapter, bible.verse, coalesce(tag.last_verse, 0) AS last_verse, (
		           SELECT string_agg(part.text, ' ' ORDER BY part.verse)
		           FROM verse.bible_verses part
		           WHERE part.edition_id = bible.edition_id AND part.book = bible.book AND part.chapter = bible.chapter
		             AND part.verse BETWEEN bible.verse AND coalesce(tag.last_verse, bible.verse)
		         ) AS text, edition.title,
		         array_agg(tag.theme ORDER BY tag.theme) AS themes,
		         EXISTS (
		           SELECT 1 FROM verse.daily_reflections used
		           WHERE used.profile = $3 AND used.language = $1 AND used.edition_id = bible.edition_id
		             AND used.book = bible.book AND used.chapter = bible.chapter
		             AND used.verse <= coalesce(tag.last_verse, bible.verse)
		             AND coalesce(used.last_verse, used.verse) >= bible.verse
		             AND used.civil_date BETWEEN $2::text::date - 14 AND $2::text::date + 14
		         ) AS recent,
		         max(coalesce(($4::jsonb ->> tag.theme)::double precision, 0)) AS weight,
		         md5(concat_ws('|', $2::text, $3::text, bible.edition_id, bible.book, bible.chapter, bible.verse)) AS draw
		  FROM verse.bible_verses bible
		  JOIN verse.bible_editions edition ON edition.id = bible.edition_id
		  JOIN verse.verse_themes tag USING (edition_id, book, chapter, verse)
		  WHERE edition.language = $1 AND bible.text IS NOT NULL AND trim(tag.theme) <> ''
		    AND EXISTS (
		      SELECT 1 FROM verse.calendar_bible_editions approved
		      WHERE approved.edition_id = bible.edition_id AND approved.profile = $3
		    )
		  GROUP BY bible.edition_id, bible.book, bible.chapter, bible.verse, tag.last_verse, edition.title
		)
		SELECT edition_id, book, chapter, verse, last_verse, text, title, themes, recent
		FROM pool
		ORDER BY ($5 AND recent), weight DESC, draw, edition_id, book, chapter, verse, nullif(last_verse, 0)
		LIMIT 24
	`, settings.Language, date, settings.Calendar, weights, freshFirst)
	if err != nil {
		return nil, fmt.Errorf("read candidate verses: %w", err)
	}
	defer rows.Close()

	var pool []candidate
	for rows.Next() {
		var verse candidate
		err := rows.Scan(&verse.EditionID, &verse.Book, &verse.Chapter, &verse.Verse, &verse.LastVerse, &verse.Text, &verse.Translation, &verse.Themes, &verse.Recent)
		if err != nil {
			return nil, fmt.Errorf("decode candidate verse: %w", err)
		}
		verse.ID = fmt.Sprintf("%s/%s/%d/%d", verse.EditionID, verse.Book, verse.Chapter, verse.Verse)
		if verse.LastVerse != 0 {
			verse.ID += fmt.Sprintf("-%d", verse.LastVerse)
		}
		verse.Reference = formatReference(verse.editionVerse)
		pool = append(pool, verse)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read candidate verses: %w", err)
	}
	return pool, nil
}

func readReflection(ctx context.Context, db *pgx.Conn, date string, settings audience) (reflection, error) {
	var result reflection
	err := db.QueryRow(ctx, `
		SELECT saved.edition_id, saved.book, saved.chapter, saved.verse, coalesce(saved.last_verse, 0), saved.verse_text, edition.title, saved.why
		FROM verse.daily_reflections saved
		JOIN verse.bible_editions edition ON edition.id = saved.edition_id
		WHERE saved.profile = $1 AND saved.civil_date = $2::text::date AND saved.language = $3
	`, settings.Calendar, date, settings.Language).Scan(&result.EditionID, &result.Book, &result.Chapter,
		&result.Verse, &result.LastVerse, &result.Text, &result.Translation, &result.Why)
	if err != nil {
		return result, fmt.Errorf("read saved reflection: %w", err)
	}
	result.Reference = formatReference(result.editionVerse)
	return result, nil
}

func saveReflection(ctx context.Context, db *pgx.Conn, date string, settings audience, verse editionVerse, why string) error {
	_, err := db.Exec(ctx, `
		INSERT INTO verse.daily_reflections
		    (profile, civil_date, language, edition_id, book, chapter, verse, verse_text, why, last_verse)
		VALUES ($1, $2::text::date, $3, $4, $5, $6, $7, $8, $9, nullif($10, 0))
		ON CONFLICT (profile, civil_date, language) DO NOTHING
	`, settings.Calendar, date, settings.Language, verse.EditionID, verse.Book, verse.Chapter, verse.Verse, verse.Text, why, verse.LastVerse)
	if err != nil {
		return fmt.Errorf("save reflection: %w", err)
	}
	return nil
}
