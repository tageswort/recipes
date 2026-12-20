package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSensitiveNews(t *testing.T) {
	for text, expected := range map[string]bool{
		"After taking abortion pills, most who go to the doctor want to know the drugs worked": true,
		"Exigen a fiscalía local justicia para indígena violada en Guerrero":                   true,
		"€2m for husband of woman who died after home birth: High Court":                       true,
		"Detroit archbishop apologizes to abuse victims":                                       true,
		"Missbrauchsstudie: Bischof bittet um Vergebung":                                       true,
		"Le procès en appel de l’attentat de Nice":                                             true,
		"L’IVG dans la Constitution":                                                           true,
		"Naar de rechter over euthanasie":                                                      true,
		"Interruzione volontaria di gravidanza, il dibattito":                                  true,
		"Korban pelecehan mencari keadilan":                                                    true,
		"Winter storms deepen suffering of displaced Palestinians in Gaza":                     false,
		"The grapes of the harvest and a courtesy visit":                                       false,
		"La violencia en Sudán obliga a huir a miles de familias":                              false,
		"Le processus de paix en Colombie":                                                     false,
		"Strength in times of trial for the families of miners":                                false,
		"Der Friedensprozess im Südsudan":                                                      false,
		"Rumah sakit Katolik merawat korban banjir":                                            false,
		"Therapeutic care for children in Ukraine":                                             false,
		"Pelas pessoas que sofrem com a violência, para que encontrem paz.":                    false,
		"Per le donne malate, perché l’aiuto alleggerisca la loro fatica.":                     false,
		"Condamné pour viol":                                                                   true,
		"Le viol comme arme de guerre":                                                         true,
		"High Court: family wins":                                                              true,
	} {
		if isSensitive(text) != expected {
			t.Errorf("%q: expected %v", text, expected)
		}
	}
}

func TestDraftsNameNobodyByInitials(t *testing.T) {
	for text, expected := range map[string]bool{
		"For people in Guerrero, that justice is upheld for F.L.O., an indigenous woman.": true,
		"For people in the U.S. who lost their homes, that they may find shelter.":        false,
		"Por las familias de EE.UU. que perdieron su hogar, para que hallen ayuda.":       false,
	} {
		if namesByInitials(text) != expected {
			t.Errorf("%q: expected %v", text, expected)
		}
	}
}

func TestSensitiveDraftOfAnEarlierRunIsNotKept(t *testing.T) {
	dir := t.TempDir()
	like := intentionFile{Calendar: "us", Language: "en", Date: "2026-12-20"}
	if err := os.MkdirAll(filepath.Join(dir, "us", "en"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := `{"format":"tageswort.intentions/1","date":"2026-12-20","calendar":"us","language":"en","sections":{"world":{"checked":true},"needs":{"checked":true}},
"world":[{"text":"For displaced people in Gaza, that they may find shelter.","source":{"outlet":"World","title":"Winter storms","url":"https://example.org/storms"}}],
"needs":[{"text":"For those who wait for news from their doctor, that they may find care.","source":{"outlet":"Home","title":"Most want to know","url":"https://example.org/2026/abortion-mifepristone"}}]}`
	if err := os.WriteFile(filepath.Join(dir, "us", "en", "2026-12-20.json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if kept := readIntentions(dir, like); len(kept.World) != 1 || len(kept.Needs) != 0 {
		t.Errorf("got %+v", kept)
	}
}
