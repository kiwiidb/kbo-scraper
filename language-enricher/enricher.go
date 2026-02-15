package languageenricher

import (
	"strconv"

	kboparser "github.com/thrustlab/kbo-scraper/kbo-parser"
)

// German-speaking community: 9 municipalities in the East Cantons.
// Postcodes: Eupen (4700-4701), Lontzen (4710-4711), Kelmis (4720-4728),
// Raeren (4730-4731), Bütgenbach (4750), Büllingen (4760-4761),
// Amel (4770-4771), Sankt Vith (4780-4784), Burg-Reuland (4790-4791).
var germanPostcodes = map[int]bool{
	4700: true, 4701: true,
	4710: true, 4711: true,
	4720: true, 4721: true, 4728: true,
	4730: true, 4731: true,
	4750: true,
	4760: true, 4761: true,
	4770: true, 4771: true,
	4780: true, 4782: true, 4783: true, 4784: true,
	4790: true, 4791: true,
}

// Language returns the language code for a Belgian postal code.
// Returns "NL" (Dutch), "FR" (French), "DE" (German), "NL/FR" (Brussels), or "" if unknown.
func Language(zipcode string) string {
	z, err := strconv.Atoi(zipcode)
	if err != nil || z < 1000 || z > 9999 {
		return ""
	}

	// German-speaking community (within Walloon region)
	if germanPostcodes[z] {
		return "DE"
	}

	prefix := z / 100 // first 2 digits

	switch {
	// Brussels Capital Region: 10xx, 11xx, 12xx
	case prefix >= 10 && prefix <= 12:
		return "NL/FR"

	// Walloon Brabant: 13xx, 14xx
	case prefix >= 13 && prefix <= 14:
		return "FR"

	// Flemish Brabant: 15xx-19xx
	case prefix >= 15 && prefix <= 19:
		return "NL"

	// Antwerp: 20xx-29xx
	case prefix >= 20 && prefix <= 29:
		return "NL"

	// Limburg + Flemish Brabant east: 30xx-39xx
	case prefix >= 30 && prefix <= 39:
		return "NL"

	// Liège: 40xx-49xx (minus German-speaking, handled above)
	case prefix >= 40 && prefix <= 49:
		return "FR"

	// Namur: 50xx-56xx
	case prefix >= 50 && prefix <= 56:
		return "FR"

	// Hainaut + Luxembourg: 60xx-79xx
	case prefix >= 60 && prefix <= 79:
		return "FR"

	// West Flanders: 80xx-89xx
	case prefix >= 80 && prefix <= 89:
		return "NL"

	// East Flanders: 90xx-99xx
	case prefix >= 90 && prefix <= 99:
		return "NL"
	}

	return ""
}

// Enrich adds the Language field to each enterprise based on its Zipcode.
func Enrich(enterprises []kboparser.Enterprise) {
	for i := range enterprises {
		enterprises[i].Language = Language(enterprises[i].Zipcode)
	}
}
