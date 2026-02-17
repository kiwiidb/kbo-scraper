package webhookexporter

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	kboparser "github.com/thrustlab/kbo-scraper/kbo-parser"
)

// Export sends each enterprise record as a JSON POST to the webhook URL.
// Retries on 429 rate limits with exponential backoff. Returns the number
// of successfully sent records.
func Export(webhookURL string, enterprises []kboparser.Enterprise) (int, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	sent := 0

	for i, ent := range enterprises {
		// Convert DD-MM-YYYY to MM/DD/YYYY
		startDate := ent.StartDate
		if !ent.StartDateParsed.IsZero() {
			startDate = ent.StartDateParsed.Format("01-02-2006")
		}

		payload := map[string]string{
			"EnterpriseNumber":   ent.EnterpriseNumber,
			"Denomination":       ent.Denomination,
			"Status":             ent.Status,
			"JuridicalSituation": ent.JuridicalSituation,
			"StartDate":          startDate,
			"FoundingDate":       ent.FoundingDate,
			"FullAddress":        ent.FullAddress,
			"Street":             ent.Street,
			"Zipcode":            ent.Zipcode,
			"Municipality":       ent.Municipality,
			"NaceCode":           ent.NaceCode,
			"NaceDescription":    ent.NaceDescription,
			"Email":              ent.Email,
			"Tel":                ent.Tel,
			"Web":                ent.Web,
			"AddressType":        ent.AddressType,
			"Language":           ent.Language,
		}

		body, err := json.Marshal(payload)
		if err != nil {
			return sent, fmt.Errorf("marshal record %d: %w", i, err)
		}

		// Retry loop for rate limits
		backoff := 2 * time.Second
		for attempt := 0; attempt < 5; attempt++ {
			resp, err := client.Post(webhookURL, "application/json", bytes.NewReader(body))
			if err != nil {
				return sent, fmt.Errorf("post record %d (%s): %w", i, ent.EnterpriseNumber, err)
			}
			resp.Body.Close()

			if resp.StatusCode == 429 {
				fmt.Printf("Rate limited at record %d, waiting %s...\n", i, backoff)
				time.Sleep(backoff)
				backoff *= 2
				continue
			}

			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				return sent, fmt.Errorf("record %d (%s): webhook returned status %d", i, ent.EnterpriseNumber, resp.StatusCode)
			}

			// Success
			break
		}

		sent++
		if (i+1)%50 == 0 {
			fmt.Printf("Sent %d/%d records\n", i+1, len(enterprises))
		}

		// Small delay between requests to avoid hitting rate limits
		time.Sleep(200 * time.Millisecond)
	}

	return sent, nil
}
