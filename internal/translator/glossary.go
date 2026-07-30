package translator

import "sort"

var DefaultGlossary = map[string]string{
	"SCP Foundation":                 "SCP Vakfı",
	"Foundation":                     "Vakıf",
	"Object Class":                   "Nesne Sınıfı",
	"Special Containment Procedures": "Özel Muhafaza Prosedürleri",
	"Containment Procedures":         "Muhafaza Prosedürleri",
	"Description":                    "Açıklama",
	"Addendum":                       "Ek",
	"Incident":                       "Olay",
	"Experiment Log":                 "Deney Kaydı",
	"Interview Log":                  "Görüşme Kaydı",
	"Exploration Log":                "Keşif Kaydı",
	"Personnel":                      "Personel",
	"Staff":                          "Personel",
	"Researcher":                     "Araştırmacı",
	"Doctor":                         "Doktor",
	"Agent":                          "Ajan",
	"Mobile Task Force":              "Mobil Görev Gücü",
	"MTF":                            "MTF",
	"Site":                           "Tesis",
	"Area":                           "Bölge",
	"Containment Chamber":            "Muhafaza Odası",
	"Containment Cell":               "Muhafaza Hücresi",
	"Anomalous":                      "Anormal",
	"Anomaly":                        "Anomali",
	"Entity":                         "Varlık",
	"Subject":                        "Denek",
	"Class-D Personnel":              "D-Sınıfı Personel",
	"D-Class Personnel":              "D-Sınıfı Personel",
	"Euclid":                         "Euclid",
	"Keter":                          "Keter",
	"Safe":                           "Safe",
	"Thaumiel":                       "Thaumiel",
	"Neutralized":                    "Neutralized",
	"Apollyon":                       "Apollyon",
	"Memetic":                        "Memetik",
	"Cognitohazard":                  "Bilişsel Tehlike",
	"Infohazard":                     "Bilgisel Tehlike",
	"Redacted":                       "Sansürlendi",
	"Expunged":                       "Silindi",
	"Access Denied":                  "Erişim Reddedildi",
}

func glossaryText(glossary map[string]string) string {
	keys := make([]string, 0, len(glossary))
	for key := range glossary {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var out string
	for _, key := range keys {
		out += key + " = " + glossary[key] + "\n"
	}
	return out
}
