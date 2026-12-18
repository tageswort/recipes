package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5"
)

// publishTarget describes where reflections for the website go and which ones to write.
type publishTarget struct {
	dir          string
	days         int
	allCalendars bool
}

func (target publishTarget) validate(plan bool) error {
	switch {
	case target.dir == "" && (target.allCalendars || target.days != 1):
		return fmt.Errorf("-days and -all-calendars need -publish")
	case target.dir != "" && plan:
		return fmt.Errorf("-plan output is for the team, so it can't be combined with -publish")
	case target.days < 1 || target.days > 31:
		return fmt.Errorf("give -days as a number from 1 to 31")
	}
	return nil
}

// publishReflections writes every reflection it can and reports the others.
func publishReflections(db *pgx.Conn, first string, audiences []audience, files recipeFiles, target publishTarget) error {
	start, err := time.Parse(time.DateOnly, first)
	if err != nil {
		return err
	}
	var failures []error
	for offset := range target.days {
		date := start.AddDate(0, 0, offset).Format(time.DateOnly)
		for _, settings := range audiences {
			if err := publishReflection(db, date, settings, files, target.dir); err != nil {
				failures = append(failures, fmt.Errorf("%s on %s: %w", settings.Calendar, date, err))
			}
		}
	}
	return errors.Join(failures...)
}

func publishReflection(db *pgx.Conn, date string, settings audience, files recipeFiles, dir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	result, err := reflectionFor(ctx, db, date, settings, files)
	if err != nil {
		return err
	}
	return writePublication(dir, result)
}

// writePublication replaces the file in one step because the website serves the directory.
func writePublication(dir string, result publication) error {
	name := filepath.Join(result.Calendar, result.Language, result.Date+".json")
	if !filepath.IsLocal(name) {
		return fmt.Errorf("calendar %q can't be used in a file name", result.Calendar)
	}
	return writeJSONFile(filepath.Join(dir, name), result)
}

func writeJSONFile(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	content, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".reflection-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(append(content, '\n'))
	if err := errors.Join(writeErr, file.Chmod(0o644), file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

// preferFresh leaves out recently published verses while there are others to choose from.
func preferFresh(pool []candidate) []candidate {
	var fresh []candidate
	for _, verse := range pool {
		if !verse.Recent {
			fresh = append(fresh, verse)
		}
	}
	if len(fresh) == 0 {
		return pool
	}
	return fresh
}
