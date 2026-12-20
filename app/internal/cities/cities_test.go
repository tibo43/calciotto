package cities

import (
	"testing"
	"time"
)

func TestSearch_FindsACityUnderTheNameTyped(t *testing.T) {
	cases := []struct {
		query, name, country, zone string
	}{
		{"Rome", "Rome", "IT", "Europe/Rome"},
		{"roma", "Roma", "IT", "Europe/Rome"},
		{"Napoli", "Napoli", "IT", "Europe/Rome"},
		{"mailand", "Mailand", "IT", "Europe/Rome"},
		{"Rio de Jan", "Rio de Janeiro", "BR", "America/Sao_Paulo"},
		{"janeiro", "Rio de Janeiro", "BR", "America/Sao_Paulo"},
		{"saint etienne", "Saint-Étienne", "FR", "Europe/Paris"},
	}
	for _, tc := range cases {
		found := Search(tc.query, 5)
		if len(found) == 0 {
			t.Fatalf("Search(%q) found nothing", tc.query)
		}
		first := found[0]
		if first.Name != tc.name || first.CountryCode != tc.country || first.TimeZone != tc.zone {
			t.Errorf("Search(%q)[0] = %+v, want %s (%s, %s)", tc.query, first, tc.name, tc.country, tc.zone)
		}
	}
}

func TestSearch_HomonymsComeMostPopulatedFirst(t *testing.T) {
	found := Search("Naples", 5)
	if len(found) < 2 || found[0].CountryCode != "IT" {
		t.Fatalf("Search(Naples) = %+v, want Naples (IT) first and another after it", found)
	}
	if found[0].Region == "" {
		t.Errorf("Naples has no region to tell it from Naples, Florida: %+v", found[0])
	}
}

func TestSearch_TooShortOrNothing(t *testing.T) {
	for _, query := range []string{"", " ", "r", "-"} {
		if found := Search(query, 5); len(found) != 0 {
			t.Errorf("Search(%q) = %d cities, want none", query, len(found))
		}
	}
	if found := Search("zzzzqqq", 5); len(found) != 0 {
		t.Errorf("Search(nonsense) = %+v", found)
	}
	if found := Search("san", 3); len(found) != 3 {
		t.Errorf("Search(san, 3) = %d cities, want the limit", len(found))
	}
}

func TestLookup(t *testing.T) {
	rome := Search("Rome", 1)[0]
	if city, ok := Lookup(rome.ID, "roma"); !ok || city.Name != "Roma" || city.TimeZone != "Europe/Rome" {
		t.Errorf("Lookup(rome, roma) = %+v, %v", city, ok)
	}
	if city, ok := Lookup(rome.ID, "Paris"); !ok || city.Name != "Rome" {
		t.Errorf("Lookup(rome, Paris) = %+v, %v: a name that isn't the city's gives its own", city, ok)
	}
	if _, ok := Lookup(-1, "Rome"); ok {
		t.Error("Lookup(-1) found a city")
	}
}

// Every zone of the list must load, in the binary itself: the alpine image
// has no zone database.
func TestEveryTimeZoneLoads(t *testing.T) {
	seen := map[string]bool{}
	for _, city := range All() {
		if seen[city.TimeZone] {
			continue
		}
		seen[city.TimeZone] = true
		if _, err := time.LoadLocation(city.TimeZone); err != nil {
			t.Errorf("%s (%d): %v", city.TimeZone, city.ID, err)
		}
	}
	if len(All()) < 30000 {
		t.Errorf("only %d cities", len(All()))
	}
}
