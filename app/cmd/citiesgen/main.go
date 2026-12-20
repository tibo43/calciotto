// citiesgen writes internal/cities/cities.tsv.gz, the list of cities a group
// picks its city from, out of two GeoNames dumps (CC BY 4.0,
// https://www.geonames.org): cities15000.txt (every city of 15,000 people or
// more, with its time zone) and admin1CodesASCII.txt (region names). Both are
// at https://download.geonames.org/export/dump/.
//
//	go run ./cmd/citiesgen -cities cities15000.txt -admin1 admin1CodesASCII.txt
//
// One line per city: id, name, region, country code, time zone, population,
// then the city's other names joined by '|'. Only names written in the Latin
// alphabet are kept (the app's languages all use it), without airport codes,
// so the file stays small and "Napoli", "Mailand" or "Milão" still find
// their city.
package main

import (
	"bufio"
	"compress/gzip"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"app/internal/cities"
)

// maxAlternates caps the other names kept per city: the big cities have
// hundreds, and the first ones in the latin alphabet cover every language
// the app speaks.
const maxAlternates = 40

type city struct {
	id         int
	name       string
	region     string
	country    string
	timeZone   string
	population int
	alternates []string
}

func main() {
	citiesPath := flag.String("cities", "cities15000.txt", "GeoNames cities dump")
	admin1Path := flag.String("admin1", "admin1CodesASCII.txt", "GeoNames admin1 codes")
	out := flag.String("out", "internal/cities/cities.tsv.gz", "file to write")
	flag.Parse()

	regions, err := readRegions(*admin1Path)
	if err != nil {
		log.Fatal(err)
	}
	list, err := readCities(*citiesPath, regions)
	if err != nil {
		log.Fatal(err)
	}
	if err := write(*out, list); err != nil {
		log.Fatal(err)
	}
	log.Printf("wrote %d cities to %s", len(list), *out)
}

func readRegions(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	regions := map[string]string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), "\t")
		if len(fields) >= 2 {
			regions[fields[0]] = fields[1]
		}
	}
	return regions, scanner.Err()
}

func readCities(path string, regions map[string]string) ([]city, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var list []city
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1<<20), 1<<22)
	for scanner.Scan() {
		// geonameid, name, asciiname, alternatenames, latitude, longitude,
		// feature class, feature code, country code, cc2, admin1 code, admin2,
		// admin3, admin4, population, elevation, dem, timezone, modification
		f := strings.Split(scanner.Text(), "\t")
		if len(f) < 19 || f[17] == "" {
			continue
		}
		id, err := strconv.Atoi(f[0])
		if err != nil {
			return nil, fmt.Errorf("geonameid %q: %w", f[0], err)
		}
		population, _ := strconv.Atoi(f[14])
		c := city{
			id:         id,
			name:       clean(f[1]),
			region:     clean(regions[f[8]+"."+f[10]]),
			country:    f[8],
			timeZone:   f[17],
			population: population,
		}
		c.alternates = alternates(c.name, append([]string{f[2]}, strings.Split(f[3], ",")...))
		list = append(list, c)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	sort.Slice(list, func(i, j int) bool { return list[i].id < list[j].id })
	return list, nil
}

// clean keeps a field off the separators of the output file.
func clean(value string) string {
	return strings.TrimSpace(strings.NewReplacer("\t", " ", "|", " ", "\n", " ").Replace(value))
}

func alternates(name string, candidates []string) []string {
	seen := map[string]bool{cities.Normalize(name): true}
	var kept []string
	for _, candidate := range candidates {
		candidate = clean(candidate)
		key := cities.Normalize(candidate)
		if len([]rune(candidate)) < 3 || seen[key] || !latin(candidate) || airportCode(candidate) {
			continue
		}
		seen[key] = true
		kept = append(kept, candidate)
		if len(kept) == maxAlternates {
			break
		}
	}
	return kept
}

func latin(value string) bool {
	for _, r := range value {
		if unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) {
			return false
		}
	}
	return true
}

func airportCode(value string) bool {
	if len(value) > 4 {
		return false
	}
	for _, r := range value {
		if !unicode.IsUpper(r) {
			return false
		}
	}
	return true
}

func write(path string, list []city) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	zipped, err := gzip.NewWriterLevel(file, gzip.BestCompression)
	if err != nil {
		file.Close()
		return err
	}
	// No modification time in the header, so regenerating the same data
	// writes the same bytes.
	writer := bufio.NewWriter(zipped)
	for _, c := range list {
		fmt.Fprintf(writer, "%d\t%s\t%s\t%s\t%s\t%d\t%s\n",
			c.id, c.name, c.region, c.country, c.timeZone, c.population, strings.Join(c.alternates, "|"))
	}
	if err := writer.Flush(); err != nil {
		file.Close()
		return err
	}
	if err := zipped.Close(); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}
