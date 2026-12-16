# Tageswort recipes

The private recipe inputs and source material live in `.private/`. Keep API keys in `.private/.env` or put credential files in `.private/secrets/`. Git ignores both locations.

## Daily reflection

Use a PostgreSQL database seeded by Verse. Add the approved verse and theme pairs to `verse.verse_themes` in the Bible edition's language. The command uses tagged verses with text from editions approved for the selected calendar and matching the requested language.

Set `DATABASE_URL` in the private environment. `QWEN_BASE_URL` defaults to `http://127.0.0.1:8080` and takes the base URL of the llama.cpp server. Set `QWEN_API_KEY` if that server requires one.

```sh
go run ./cmd/tageswort -date 2027-01-03 -country DE -tradition roman-catholic -language en
go run ./cmd/tageswort -date 2027-05-06 -calendar us-ascension-thursday
```

The defaults are New Zealand, Roman Catholic, and English. An explicit `-calendar` selects a regional variant. A country and tradition select their default profile. Language selects Bible editions and themes independently of the calendar. The bundled 2027 data covers Roman Catholic profiles with English Bible text. Additional languages need an approved Bible edition and localized theme tags. Additional Christian traditions need their own calendar profile and source data.

Use `-news .private/news.json` to supply a JSON array of news summaries. The model sees the summaries, calendar context, and a shortlist of approved verses and themes. The command validates the choice, copies the verse text from the database, and builds the explanation from the approved theme.

The saved reflection for a date, calendar, and language wins on reruns. Standard output contains the reflection and the day's liturgical data for the site or reel generator. The connection settings, news summaries, and model response stay inside the job.
