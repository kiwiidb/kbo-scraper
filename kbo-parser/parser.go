package kboparser

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Enterprise represents an enriched KBO enterprise record.
type Enterprise struct {
	EnterpriseNumber   string
	Denomination       string
	Status             string
	JuridicalSituation string
	TypeOfEnterprise   string
	StartDate          string
	StartDateParsed    time.Time
	FoundingDate       string
	FullAddress        string
	Street             string
	Zipcode            string
	Municipality       string
	NaceCode           string
	NaceDescription    string
	Email              string
	Tel                string
	Web                string
	AddressType        string
	Language           string
}

// Parse reads the KBO data folder and returns all enriched enterprise records
// without applying any business-logic filters (enterprise type, date, etc).
func Parse(dataDir string) ([]Enterprise, error) {
	// 1. Load all enterprises
	enterprises, err := loadEnterprises(dataDir)
	if err != nil {
		return nil, fmt.Errorf("load enterprises: %w", err)
	}
	fmt.Printf("Loaded %d enterprises\n", len(enterprises))

	// 2. Map enterprises to establishments
	entToEst, err := loadEstablishments(dataDir, enterprises)
	if err != nil {
		return nil, fmt.Errorf("load establishments: %w", err)
	}
	fmt.Printf("Mapped %d enterprise→establishment relationships\n", len(entToEst))

	// 3. Enrich with denominations
	if err := addDenominations(dataDir, enterprises); err != nil {
		return nil, fmt.Errorf("add denominations: %w", err)
	}

	// 4. Enrich with addresses
	if err := addAddresses(dataDir, enterprises, entToEst); err != nil {
		return nil, fmt.Errorf("add addresses: %w", err)
	}

	// 5. Enrich with activities
	if err := addActivities(dataDir, enterprises, entToEst); err != nil {
		return nil, fmt.Errorf("add activities: %w", err)
	}

	// 6. Enrich with contacts
	if err := addContacts(dataDir, enterprises, entToEst); err != nil {
		return nil, fmt.Errorf("add contacts: %w", err)
	}

	// 7. Load NACE descriptions
	naceDesc, err := loadNaceDescriptions(dataDir)
	if err != nil {
		return nil, fmt.Errorf("load nace descriptions: %w", err)
	}
	for _, ent := range enterprises {
		if desc, ok := naceDesc[ent.NaceCode]; ok {
			ent.NaceDescription = desc
		}
	}

	// 8. Collect and sort (newest first)
	result := make([]Enterprise, 0, len(enterprises))
	for _, ent := range enterprises {
		result = append(result, *ent)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].StartDateParsed.After(result[j].StartDateParsed)
	})

	return result, nil
}

// FilterByEnterpriseType returns only enterprises matching the given type.
// "1" = sole proprietorship (natural person), "2" = legal entity.
func FilterByEnterpriseType(enterprises []Enterprise, typeCode string) []Enterprise {
	var out []Enterprise
	for _, e := range enterprises {
		if e.TypeOfEnterprise == typeCode {
			out = append(out, e)
		}
	}
	return out
}

// FilterByStartDate returns only enterprises with a StartDate on or after the cutoff.
func FilterByStartDate(enterprises []Enterprise, cutoff time.Time) []Enterprise {
	var out []Enterprise
	for _, e := range enterprises {
		if !e.StartDateParsed.IsZero() && !e.StartDateParsed.Before(cutoff) {
			out = append(out, e)
		}
	}
	return out
}

// FilterByNaceCodes returns only enterprises whose NaceCode is in the provided set.
func FilterByNaceCodes(enterprises []Enterprise, codes []string) []Enterprise {
	codeSet := make(map[string]struct{}, len(codes))
	for _, c := range codes {
		codeSet[c] = struct{}{}
	}
	var out []Enterprise
	for _, e := range enterprises {
		if _, ok := codeSet[e.NaceCode]; ok {
			out = append(out, e)
		}
	}
	return out
}

// --- internal helpers ---

