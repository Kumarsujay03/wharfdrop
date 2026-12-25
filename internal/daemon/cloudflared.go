package daemon

// cloudflared is fetched automatically the first time an internet link is
// created, so nobody has to install anything. The version and its SHA-256
// hashes are compiled in: a tampered download is never run.

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Cloudflare supports each version for about a year: bump the version and the
// hashes together (GitHub shows a digest next to every release file).
const cloudflaredVersion = "2026.12.2"

var cloudflaredBuilds = map[string]struct{ file, sha256 string }{
	"linux/amd64":   {"cloudflared-linux-amd64", "758796d8fdea3c095a6899865e50a7a80b99d12d63a6e0e881ac14dcb1da51c2"},
	"linux/arm64":   {"cloudflared-linux-arm64", "4dcab96c353485a9b7f3919c2762f2875560553469460c821a696b6f16e2d947"},
	"darwin/amd64":  {"cloudflared-darwin-amd64.tgz", "f64432dc7b116f78f70853900cc2bb2fd8bc2d9b38acd704b23dcdce2cacfa97"},
	"darwin/arm64":  {"cloudflared-darwin-arm64.tgz", "9a01239dc2fbdb1af4b7ea7230db612069ae2e6a2ca4466ee70e18b04b7156e3"},
	"windows/amd64": {"cloudflared-windows-amd64.exe", "6957105acaf646bd45a85f651057bde93738a7124dc41d6324f8abfe530a7264"},
	// Cloudflare has no Windows ARM build; Windows 11 on ARM runs the x64 one
	"windows/arm64": {"cloudflared-windows-amd64.exe", "6957105acaf646bd45a85f651057bde93738a7124dc41d6324f8abfe530a7264"},
}

// ensureCloudflared returns an installed cloudflared, or downloads one into dir.
func ensureCloudflared(dir string, progress func(percent int)) (string, error) {
	if p, err := exec.LookPath("cloudflared"); err == nil {
		return p, nil
	}
	dst := filepath.Join(dir, "cloudflared-"+cloudflaredVersion)
	if runtime.GOOS == "windows" {
		dst += ".exe"
	}
	if _, err := os.Stat(dst); err == nil {
		return dst, nil
	}
	b, ok := cloudflaredBuilds[runtime.GOOS+"/"+runtime.GOARCH]
	if !ok {
		return "", fmt.Errorf("internet links need cloudflared, and Cloudflare has no build for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	url := "https://github.com/cloudflare/cloudflared/releases/download/" + cloudflaredVersion + "/" + b.file
	var err error
	for try := 0; try < 3; try++ {
		if err = downloadCloudflared(url, b.sha256, dst, progress); err == nil {
			return dst, nil
		}
		time.Sleep(time.Second)
	}
	return "", fmt.Errorf("could not download what internet links need. Check your internet connection and try again (%w)", err)
}

type percentWriter struct {
	done, total int64
	report      func(int)
}

func (p *percentWriter) Write(b []byte) (int, error) {
	p.done += int64(len(b))
	if p.total > 0 {
		p.report(int(p.done * 100 / p.total))
	}
	return len(b), nil
}

// downloadCloudflared saves url as the executable dst once its hash matches.
func downloadCloudflared(url, wantSHA, dst string, progress func(int)) error {
	// drop older versions and interrupted downloads
	old, _ := filepath.Glob(filepath.Join(filepath.Dir(dst), "cloudflared-*"))
	for _, p := range old {
		os.Remove(p)
	}
	resp, err := (&http.Client{Timeout: 15 * time.Minute}).Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("download: %s", resp.Status)
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), "cloudflared-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	defer tmp.Close()
	h := sha256.New()
	pw := &percentWriter{total: resp.ContentLength, report: progress}
	if _, err := io.Copy(io.MultiWriter(tmp, h, pw), io.LimitReader(resp.Body, 256<<20)); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != wantSHA {
		return errors.New("the download does not match its expected checksum")
	}
	bin := tmp
	if strings.HasSuffix(url, ".tgz") {
		if bin, err = untarCloudflared(tmp); err != nil {
			return err
		}
		defer os.Remove(bin.Name())
		defer bin.Close()
	}
	if err := bin.Close(); err != nil {
		return err
	}
	if err := os.Chmod(bin.Name(), 0o755); err != nil {
		return err
	}
	return os.Rename(bin.Name(), dst)
}

// untarCloudflared extracts the program from the macOS archive next to it.
func untarCloudflared(tgz *os.File) (*os.File, error) {
	if _, err := tgz.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	gz, err := gzip.NewReader(tgz)
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		hd, err := tr.Next()
		if err != nil {
			return nil, fmt.Errorf("cloudflared is missing from its archive: %w", err)
		}
		if hd.Typeflag != tar.TypeReg || filepath.Base(hd.Name) != "cloudflared" {
			continue
		}
		out, err := os.CreateTemp(filepath.Dir(tgz.Name()), "cloudflared-*.tmp")
		if err != nil {
			return nil, err
		}
		if _, err := io.Copy(out, tr); err != nil {
			out.Close()
			os.Remove(out.Name())
			return nil, err
		}
		return out, nil
	}
}
