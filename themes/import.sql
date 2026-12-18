-- Imports the reviewed rows of themes/en.csv. Run it from the repository root:
--   psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 -f themes/import.sql
-- A row counts as reviewed when its "approved" column says yes. The file is in
-- charge of its Bible edition: pairs that aren't approved here leave the pool.
BEGIN;
CREATE TEMP TABLE draft (
    approved text, reference text, theme text, text text,
    edition text, book text, chapter integer, verse integer, last_verse integer
) ON COMMIT DROP;
\copy draft FROM 'themes/en.csv' WITH (FORMAT csv, HEADER true)

DELETE FROM verse.verse_themes WHERE edition_id IN (SELECT edition FROM draft);

INSERT INTO verse.verse_themes (edition_id, book, chapter, verse, last_verse, theme)
SELECT edition, book, chapter, verse, last_verse, trim(theme) FROM draft
WHERE lower(trim(coalesce(approved, ''))) = 'yes';

-- Stop, and leave the earlier pool as it was, if a row is incomplete or shows a reviewer
-- other words than the website would. Every verse of a passage has to exist.
DO $$
DECLARE
    wrong text;
BEGIN
    SELECT string_agg(concat_ws(' ', coalesce(nullif(trim(reference), ''), '(no reference)'), problem), '; ' ORDER BY reference, problem) INTO wrong
    FROM (
        SELECT draft.reference, CASE
            WHEN lower(trim(coalesce(approved, ''))) = 'yes' AND coalesce(trim(draft.reference), '') = '' THEN 'is approved without a reference'
            WHEN (SELECT count(*) FROM verse.bible_verses part
                  WHERE part.edition_id = draft.edition AND part.book = draft.book AND part.chapter = draft.chapter
                    AND part.verse BETWEEN draft.verse AND coalesce(draft.last_verse, draft.verse) AND part.text IS NOT NULL)
                 IS DISTINCT FROM coalesce(draft.last_verse, draft.verse)::bigint - draft.verse + 1 THEN 'names verses the edition doesn''t have'
            WHEN draft.text IS DISTINCT FROM (
                SELECT string_agg(part.text, ' ' ORDER BY part.verse) FROM verse.bible_verses part
                WHERE part.edition_id = draft.edition AND part.book = draft.book AND part.chapter = draft.chapter
                  AND part.verse BETWEEN draft.verse AND coalesce(draft.last_verse, draft.verse)
            ) THEN 'differs from the Bible edition'
        END AS problem
        FROM draft
    ) checked
    WHERE problem IS NOT NULL;
    IF wrong IS NOT NULL THEN
        RAISE EXCEPTION 'The theme list can''t be imported: %', wrong;
    END IF;
END;
$$;

SELECT count(*) FILTER (WHERE lower(trim(approved)) = 'yes') AS approved, count(*) AS listed FROM draft;
COMMIT;
