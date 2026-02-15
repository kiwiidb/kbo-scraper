package kboparser

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// writeFile is a test helper that creates a file with the given content.
func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// setupFixtures creates a temp directory with all required CSV files for parsing.
// Returns the path to the temp directory.
func setupFixtures(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	writeFile(t, dir, "enterprise_insert.csv", `"EnterpriseNumber","Status","JuridicalSituation","TypeOfEnterprise","JuridicalForm","JuridicalFormCAC","StartDate"
"0100.000.001","AC","000","1","014",,10-02-2026
"0100.000.002","AC","000","2","017",,08-02-2026
"0100.000.003","ST","012","1",,,01-01-2025
"0100.000.004","AC","000","1",,,05-02-2026
`)

	writeFile(t, dir, "establishment_insert.csv", `"EstablishmentNumber","StartDate","EnterpriseNumber"
"2.000.000.001",10-02-2026,"0100.000.001"
"2.000.000.002",08-02-2026,"0100.000.002"
"2.000.000.004",05-02-2026,"0100.000.004"
`)

	writeFile(t, dir, "denomination_insert.csv", `"EntityNumber","Language","TypeOfDenomination","Denomination"
"0100.000.001","2","001","Janssen, Pieter"
"0100.000.001","2","002","Janssen Consulting"
"0100.000.002","2","001","Acme BV"
"0100.000.003","1","001","Stopped Business"
"0100.000.004","2","001","De Bakker, Anna"
`)

	// Address linked to establishment number for ent 001, directly to enterprise for ent 004
	writeFile(t, dir, "address_insert.csv", `"EntityNumber","TypeOfAddress","CountryNL","CountryFR","Zipcode","MunicipalityNL","MunicipalityFR","StreetNL","StreetFR","HouseNumber","Box","ExtraAddressInfo","DateStrikingOff"
"2.000.000.001","BAET",,,"2000","Antwerpen","Anvers","Kerkstraat","Rue de l'Eglise","42","b1","",
"0100.000.001","REGO",,,"1000","Brussel","Bruxelles","Wetstraat","Rue de la Loi","16","","",
"2.000.000.002","REGO",,,"9000","Gent","Gand","Veldstraat","Rue du Champ","1","","",
"0100.000.004","BAET",,,"3000","Leuven","Louvain","Naamsestraat","Rue de Namur","100","","",
`)

	writeFile(t, dir, "activity_insert.csv", `"EntityNumber","ActivityGroup","NaceVersion","NaceCode","Classification"
"0100.000.001","006","2025","62100","MAIN"
"0100.000.001","006","2008","62100","MAIN"
"2.000.000.002","006","2025","47190","MAIN"
"0100.000.004","006","2025","86939","MAIN"
"0100.000.004","006","2025","96210","SECO"
"2.000.000.001","006","2025","99999","SECO"
`)

	writeFile(t, dir, "contact_insert.csv", `"EntityNumber","EntityContact","ContactType","Value"
"0100.000.001","ENT","EMAIL","pieter@example.com"
"0100.000.001","ENT","TEL","+3212345678"
"2.000.000.002","ENT","WEB","https://acme.be"
"0100.000.004","ENT","EMAIL","anna@bakker.be"
`)

	writeFile(t, dir, "code.csv", `"Category","Code","Language","Description"
"Nace2025","62100","NL","Ontwerpen van computerprogramma's"
"Nace2025","62100","FR","Conception de programmes informatiques"
"Nace2025","47190","NL","Overige detailhandel in niet-gespecialiseerde winkels"
"Nace2025","86939","NL","Andere activiteiten geestelijke gezondheidszorg"
"Nace2025","96210","NL","Kappers- en barbiersactiviteiten"
"Nace2008","62100","NL","Old NACE description"
`)

	return dir
}

