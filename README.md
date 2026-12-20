# Tageswort recipes

The private recipe inputs and source material live in `.private/`. Keep API keys in `.private/.env` or put credential files in `.private/secrets/`. Git ignores the whole folder, so back it up separately.

## Daily reflection

Use a PostgreSQL database seeded by Verse. Add the approved verse and theme pairs to `verse.verse_themes` in the Bible edition's language. The command uses tagged verses with text from editions approved for the selected calendar and matching the requested language.

Set `DATABASE_URL` in the private environment. `QWEN_BASE_URL` defaults to `http://127.0.0.1:8080` and takes the base URL of the llama.cpp server. Set `QWEN_API_KEY` if that server requires one. The prayer intentions also need `ANTHROPIC_API_KEY`, because Claude Haiku checks every draft.

```sh
go run ./cmd/tageswort -date 2027-01-03 -country DE -tradition roman-catholic -language en
go run ./cmd/tageswort -date 2027-05-06 -calendar us-ascension-thursday
```

The defaults are New Zealand, Roman Catholic, and English. An explicit `-calendar` selects a regional variant. A country and tradition select their default profile. Language selects Bible editions and themes independently of the calendar. The bundled 2026 and 2027 data covers Roman Catholic profiles with English Bible text. Additional languages need an approved Bible edition and localized theme tags. Additional Christian traditions need their own calendar profile and source data.

Use `-news .private/news.json` to supply a JSON array of news summaries. The model sees the summaries, calendar context, and a shortlist of approved verses and themes. The command validates the choice, copies the verse text from the database, and builds the explanation from the approved theme.

The saved reflection for a date, calendar, and language wins on reruns. Standard output contains the reflection and the day's liturgical data for the site or reel generator. The connection settings, news summaries, and model response stay inside the job.

## Review the themes

`themes/en.csv` is a draft list of verses with a theme for each. Nothing in it is used until a person approves it. Open it in a spreadsheet, check that the theme is faithful to the verse, and write `yes` in the `approved` column. A theme completes the sentence "A reflection on ...". Save the file as CSV and import it.

```sh
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 -f themes/import.sql
```

Run the import again after changing the file. It replaces the verse pool of the Bible edition, so a row that is no longer approved leaves it.

A Bible verse can stop in the middle of a sentence. `last_verse` extends the passage to a later verse of the chapter, as in Isaiah 40:30-31. The import stops if the text in the file differs from the Bible edition.

## Publish for the website

`-publish` writes each reflection to `<directory>/<calendar>/<language>/<date>.json`, where the website looks for it. `-days` covers several dates and `-all-calendars` every calendar. A verse that a calendar used within two weeks is passed over while others are available. If some reflections fail, the command publishes the rest and lists the failures.

```sh
go run ./cmd/tageswort -date 2027-01-03 -days 2 -all-calendars -publish /tmp/tageswort/reflections
```

Write previews to a folder of their own, never into the website's repository. `publish-daily.sh` does this for today and tomorrow in the live site. It reads `.private/.env` and uses `.private/news.json` and `.private/theme-weights.json` if they exist.

To set up the daily run on a Mac:

1. Create the database, seed it, and import the approved themes.

   ```sh
   createdb tageswort
   (cd ../verse && go run ./cmd/verse-seed) | psql -X -q -v ON_ERROR_STOP=1 -d tageswort
   psql -X -v ON_ERROR_STOP=1 -d tageswort -f themes/import.sql
   ```

2. Create `.private/.env`.

   ```sh
   DATABASE_URL="host=/tmp dbname=tageswort"
   TAGESWORT_SITE="$HOME/Library/Application Support/Tageswort/site"
   ```

3. Run `./publish-daily.sh` once and look at the home page.
4. Let launchd run it three times a day. Later runs make up for one that failed.

   ```sh
   ./install-jobs.sh
   ```

   The script fills in the paths of this checkout and your home folder and installs both scheduled jobs, this one and the prayer intentions below. `./install-jobs.sh /tmp/jobs` only writes the files there, to look at them first.

## Prayer intentions from the news

