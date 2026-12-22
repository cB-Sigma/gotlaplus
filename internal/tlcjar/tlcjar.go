// Package tlcjar locates Java and tla2tools.jar, and can download the
// pinned release of the TLA+ tools.
package tlcjar

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
)

const (
	Version = "1.7.4"
	URL     = "https://github.com/tlaplus/tlaplus/releases/download/v1.7.4/tla2tools.jar"
	SHA256  = "936a262061c914694dfd669a543be24573c45d5aa0ff20a8b96b23d01e050e88"
)

// Cached is where a downloaded jar is kept.
func Cached() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gotlaplus", "tla2tools-"+Version+".jar"), nil
}

// Find returns the jar to use: explicit if given, then GOTLA_TLA2TOOLS,
// then the cache, then a download when GOTLA_TLC_DOWNLOAD=1 or download is
// set. source names where explicit came from, for the error message.
func Find(explicit, source string, download bool) (string, error) {
	if explicit != "" {
		if _, err := os.Stat(explicit); err != nil {
			return "", fmt.Errorf("tla2tools.jar not found at %s (from %s): %v", explicit, source, err)
		}
		return explicit, nil
	}
	if p := os.Getenv("GOTLA_TLA2TOOLS"); p != "" {
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("tla2tools.jar not found at %s (from GOTLA_TLA2TOOLS): %v", p, err)
		}
		return p, nil
	}
	cache, err := Cached()
	if err == nil {
		if _, err := os.Stat(cache); err == nil {
			return cache, nil
		}
	}
	if !download && os.Getenv("GOTLA_TLC_DOWNLOAD") != "1" {
		return "", fmt.Errorf("no tla2tools.jar: point GOTLA_TLA2TOOLS at one, or set GOTLA_TLC_DOWNLOAD=1 to download TLA+ tools %s into %s", Version, cache)
	}
	if err != nil {
		return "", fmt.Errorf("cannot find a cache directory to download tla2tools.jar into: %v", err)
	}
	return cache, Download(cache)
}

// Java returns the java binary to run TLC with.
func Java() (string, error) {
	java := os.Getenv("GOTLA_JAVA")
	if java == "" {
		java = "java"
	}
	path, err := exec.LookPath(java)
	if err != nil {
		return "", fmt.Errorf("Java is needed to run TLC, but %q was not found on PATH (set GOTLA_JAVA to a java binary)", java)
	}
	return path, nil
}

// Download fetches the pinned jar to dst and verifies its checksum.
func Download(dst string) error {
	resp, err := http.Get(URL)
	if err != nil {
		return fmt.Errorf("downloading %s: %v", URL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("downloading %s: %s", URL, resp.Status)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), "tla2tools-*.part")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, h), resp.Body); err != nil {
		tmp.Close()
		return fmt.Errorf("downloading %s: %v", URL, err)
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != SHA256 {
		return fmt.Errorf("downloaded tla2tools.jar has SHA-256 %s, expected %s; not using it", got, SHA256)
	}
	return os.Rename(tmp.Name(), dst)
}