func TestParse(t *testing.T) {
	dir := setupFixtures(t)

	enterprises, err := Parse(dir)
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}

	if len(enterprises) != 4 {
		t.Fatalf("expected 4 enterprises, got %d", len(enterprises))
	}

	// Results should be sorted newest first
	if enterprises[0].StartDate != "10-02-2026" {
		t.Errorf("expected first record to be newest (10-02-2026), got %s", enterprises[0].StartDate)
	}
	if enterprises[len(enterprises)-1].StartDate != "01-01-2025" {
		t.Errorf("expected last record to be oldest (01-01-2025), got %s", enterprises[len(enterprises)-1].StartDate)
	}
}

func TestParse_Denominations(t *testing.T) {
	dir := setupFixtures(t)
	enterprises, err := Parse(dir)
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}

	byNum := indexByEnterprise(enterprises)

	// Should use primary denomination (TypeOfDenomination=001), not 002
	ent1 := byNum["0100.000.001"]
	if ent1.Denomination != "Janssen, Pieter" {
		t.Errorf("ent 001: expected denomination 'Janssen, Pieter', got %q", ent1.Denomination)
	}

	ent4 := byNum["0100.000.004"]
	if ent4.Denomination != "De Bakker, Anna" {
		t.Errorf("ent 004: expected denomination 'De Bakker, Anna', got %q", ent4.Denomination)
	}
}

func TestParse_AddressesViaEstablishment(t *testing.T) {
	dir := setupFixtures(t)
	enterprises, err := Parse(dir)
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}

	byNum := indexByEnterprise(enterprises)

	// Enterprise 001 has both a BAET via establishment and a REGO directly.
	// REGO should be preferred.
	ent1 := byNum["0100.000.001"]
	if ent1.AddressType != "REGO" {
		t.Errorf("ent 001: expected REGO address, got %q", ent1.AddressType)
	}
	if ent1.Zipcode != "1000" {
		t.Errorf("ent 001: expected zipcode 1000 (REGO), got %q", ent1.Zipcode)
	}
	if ent1.Municipality != "Brussel" {
		t.Errorf("ent 001: expected municipality Brussel, got %q", ent1.Municipality)
	}

	// Enterprise 002 gets address via establishment 2.000.000.002
	ent2 := byNum["0100.000.002"]
	if ent2.Zipcode != "9000" {
		t.Errorf("ent 002: expected zipcode 9000 (via establishment), got %q", ent2.Zipcode)
	}
	if ent2.Municipality != "Gent" {
		t.Errorf("ent 002: expected municipality Gent, got %q", ent2.Municipality)
	}

	// Enterprise 004 gets address directly (no establishment mapping needed since
	// address is on enterprise number)
	ent4 := byNum["0100.000.004"]
	if ent4.Zipcode != "3000" {
		t.Errorf("ent 004: expected zipcode 3000, got %q", ent4.Zipcode)
	}

	// Enterprise 003 has no address at all
	ent3 := byNum["0100.000.003"]
	if ent3.FullAddress != "" {
		t.Errorf("ent 003: expected no address, got %q", ent3.FullAddress)
	}
}

func TestParse_AddressFormat(t *testing.T) {
	dir := setupFixtures(t)
	enterprises, err := Parse(dir)
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}

	byNum := indexByEnterprise(enterprises)

	// Enterprise 001 REGO: Wetstraat 16, 1000 Brussel
	ent1 := byNum["0100.000.001"]
	if ent1.Street != "Wetstraat 16" {
		t.Errorf("ent 001: expected street 'Wetstraat 16', got %q", ent1.Street)
	}
	if ent1.FullAddress != "Wetstraat 16, 1000 Brussel" {
		t.Errorf("ent 001: expected full address 'Wetstraat 16, 1000 Brussel', got %q", ent1.FullAddress)
	}
}

