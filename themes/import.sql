-- Imports the reviewed rows of themes/en.csv. Run it from the repository root:
--   psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 -f themes/import.sql
-- A row counts as reviewed when its "approved" column says yes. Other rows are
-- removed from the verse pool, so the file stays in charge of the pairs it lists.
BEGIN;
CREATE TEMP TABLE draft (
    approved text, reference text, theme text, text text,
    edition text, book text, chapter integer, verse integer
) ON COMMIT DROP;
\copy draft FROM 'themes/en.csv' WITH (FORMAT csv, HEADER true)

DELETE FROM verse.verse_themes tag USING draft
WHERE tag.edition_id = draft.edition AND tag.book = draft.book AND tag.chapter = draft.chapter
  AND tag.verse = draft.verse AND tag.theme = trim(draft.theme)
  AND lower(trim(coalesce(draft.approved, ''))) <> 'yes';

INSERT INTO verse.verse_themes (edition_id, book, chapter, verse, theme)
SELECT edition, book, chapter, verse, trim(theme) FROM draft
WHERE lower(trim(coalesce(approved, ''))) = 'yes'
ON CONFLICT DO NOTHING;

SELECT count(*) FILTER (WHERE lower(trim(approved)) = 'yes') AS approved, count(*) AS listed FROM draft;
COMMIT;