`publish-intentions.sh` drafts intentions for the Prayer of the Faithful for the coming Sunday and writes `api/intentions/<calendar>/<language>/<date>.json` under the website. It reads the feeds in `news-feeds.json`: Vatican News in the reader's language for the world, and Catholic outlets of the calendar's country for local needs. Only titles and short summaries reach a model.

The model first sorts the items, and only disaster, conflict, poverty, health, migration, persecution, Church, and peace pass; local items must be about the calendar's country. Before that, `sensitive.go` leaves out any report with words about abortion, assisted dying, suicide, sexuality, abuse, or courts, because such a prayer needs a person to weigh its words. It checks the finished drafts and those of earlier runs in the same way, and it drops drafts that name someone by initials. A word list can't catch everything, so teams still have to read each draft. The local model then drafts, or Claude Haiku in every language except English and Indonesian (`claudeLanguages` in `claude.go`), where the local model made mistakes of meaning. A draft run gives up to two world intentions and one local intention in the usual form of the language. Drafts with numbers, links, or the wrong opening are dropped, and each kept draft links to its report. The website offers them as drafts under "Suggest more" and never fills them in.

Before anything is published, Claude Haiku compares each draft with Catholic teaching and with its report (`check.go`). It can only reject a draft, never change one, and the log says why. A draft without a clear verdict is dropped, and without `ANTHROPIC_API_KEY` nothing is published. Drafts of an earlier run that were never checked are withdrawn, also when the run has nothing to put in their place, and the website shows only sections marked `checked`. This is a second look by a machine, not the judgment of a priest. After a change to its instructions, ask the real model about the drafts in `testdata/check-cases.json`, whose verdicts are known. It costs about a cent:

```sh
CHECK_LIVE=1 go test ./cmd/tageswort -run TestCheckWithTheRealModel -v
```

To draft intentions by hand:

```sh
go run ./cmd/tageswort -intentions -date 2026-12-20 -publish /tmp/intentions -languages id -calendars nz,de
```

`install-jobs.sh` schedules it for Thursday and Saturday at 02:30. A run takes about half an hour for all calendars and languages.

Each file notes under `sections` where its world and local intentions come from: `new`, `earlier` when the latest news held nothing to pray for and an earlier draft for the same Sunday stays, `kept` when this run failed and the earlier draft stays, or `nothing suitable`, `rejected` by the check, and `failed` when there is no earlier one. The website shows the day each was drafted. After any failure the command reports it and ends with an error, so launchd shows it, but it still writes every file it can.

## Try it without private inputs

The engine, the prompts, and the theme list are public. What goes in `.private` is up to whoever runs it: news summaries and theme weights in the formats of `examples/news.json` and `examples/theme-weights.json`. With a model server on port 8080 and the database from above, this suggests themes for a service from made-up inputs and writes nothing:

```sh
export DATABASE_URL="host=/tmp dbname=tageswort"
go run ./cmd/tageswort -plan -date 2027-01-03 -country NZ -news examples/news.json -theme-weights examples/theme-weights.json
```

## Tests

`go test ./...` needs no database. The tests of the theme import and the shortlist run as well when `TEST_DATABASE_URL` names a disposable database with the Verse seed; they replace its themes, so never point it at the one in use.

## Service planning

Use `-plan` for the date and calendar of an upcoming service. It returns the source calendar events, including the reading options in the source, and up to three suggested themes with distinct supporting passages.

```sh
go run ./cmd/tageswort -plan -date 2027-01-03 -country NZ -news .private/news.json
go run ./cmd/tageswort -plan -date 2027-01-03 -country NZ -theme-weights .private/theme-weights.json
```

Theme weights are a JSON object whose keys are approved tags in the verse pool and whose values are numbers. A private recipe can write that file from its own inputs. The same flag is available when generating the first daily pick for a date. The planning output contains the validated choices and omits both private input files. Planning runs leave the published daily reflection table untouched.

## License

The code and the files in `themes` use the [MIT License](LICENSE). It doesn't cover `.private`, which holds personal inputs and source material from others.