func TestParse_Activities(t *testing.T) {
	dir := setupFixtures(t)
	enterprises, err := Parse(dir)
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}

	byNum := indexByEnterprise(enterprises)

	// Enterprise 001: MAIN + NaceVersion 2025 → 62100
	ent1 := byNum["0100.000.001"]
	if ent1.NaceCode != "62100" {
		t.Errorf("ent 001: expected NaceCode 62100, got %q", ent1.NaceCode)
	}

	// Enterprise 002: activity is on establishment 2.000.000.002 → 47190
	ent2 := byNum["0100.000.002"]
	if ent2.NaceCode != "47190" {
		t.Errorf("ent 002: expected NaceCode 47190 (via establishment), got %q", ent2.NaceCode)
	}

	// Enterprise 004: has MAIN (86939) and SECO (96210), should get MAIN only
	ent4 := byNum["0100.000.004"]
	if ent4.NaceCode != "86939" {
		t.Errorf("ent 004: expected NaceCode 86939 (MAIN), got %q", ent4.NaceCode)
	}

	// Enterprise 003: no activity
	ent3 := byNum["0100.000.003"]
	if ent3.NaceCode != "" {
		t.Errorf("ent 003: expected no NaceCode, got %q", ent3.NaceCode)
	}
}

func TestParse_NaceDescriptions(t *testing.T) {
	dir := setupFixtures(t)
	enterprises, err := Parse(dir)
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}

	byNum := indexByEnterprise(enterprises)

	ent1 := byNum["0100.000.001"]
	if ent1.NaceDescription != "Ontwerpen van computerprogramma's" {
		t.Errorf("ent 001: expected NL NACE description, got %q", ent1.NaceDescription)
	}

	ent4 := byNum["0100.000.004"]
	if ent4.NaceDescription != "Andere activiteiten geestelijke gezondheidszorg" {
		t.Errorf("ent 004: expected NL NACE description, got %q", ent4.NaceDescription)
	}
}

func TestParse_Contacts(t *testing.T) {
	dir := setupFixtures(t)
	enterprises, err := Parse(dir)
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}

	byNum := indexByEnterprise(enterprises)

	ent1 := byNum["0100.000.001"]
	if ent1.Email != "pieter@example.com" {
		t.Errorf("ent 001: expected email pieter@example.com, got %q", ent1.Email)
	}
	if ent1.Tel != "+3212345678" {
		t.Errorf("ent 001: expected tel +3212345678, got %q", ent1.Tel)
	}

	// Enterprise 002: WEB contact is on establishment 2.000.000.002
	ent2 := byNum["0100.000.002"]
	if ent2.Web != "https://acme.be" {
		t.Errorf("ent 002: expected web https://acme.be (via establishment), got %q", ent2.Web)
	}

	ent4 := byNum["0100.000.004"]
	if ent4.Email != "anna@bakker.be" {
		t.Errorf("ent 004: expected email anna@bakker.be, got %q", ent4.Email)
	}

	// Enterprise 003: no contacts
	ent3 := byNum["0100.000.003"]
	if ent3.Email != "" || ent3.Tel != "" || ent3.Web != "" {
		t.Errorf("ent 003: expected no contacts, got email=%q tel=%q web=%q", ent3.Email, ent3.Tel, ent3.Web)
	}
}

func TestParse_MissingContactFile(t *testing.T) {
	dir := setupFixtures(t)
	// Remove the contact file — should not cause an error
	os.Remove(filepath.Join(dir, "contact_insert.csv"))

	enterprises, err := Parse(dir)
	if err != nil {
		t.Fatalf("Parse() should succeed without contact_insert.csv, got: %v", err)
	}
	if len(enterprises) != 4 {
		t.Errorf("expected 4 enterprises, got %d", len(enterprises))
	}
}

