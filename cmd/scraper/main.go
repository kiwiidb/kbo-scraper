package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	kbodownloader "github.com/thrustlab/kbo-scraper/kbo-downloader"
	kboparser "github.com/thrustlab/kbo-scraper/kbo-parser"
	languageenricher "github.com/thrustlab/kbo-scraper/language-enricher"
	webhookexporter "github.com/thrustlab/kbo-scraper/webhook-exporter"
)

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	// SFTP flags (fall back to env vars for Cloud Run)
	sftpHost := flag.String("sftp-host", envOrDefault("SFTP_HOST", ""), "SFTP server hostname")
	sftpPort := flag.Int("sftp-port", 22, "SFTP server port")
	sftpUser := flag.String("sftp-user", envOrDefault("SFTP_USER", ""), "SFTP username")
	sftpPass := flag.String("sftp-pass", envOrDefault("SFTP_PASS", ""), "SFTP password")
	remotePath := flag.String("remote-path", "", "Remote path to a specific KBO zip file on the SFTP server")
	remoteDir := flag.String("remote-dir", envOrDefault("REMOTE_DIR", ""), "Remote directory to scan for the latest _Update.zip (used if -remote-path is empty)")
	listRemote := flag.Bool("list", false, "List files on the SFTP server at -remote-dir (or root) and exit")

	// Local data flags (alternative to SFTP download)
	dataDir := flag.String("data-dir", "", "Path to already-extracted KBO data folder (skips SFTP download)")

	// Filter flags
	daysBack := flag.Int("days-back", 30, "Only include enterprises started within this many days")
	enterpriseType := flag.String("enterprise-type", envOrDefault("ENTERPRISE_TYPE", "1"), "Filter by TypeOfEnterprise (1=sole proprietorship, 2=legal entity)")
	naceCodes := flag.String("nace-codes", "", "Comma-separated NACE codes to filter on (empty = all)")

	// Export flags
	webhookURL := flag.String("webhook-url", envOrDefault("WEBHOOK_URL", ""), "Webhook URL to POST each record to")

	flag.Parse()

	// List mode: just list SFTP contents and exit
	if *listRemote {
		if *sftpHost == "" {
			fmt.Fprintln(os.Stderr, "-sftp-host is required with -list")
			os.Exit(1)
		}
		cfg := kbodownloader.SFTPConfig{
			Host:     *sftpHost,
			Port:     *sftpPort,
			Username: *sftpUser,
			Password: *sftpPass,
		}
		dir := *remoteDir
		if dir == "" {
			dir = "."
		}
		if err := kbodownloader.ListFiles(cfg, dir); err != nil {
			fmt.Fprintf(os.Stderr, "List failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	// Step 1: Get data directory
	dir := *dataDir
	if dir == "" {
		if *sftpHost == "" {
			fmt.Fprintln(os.Stderr, "Either -data-dir or -sftp-host must be provided")
			flag.Usage()
			os.Exit(1)
		}

		cfg := kbodownloader.SFTPConfig{
			Host:     *sftpHost,
			Port:     *sftpPort,
			Username: *sftpUser,
			Password: *sftpPass,
		}

		filePath := *remotePath
		if filePath == "" {
			if *remoteDir == "" {
				fmt.Fprintln(os.Stderr, "Either -remote-path or -remote-dir must be provided with -sftp-host")
				flag.Usage()
				os.Exit(1)
			}
			var err error
			filePath, err = kbodownloader.FindLatestUpdateFile(cfg, *remoteDir)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Find latest update file failed: %v\n", err)
				os.Exit(1)
			}
		}

		fmt.Println("Downloading KBO data from SFTP...")
		var err error
		dir, err = kbodownloader.Download(cfg, filePath, ".")
		if err != nil {
			fmt.Fprintf(os.Stderr, "Download failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Extracted to: %s\n", dir)
	}

	// Step 2: Parse
	fmt.Println("\nParsing KBO data...")
	enterprises, err := kboparser.Parse(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Parse failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Parsed %d total enterprises\n", len(enterprises))

	// Step 3: Filter
	if *enterpriseType != "" {
		enterprises = kboparser.FilterByEnterpriseType(enterprises, *enterpriseType)
		fmt.Printf("After enterprise type filter (%s): %d\n", *enterpriseType, len(enterprises))
	}

	if *daysBack > 0 {
		cutoff := time.Now().AddDate(0, 0, -*daysBack)
		enterprises = kboparser.FilterByStartDate(enterprises, cutoff)
		fmt.Printf("After date filter (last %d days): %d\n", *daysBack, len(enterprises))
	}

	if *naceCodes != "" {
		codes := strings.Split(*naceCodes, ",")
		for i := range codes {
			codes[i] = strings.TrimSpace(codes[i])
		}
		enterprises = kboparser.FilterByNaceCodes(enterprises, codes)
		fmt.Printf("After NACE code filter: %d\n", len(enterprises))
	}

	if len(enterprises) == 0 {
		fmt.Println("No enterprises match the given filters.")
		return
	}

	// Step 3b: Enrich with language based on zipcode
	languageenricher.Enrich(enterprises)

	// Print summary
	printSummary(enterprises)

	// Step 4: Export
	if *webhookURL == "" {
		fmt.Println("\nNo -webhook-url provided, skipping export.")
		return
	}

	fmt.Printf("\nExporting %d records to webhook...\n", len(enterprises))
	sent, err := webhookexporter.Export(*webhookURL, enterprises)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Export error after %d records: %v\n", sent, err)
		os.Exit(1)
	}
	fmt.Printf("Successfully exported %d records\n", sent)
}

func printSummary(enterprises []kboparser.Enterprise) {
	fmt.Printf("\n=== Summary: %d enterprises ===\n", len(enterprises))

	withAddr, withActivity, withContact := 0, 0, 0
	langCount := map[string]int{}
	for _, e := range enterprises {
		if e.Municipality != "" {
			withAddr++
		}
		if e.NaceCode != "" {
			withActivity++
		}
		if e.Email != "" || e.Tel != "" {
			withContact++
		}
		if e.Language != "" {
			langCount[e.Language]++
		}
	}

	pct := func(n int) float64 { return float64(n) / float64(len(enterprises)) * 100 }
	fmt.Printf("  With address:  %d (%.1f%%)\n", withAddr, pct(withAddr))
	fmt.Printf("  With activity: %d (%.1f%%)\n", withActivity, pct(withActivity))
	fmt.Printf("  With contact:  %d (%.1f%%)\n", withContact, pct(withContact))
	fmt.Printf("  Language: NL=%d FR=%d DE=%d NL/FR=%d\n", langCount["NL"], langCount["FR"], langCount["DE"], langCount["NL/FR"])

	limit := 5
	if len(enterprises) < limit {
		limit = len(enterprises)
	}
	fmt.Printf("\nFirst %d records:\n", limit)
	for i := 0; i < limit; i++ {
		e := enterprises[i]
		fmt.Printf("  %s | %s | %s | %s | %s | %s\n", e.EnterpriseNumber, e.Denomination, e.StartDate, e.Municipality, e.NaceCode, e.Language)
	}
}
