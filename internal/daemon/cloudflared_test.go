package daemon

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadCloudflared(t *testing.T) {
	prog := []byte("pretend program")
	var tgz bytes.Buffer
	gz := gzip.NewWriter(&tgz)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: "cloudflared", Mode: 0o755, Size: int64(len(prog)), Typeflag: tar.TypeReg})
	tw.Write(prog)
	tw.Close()
	gz.Close()
	files := map[string][]byte{"/cf": prog, "/cf.tgz": tgz.Bytes()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(files[r.URL.Path]) }))
	defer srv.Close()
	for path, body := range files {
		dir := t.TempDir()
		dst := filepath.Join(dir, "cloudflared-9")
		os.WriteFile(filepath.Join(dir, "cloudflared-8"), nil, 0o644) // an older version
		sum := sha256.Sum256(body)
		last := 0
		if err := downloadCloudflared(srv.URL+path, hex.EncodeToString(sum[:]), dst, func(p int) { last = p }); err != nil {
			t.Fatal(path, err)
		}
		if got, _ := os.ReadFile(dst); !bytes.Equal(got, prog) || last != 100 {
			t.Fatalf("%s: got %q, progress %d", path, got, last)
		}
		if left, _ := os.ReadDir(dir); len(left) != 1 {
			t.Fatalf("%s: leftovers %v", path, left)
		}
		os.Remove(dst)
		if err := downloadCloudflared(srv.URL+path, strings.Repeat("0", 64), dst, func(int) {}); err == nil {
			t.Fatal("a tampered download was accepted")
		}
		if left, _ := os.ReadDir(dir); len(left) != 0 {
			t.Fatalf("%s: a tampered download was kept: %v", path, left)
		}
	}
}

// TestRealCloudflared downloads and runs the pinned build. CI runs it on
// Linux, macOS and Windows.
func TestRealCloudflared(t *testing.T) {
	if os.Getenv("WHARFDROP_TEST_DOWNLOAD") == "" {
		t.Skip("set WHARFDROP_TEST_DOWNLOAD=1 to download cloudflared")
	}
	dir := t.TempDir()
	bin, err := ensureCloudflared(dir, func(int) {})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(bin, dir) {
		t.Skip("cloudflared is already installed here")
	}
	out, err := exec.Command(bin, "--version").CombinedOutput()
	if err != nil || !strings.Contains(string(out), cloudflaredVersion) {
		t.Fatalf("%v: %s", err, out)
	}
}
