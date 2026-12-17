package main

import "fmt"

var bookNames = map[string]string{
	"GEN": "Genesis", "EXO": "Exodus", "LEV": "Leviticus", "NUM": "Numbers", "DEU": "Deuteronomy",
	"JOS": "Joshua", "JDG": "Judges", "RUT": "Ruth", "1SA": "1 Samuel", "2SA": "2 Samuel",
	"1KI": "1 Kings", "2KI": "2 Kings", "1CH": "1 Chronicles", "2CH": "2 Chronicles",
	"EZR": "Ezra", "NEH": "Nehemiah", "JOB": "Job", "PSA": "Psalm", "PRO": "Proverbs",
	"ECC": "Ecclesiastes", "SOL": "Song of Songs", "ISA": "Isaiah", "JER": "Jeremiah",
	"LAM": "Lamentations", "EZE": "Ezekiel", "HOS": "Hosea", "JOE": "Joel",
	"AMO": "Amos", "OBA": "Obadiah", "JON": "Jonah", "MIC": "Micah", "NAH": "Nahum",
	"HAB": "Habakkuk", "ZEP": "Zephaniah", "HAG": "Haggai", "ZEC": "Zechariah", "MAL": "Malachi",
	"TOB": "Tobit", "JDT": "Judith", "ESG": "Esther", "WIS": "Wisdom", "SIR": "Sirach",
	"BAR": "Baruch", "1MA": "1 Maccabees", "2MA": "2 Maccabees", "DNG": "Daniel",
	"MAT": "Matthew", "MAR": "Mark", "LUK": "Luke", "JOH": "John", "ACT": "Acts",
	"ROM": "Romans", "1CO": "1 Corinthians", "2CO": "2 Corinthians",
	"GAL": "Galatians", "EPH": "Ephesians", "PHI": "Philippians", "COL": "Colossians",
	"1TH": "1 Thessalonians", "2TH": "2 Thessalonians", "1TI": "1 Timothy", "2TI": "2 Timothy",
	"TIT": "Titus", "PHM": "Philemon", "HEB": "Hebrews", "JAM": "James",
	"1PE": "1 Peter", "2PE": "2 Peter", "1JO": "1 John", "2JO": "2 John", "3JO": "3 John",
	"JUD": "Jude", "REV": "Revelation",
}

func formatReference(passage editionVerse) string {
	name := bookNames[passage.Book]
	if name == "" {
		name = passage.Book
	}
	reference := fmt.Sprintf("%s %d:%d", name, passage.Chapter, passage.Verse)
	if passage.LastVerse != 0 {
		reference += fmt.Sprintf("-%d", passage.LastVerse)
	}
	return reference
}
