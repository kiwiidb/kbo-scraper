package kbodownloader

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

var updateFilePattern = regexp.MustCompile(`^KboOpenData_\d{4}_(\d{4}_\d{2}_\d{2})_Update\.zip$`)

type SFTPConfig struct {
	Host     string
	Port     int
	Username string
	Password string
}

// ListFiles connects to the SFTP server and lists all files in the given
// remote directory, printing name, size, and modification time.
func ListFiles(cfg SFTPConfig, remoteDir string) error {
	client, closer, err := dialSFTP(cfg)
	if err != nil {
		return err
	}
	defer closer()

	entries, err := client.ReadDir(remoteDir)
	if err != nil {
		return fmt.Errorf("list remote dir %q: %w", remoteDir, err)
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	for _, entry := range entries {
		typeChar := "-"
		if entry.IsDir() {
			typeChar = "d"
		}
		fmt.Printf("%s %10d  %s  %s\n", typeChar, entry.Size(), entry.ModTime().Format("2006-01-02 15:04"), entry.Name())
	}
	fmt.Printf("\n%d entries\n", len(entries))
	return nil
}

// FindLatestUpdateFile connects to the SFTP server and finds the most recent
// KboOpenData_NNNN_YYYY_MM_DD_Update.zip file in the given remote directory.
// Returns the full remote path to the file.
func FindLatestUpdateFile(cfg SFTPConfig, remoteDir string) (string, error) {
	client, closer, err := dialSFTP(cfg)
	if err != nil {
		return "", err
	}
	defer closer()

	entries, err := client.ReadDir(remoteDir)
	if err != nil {
		return "", fmt.Errorf("list remote dir %q: %w", remoteDir, err)
	}

	type updateFile struct {
		name string
		date time.Time
	}
	var matches []updateFile

	for _, entry := range entries {
		m := updateFilePattern.FindStringSubmatch(entry.Name())
		if m == nil {
			continue
		}
		d, err := time.Parse("2006_01_02", m[1])
		if err != nil {
			continue
		}
		matches = append(matches, updateFile{name: entry.Name(), date: d})
	}

	if len(matches) == 0 {
		return "", fmt.Errorf("no _Update.zip files found in %q", remoteDir)
	}

	sort.Slice(matches, func(i, j int) bool {
		return matches[i].date.After(matches[j].date)
	})

	latest := matches[0]
	path := remoteDir + "/" + latest.name
	fmt.Printf("Found latest update file: %s (%s)\n", latest.name, latest.date.Format("2006-01-02"))
	return path, nil
}

// dialSFTP establishes an SFTP connection and returns the client plus a
// cleanup function that closes both the SFTP client and SSH connection.
func dialSFTP(cfg SFTPConfig) (*sftp.Client, func(), error) {
	sshConfig := &ssh.ClientConfig{
		User: cfg.Username,
		Auth: []ssh.AuthMethod{
			ssh.Password(cfg.Password),
			ssh.KeyboardInteractive(func(user, instruction string, questions []string, echos []bool) ([]string, error) {
				answers := make([]string, len(questions))
				for i := range answers {
					answers[i] = cfg.Password
				}
				return answers, nil
			}),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	}

	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	conn, err := ssh.Dial("tcp", addr, sshConfig)
	if err != nil {
		return nil, nil, fmt.Errorf("ssh dial: %w", err)
	}

	client, err := sftp.NewClient(conn)
	if err != nil {
		conn.Close()
		return nil, nil, fmt.Errorf("sftp client: %w", err)
	}

	closer := func() {
		client.Close()
		conn.Close()
	}
	return client, closer, nil
}

// Download connects to the SFTP server, downloads the specified remote file
// to a local zip, then extracts it. Returns the path to the extracted folder.
func Download(cfg SFTPConfig, remoteFilePath, localDir string) (string, error) {
	client, closer, err := dialSFTP(cfg)
	if err != nil {
		return "", err
	}
	defer closer()

	remoteFile, err := client.Open(remoteFilePath)
	if err != nil {
		return "", fmt.Errorf("open remote file %q: %w", remoteFilePath, err)
	}
	defer remoteFile.Close()

	zipFileName := filepath.Base(remoteFilePath)
	localZipPath := filepath.Join(localDir, zipFileName)

	localFile, err := os.Create(localZipPath)
	if err != nil {
		return "", fmt.Errorf("create local file: %w", err)
	}
	defer localFile.Close()

	if _, err := io.Copy(localFile, remoteFile); err != nil {
		return "", fmt.Errorf("download file: %w", err)
	}
	localFile.Close()

	// Extract into a subdirectory named after the zip (without .zip extension)
	extractDir := filepath.Join(localDir, strings.TrimSuffix(zipFileName, ".zip"))
	if err := os.MkdirAll(extractDir, 0o755); err != nil {
		return "", fmt.Errorf("create extract dir: %w", err)
	}

	extractedDir, err := Unzip(localZipPath, extractDir)
	if err != nil {
		return "", fmt.Errorf("unzip: %w", err)
	}

	return extractedDir, nil
}

// Unzip extracts a zip file into destDir. Returns the path to the top-level
// extracted folder (e.g. KboOpenData_0269_2026_02_11_Update).
// If the zip has no top-level folder, files are extracted directly into destDir.
func Unzip(zipPath, destDir string) (string, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", fmt.Errorf("open zip: %w", err)
	}
	defer r.Close()

	absDestDir, err := filepath.Abs(destDir)
	if err != nil {
		return "", err
	}

	// Check if zip has a common top-level directory
	hasTopDir := false
	if len(r.File) > 0 {
		first := r.File[0].Name
		if strings.Contains(first, "/") {
			prefix := strings.SplitN(first, "/", 2)[0] + "/"
			hasTopDir = true
			for _, f := range r.File[1:] {
				if !strings.HasPrefix(f.Name, prefix) {
					hasTopDir = false
					break
				}
			}
		}
	}

	var topDir string

	for _, f := range r.File {
		target := filepath.Join(absDestDir, f.Name)
		// Prevent zip-slip
		if !strings.HasPrefix(filepath.Clean(target), absDestDir+string(os.PathSeparator)) {
			return "", fmt.Errorf("illegal file path in zip: %s", f.Name)
		}

		if topDir == "" && hasTopDir {
			parts := strings.SplitN(f.Name, "/", 2)
			if len(parts) > 0 {
				topDir = parts[0]
			}
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return "", err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "", err
		}

		outFile, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode())
		if err != nil {
			return "", err
		}

		rc, err := f.Open()
		if err != nil {
			outFile.Close()
			return "", err
		}

		if _, err := io.Copy(outFile, rc); err != nil {
			rc.Close()
			outFile.Close()
			return "", err
		}
		rc.Close()
		outFile.Close()
	}

	if topDir == "" {
		return absDestDir, nil
	}
	return filepath.Join(absDestDir, topDir), nil
}