func parseDate(s string) time.Time {
	t, err := time.Parse("02-01-2006", s)
	if err != nil {
		return time.Time{}
	}
	return t
}

func openCSV(dataDir, name string) (*csv.Reader, *os.File, error) {
	path := filepath.Join(dataDir, name)
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	r := csv.NewReader(f)
	r.LazyQuotes = true
	return r, f, nil
}

// readHeader reads the first row and returns a map of column name → index.
func readHeader(r *csv.Reader) (map[string]int, error) {
	header, err := r.Read()
	if err != nil {
		return nil, err
	}
	m := make(map[string]int, len(header))
	for i, col := range header {
		m[strings.TrimSpace(col)] = i
	}
	return m, nil
}

func col(row []string, cols map[string]int, name string) string {
	idx, ok := cols[name]
	if !ok || idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
}

func loadEnterprises(dataDir string) (map[string]*Enterprise, error) {
	r, f, err := openCSV(dataDir, "enterprise_insert.csv")
	if err != nil {
		return nil, err
	}
	defer f.Close()

	cols, err := readHeader(r)
	if err != nil {
		return nil, err
	}

	enterprises := make(map[string]*Enterprise)
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		entNum := col(row, cols, "EnterpriseNumber")
		startDateStr := col(row, cols, "StartDate")

		enterprises[entNum] = &Enterprise{
			EnterpriseNumber:   entNum,
			Status:             col(row, cols, "Status"),
			JuridicalSituation: col(row, cols, "JuridicalSituation"),
			TypeOfEnterprise:   col(row, cols, "TypeOfEnterprise"),
			StartDate:          startDateStr,
			StartDateParsed:    parseDate(startDateStr),
		}
	}
	return enterprises, nil
}

func loadEstablishments(dataDir string, enterprises map[string]*Enterprise) (map[string]string, error) {
	r, f, err := openCSV(dataDir, "establishment_insert.csv")
	if err != nil {
		return nil, err
	}
	defer f.Close()

	cols, err := readHeader(r)
	if err != nil {
		return nil, err
	}

	entToEst := make(map[string]string)
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		entNum := col(row, cols, "EnterpriseNumber")
		if _, ok := enterprises[entNum]; !ok {
			continue
		}
		// Keep only first establishment per enterprise
		if _, exists := entToEst[entNum]; !exists {
			entToEst[entNum] = col(row, cols, "EstablishmentNumber")
			enterprises[entNum].FoundingDate = col(row, cols, "StartDate")
		}
	}
	return entToEst, nil
}

func addDenominations(dataDir string, enterprises map[string]*Enterprise) error {
	r, f, err := openCSV(dataDir, "denomination_insert.csv")
	if err != nil {
		return err
	}
	defer f.Close()

	cols, err := readHeader(r)
	if err != nil {
		return err
	}

	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		entityNum := col(row, cols, "EntityNumber")
		if ent, ok := enterprises[entityNum]; ok && col(row, cols, "TypeOfDenomination") == "001" {
			ent.Denomination = col(row, cols, "Denomination")
		}
	}
	return nil
}

// entityToEnterprise looks up an entity number against both enterprise numbers
// and establishment numbers, returning the enterprise number if found.
func entityToEnterprise(entityNum string, enterprises map[string]*Enterprise, entToEst map[string]string) (string, bool) {
	// Direct enterprise match
	if _, ok := enterprises[entityNum]; ok {
		return entityNum, true
	}
	// Check if it's an establishment number
	for entNum, estNum := range entToEst {
		if estNum == entityNum {
			return entNum, true
		}
	}
	return "", false
}

