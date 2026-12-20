// Package cities is the list a group picks its city from, and through it the
// group's time zone: kick-off times are typed and shown in the zone of the
// group's city, never in the zone of whoever's phone is looking (an admin
// travelling to Rio would otherwise schedule a Roman 19:45 as 23:45).
//
// The data is GeoNames' cities of 15,000 people or more (CC BY 4.0,
// https://www.geonames.org), embedded in the binary and regenerated with
// cmd/citiesgen. Searching it needs no database and no outside service.
package cities

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"

	// Every time zone of the list must load in the alpine image, which has
	// no zone database of its own.
	_ "time/tzdata"

	"golang.org/x/text/unicode/norm"
)

//go:embed cities.tsv.gz
var data []byte

// City is one city of the list. Name is the name it is shown under, which
// is the one the player picked when they searched for another of its names
// ("Napoli" rather than "Naples").
type City struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Region      string `json:"region"`
	CountryCode string `json:"country_code"`
	TimeZone    string `json:"time_zone"`
}

type entry struct {
	city       City
	population int
	names      []string // the name first, then the others
	keys       []string // Normalize of each name
}

var (
	loadOnce sync.Once
	entries  []entry // sorted by id
)

func load() {
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		panic("cities: " + err.Error())
	}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 1<<16), 1<<20)
	for scanner.Scan() {
		f := strings.Split(scanner.Text(), "\t")
		if len(f) != 7 {
			continue
		}
		id, _ := strconv.Atoi(f[0])
		population, _ := strconv.Atoi(f[5])
		names := []string{f[1]}
		if f[6] != "" {
			names = append(names, strings.Split(f[6], "|")...)
		}
		keys := make([]string, len(names))
		for i, name := range names {
			keys[i] = Normalize(name)
		}
		entries = append(entries, entry{
			city:       City{ID: id, Name: f[1], Region: f[2], CountryCode: f[3], TimeZone: f[4]},
			population: population,
			names:      names,
			keys:       keys,
		})
	}
	if err := scanner.Err(); err != nil {
		panic("cities: " + err.Error())
	}
}

// Normalize is how names are compared: lower case, without accents, and
// with hyphens, apostrophes and dots read as spaces ("Saint-Étienne" and
// "saint etienne" are the same name).
func Normalize(value string) string {
	var b strings.Builder
	space := true
	for _, r := range norm.NFD.String(value) {
		switch {
		case unicode.Is(unicode.Mn, r):
			continue
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(unicode.ToLower(r))
			space = false
		case !space:
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

// MinQueryLength is the shortest search: one or two letters would match
// thousands of cities.
const MinQueryLength = 2

// Search returns at most limit cities one of whose names starts with the
// query (or has a word that does: "janeiro" finds Rio de Janeiro), the
// closest matches first and, among equals, the most populated. Each comes
// under the name that matched.
func Search(query string, limit int) []City {
	loadOnce.Do(load)
	q := Normalize(query)
	if len([]rune(q)) < MinQueryLength || limit <= 0 {
		return []City{}
	}
	type hit struct {
		entry *entry
		name  string
		rank  int
	}
	var hits []hit
	for i := range entries {
		e := &entries[i]
		best := -1
		name := ""
		for j, key := range e.keys {
			rank := -1
			switch {
			case key == q:
				rank = 0
			case strings.HasPrefix(key, q):
				rank = 1
			case strings.Contains(key, " "+q):
				rank = 2
			}
			if rank < 0 {
				continue
			}
			// The city's own name wins over another name of the same rank.
			if best < 0 || rank < best {
				best, name = rank, e.names[j]
			}
		}
		if best >= 0 {
			hits = append(hits, hit{entry: e, name: name, rank: best})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].rank != hits[j].rank {
			return hits[i].rank < hits[j].rank
		}
		return hits[i].entry.population > hits[j].entry.population
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	found := make([]City, len(hits))
	for i, h := range hits {
		found[i] = h.entry.city
		found[i].Name = h.name
	}
	return found
}

// Lookup returns the city with this id, under the given name when it is one
// of the city's names (the one picked in the search), else under its own.
func Lookup(id int, name string) (City, bool) {
	loadOnce.Do(load)
	i := sort.Search(len(entries), func(i int) bool { return entries[i].city.ID >= id })
	if i == len(entries) || entries[i].city.ID != id {
		return City{}, false
	}
	e := entries[i]
	found := e.city
	key := Normalize(name)
	for j, k := range e.keys {
		if k == key {
			found.Name = e.names[j]
			break
		}
	}
	return found, true
}

// All is every city, for the tests.
func All() []City {
	loadOnce.Do(load)
	all := make([]City, len(entries))
	for i, e := range entries {
		all[i] = e.city
	}
	return all
}
