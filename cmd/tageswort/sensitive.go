package main

import (
	"regexp"
	"slices"
	"strings"
)

// Some news must not become a suggested prayer: a machine can't weigh the words it would
// take, and the people concerned could be recognised. That holds for church outlets, too.
// The word list errs on the side of leaving a report out. Each entry is the beginning of a
// word, in all the languages of the feeds; `$` marks the end where a longer word is harmless.
var sensitiveWords = wordStarts(
	// Abortion and the debate about it
	`abort`, `abors`, `avort`, `abtreib`, `schwangerschaftsabbr`, `zwangerschapsafbr`, `pagpapalaglag`, `mifepri`, `misoprost`, `ivg$`,
	`(?:interrupci[oó]n|interrupç[aã]o|interruzione|interruption) (?:voluntari[ao] |volontaria |volontaire )?(?:del|d[aei]|de la|de) (?:embarazo|gravidez|gravidanza|grossesse)`,
	`pro[- ]?life`, `pro[- ]?choice`, `pr[oó][- ]?vida`, `unborn`, `lebenssch[uü]tz`,
	// Assisted dying and suicide
	`eut[h]?ana`, `sterbehilfe`, `assisted dying`, `suic[ií]d`, `suizid`, `selbstmord`, `selbstt[oö]t`, `zelfmoord`, `zelfdod`, `levensbe[eë]ind`, `bunuh diri`,
	`pagpapakamatay`, `magpakamatay`, `fin de vie`, `aide à mourir`, `muerte asistida`, `morte assistita`, `morte assistida`, `fine vita`,
	// Sexual violence, abuse, and sexuality
	`sexual`, `sexuel`, `sexuell`, `sessual`, `seksu`, `sekswal`, `abus`, `missbrauch`, `mißbrauch`, `misbruik`, `rape[ds]?$`, `rapist`, `raping`, `violaci`, `violad[ao]`,
	`violador`, `viols?$`, `violée?s?$`, `violeur`, `vergewalt`, `verkracht`, `stupr`, `estupr`, `perkosa`, `pelecehan`, `pencabulan`, `panggagahasa`, `ginahasa`,
	`femicid`, `feminicid`, `femminicid`, `femizid`, `f[ée]minicid`, `pornogr`, `prostitu`, `p[aeä]dof`, `p[aeéä]doph`, `pederast`,
	`transgender`, `transg[eé]n`, `lgbt`, `same[- ]sex`, `homose[xk]`, `omosess`, `surroga`, `leihmutter`, `subrogada`, `contracept`, `anticoncep`, `contraccett`, `verh[uü]tung`, `in[- ]vitro`, `ivf$`,
	// Courts and accusations
	`courts?$`, `courtroom`, `on trial`, `(?:to|court|jury|murder) trial`, `trials? (?:over|opens|begins)`, `lawsuit`, `sued$`, `verdict`, `convicted`, `sentenced`, `indict`, `charged with`, `prosecut`, `alleged`, `alleges`, `allegation`,
	`gericht(?:s|e)?$`, `gerichts`, `prozess$`, `urteil`, `angeklag`, `anklage`, `staatsanw`, `verurteil`,
	`tribuna`, `juicio`, `julgamento`, `processo$`, `proc[eè]s$`, `sentencia`, `sentença`, `sentenza`, `condenad`, `condannat`, `condamnée?s?$`, `fiscal[ií]a`, `imputad`, `imputat`,
	`acusad`, `accusat`, `accusée?s?$`, `mise? en examen`, `parquet$`, `rechtbank`, `rechtszaak`, `veroordeel`, `verdacht`, `aangeklaag`,
	`pengadilan`, `terdakwa`, `tersangka`, `vonis`, `korte$`, `nasasakdal`, `akusad`,
)

func wordStarts(words ...string) *regexp.Regexp {
	for i, word := range words {
		// `\b` knows only ASCII letters, so it would see the end of a word in "viol|ência".
		words[i] = strings.ReplaceAll(word, "$", `(?:[^\p{L}]|$)`)
	}
	return regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:` + strings.Join(words, "|") + `)`)
}

// Initials such as "F.L.O." stand for a person whose name the report holds back.
var (
	initials      = regexp.MustCompile(`(?:^|[^\p{L}])\p{Lu}\.\s?\p{Lu}\.`)
	abbreviations = strings.NewReplacer("U.S.", "", "U.K.", "", "U.N.", "", "D.C.", "", "R.D.", "", "D.R.", "", "N.T.", "")
)

func isSensitive(texts ...string) bool {
	return slices.ContainsFunc(texts, sensitiveWords.MatchString)
}

func namesByInitials(text string) bool {
	return initials.MatchString(abbreviations.Replace(text))
}

// unsuitable tells whether a draft must not be published, or no longer be kept.
func (draft intention) unsuitable() bool {
	return isSensitive(draft.Text, draft.Source.Title, strings.ReplaceAll(draft.Source.URL, "-", " ")) || namesByInitials(draft.Text)
}