func addAddresses(dataDir string, enterprises map[string]*Enterprise, entToEst map[string]string) error {
	r, f, err := openCSV(dataDir, "address_insert.csv")
	if err != nil {
		return err
	}
	defer f.Close()

	cols, err := readHeader(r)
	if err != nil {
		return err
	}

	// Build reverse lookup: establishment number → enterprise number
	estToEnt := make(map[string]string, len(entToEst))
	for entNum, estNum := range entToEst {
		estToEnt[estNum] = entNum
	}

	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		entityNum := col(row, cols, "EntityNumber")

		// Resolve to enterprise number
		var entNum string
		if _, ok := enterprises[entityNum]; ok {
			entNum = entityNum
		} else if en, ok := estToEnt[entityNum]; ok {
			entNum = en
		} else {
			continue
		}

		ent := enterprises[entNum]
		addrType := col(row, cols, "TypeOfAddress")

		// Only update if no address yet, or if this is REGO (preferred)
		if ent.FullAddress != "" && addrType != "REGO" {
			continue
		}

		parts := []string{
			col(row, cols, "StreetNL"),
			col(row, cols, "HouseNumber"),
			col(row, cols, "Box"),
		}
		var nonEmpty []string
		for _, p := range parts {
			if p != "" {
				nonEmpty = append(nonEmpty, p)
			}
		}
		street := strings.Join(nonEmpty, " ")

		zipcode := col(row, cols, "Zipcode")
		municipality := col(row, cols, "MunicipalityNL")

		fullAddr := fmt.Sprintf("%s, %s %s", street, zipcode, municipality)
		fullAddr = strings.TrimSpace(strings.Trim(strings.TrimSpace(fullAddr), ","))

		ent.Street = street
		ent.Zipcode = zipcode
		ent.Municipality = municipality
		ent.FullAddress = fullAddr
		ent.AddressType = addrType
	}
	return nil
}

func addActivities(dataDir string, enterprises map[string]*Enterprise, entToEst map[string]string) error {
	r, f, err := openCSV(dataDir, "activity_insert.csv")
	if err != nil {
		return err
	}
	defer f.Close()

	cols, err := readHeader(r)
	if err != nil {
		return err
	}

	estToEnt := make(map[string]string, len(entToEst))
	for entNum, estNum := range entToEst {
		estToEnt[estNum] = entNum
	}

	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		entityNum := col(row, cols, "EntityNumber")

		var entNum string
		if _, ok := enterprises[entityNum]; ok {
			entNum = entityNum
		} else if en, ok := estToEnt[entityNum]; ok {
			entNum = en
		} else {
			continue
		}

		ent := enterprises[entNum]
		if ent.NaceCode != "" {
			continue // already have activity
		}

		if col(row, cols, "Classification") == "MAIN" && col(row, cols, "NaceVersion") == "2025" {
			ent.NaceCode = col(row, cols, "NaceCode")
		}
	}
	return nil
}

func addContacts(dataDir string, enterprises map[string]*Enterprise, entToEst map[string]string) error {
	r, f, err := openCSV(dataDir, "contact_insert.csv")
	if err != nil {
		if os.IsNotExist(err) {
			return nil // contact_insert.csv is optional
		}
		return err
	}
	defer f.Close()

	cols, err := readHeader(r)
	if err != nil {
		return err
	}

	estToEnt := make(map[string]string, len(entToEst))
	for entNum, estNum := range entToEst {
		estToEnt[estNum] = entNum
	}

	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		entityNum := col(row, cols, "EntityNumber")

		var entNum string
		if _, ok := enterprises[entityNum]; ok {
			entNum = entityNum
		} else if en, ok := estToEnt[entityNum]; ok {
			entNum = en
		} else {
			continue
		}

		ent := enterprises[entNum]
		value := col(row, cols, "Value")

		switch col(row, cols, "ContactType") {
		case "EMAIL":
			ent.Email = value
		case "TEL":
			ent.Tel = value
		case "WEB":
			ent.Web = value
		}
	}
	return nil
}

func loadNaceDescriptions(dataDir string) (map[string]string, error) {
	r, f, err := openCSV(dataDir, "code.csv")
	if err != nil {
		return nil, err
	}
	defer f.Close()

	cols, err := readHeader(r)
	if err != nil {
		return nil, err
	}

	descs := make(map[string]string)
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		if col(row, cols, "Category") == "Nace2025" && col(row, cols, "Language") == "NL" {
			descs[col(row, cols, "Code")] = col(row, cols, "Description")
		}
	}
	return descs, nil
}