func TestFilterByEnterpriseType(t *testing.T) {
	dir := setupFixtures(t)
	all, err := Parse(dir)
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}

	sole := FilterByEnterpriseType(all, "1")
	if len(sole) != 3 {
		t.Errorf("expected 3 sole proprietorships (type=1), got %d", len(sole))
	}
	for _, e := range sole {
		if e.TypeOfEnterprise != "1" {
			t.Errorf("got enterprise type %q in filtered results", e.TypeOfEnterprise)
		}
	}

	legal := FilterByEnterpriseType(all, "2")
	if len(legal) != 1 {
		t.Errorf("expected 1 legal entity (type=2), got %d", len(legal))
	}

	none := FilterByEnterpriseType(all, "9")
	if len(none) != 0 {
		t.Errorf("expected 0 for nonexistent type, got %d", len(none))
	}
}

func TestFilterByStartDate(t *testing.T) {
	dir := setupFixtures(t)
	all, err := Parse(dir)
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}

	// Cutoff: Feb 6 2026 → should include 10-02, 08-02 but exclude 05-02 and 01-01-2025
	cutoff := time.Date(2026, 2, 6, 0, 0, 0, 0, time.UTC)
	filtered := FilterByStartDate(all, cutoff)
	if len(filtered) != 2 {
		t.Errorf("expected 2 enterprises after Feb 6, got %d", len(filtered))
	}

	// Cutoff: exactly on a start date (05-02-2026) → should include it (>=)
	cutoff2 := time.Date(2026, 2, 5, 0, 0, 0, 0, time.UTC)
	filtered2 := FilterByStartDate(all, cutoff2)
	if len(filtered2) != 3 {
		t.Errorf("expected 3 enterprises on or after Feb 5, got %d", len(filtered2))
	}

	// Very old cutoff → includes everything
	cutoff3 := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	filtered3 := FilterByStartDate(all, cutoff3)
	if len(filtered3) != 4 {
		t.Errorf("expected 4 enterprises with old cutoff, got %d", len(filtered3))
	}
}

func TestFilterByNaceCodes(t *testing.T) {
	dir := setupFixtures(t)
	all, err := Parse(dir)
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}

	// Filter for a single code
	filtered := FilterByNaceCodes(all, []string{"62100"})
	if len(filtered) != 1 {
		t.Errorf("expected 1 enterprise with NaceCode 62100, got %d", len(filtered))
	}
	if filtered[0].EnterpriseNumber != "0100.000.001" {
		t.Errorf("expected enterprise 0100.000.001, got %s", filtered[0].EnterpriseNumber)
	}

	// Filter for multiple codes
	filtered2 := FilterByNaceCodes(all, []string{"62100", "86939"})
	if len(filtered2) != 2 {
		t.Errorf("expected 2 enterprises, got %d", len(filtered2))
	}

	// Filter for code that nobody has
	filtered3 := FilterByNaceCodes(all, []string{"00000"})
	if len(filtered3) != 0 {
		t.Errorf("expected 0 enterprises for unknown code, got %d", len(filtered3))
	}
}

func TestFilterChaining(t *testing.T) {
	dir := setupFixtures(t)
	all, err := Parse(dir)
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}

	// Chain: sole proprietorships → started after Feb 1 2026 → only NACE 62100
	result := FilterByEnterpriseType(all, "1")
	result = FilterByStartDate(result, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	result = FilterByNaceCodes(result, []string{"62100"})

	if len(result) != 1 {
		t.Fatalf("expected 1 after chaining all filters, got %d", len(result))
	}
	if result[0].EnterpriseNumber != "0100.000.001" {
		t.Errorf("expected 0100.000.001, got %s", result[0].EnterpriseNumber)
	}
	if result[0].Denomination != "Janssen, Pieter" {
		t.Errorf("expected Janssen, Pieter, got %q", result[0].Denomination)
	}
}

// indexByEnterprise builds a lookup map for easier test assertions.
func indexByEnterprise(enterprises []Enterprise) map[string]Enterprise {
	m := make(map[string]Enterprise, len(enterprises))
	for _, e := range enterprises {
		m[e.EnterpriseNumber] = e
	}
	return m
}
