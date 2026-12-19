package daemon

// Internet link: the phone link page is exposed through a Cloudflare quick
// tunnel, so anyone with the link can join from anywhere. This computer stays
// the only server; cloudflared just relays bytes. The key still travels only
// in the URL fragment, which browsers never send, so Cloudflare relays
// ciphertext it cannot read.

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var quickTunnelURL = regexp.MustCompile(`https://[a-z0-9-]+\.trycloudflare\.com`)

// cloudflaredPath finds cloudflared on PATH or in the usual per-user folders.
func cloudflaredPath() (string, error) {
	if p, err := exec.LookPath("cloudflared"); err == nil {
		return p, nil
	}
	home, _ := os.UserHomeDir()
	for _, p := range []string{
		filepath.Join(home, ".local", "bin", "cloudflared"),
		filepath.Join(home, "bin", "cloudflared"),
		`C:\Program Files (x86)\cloudflared\cloudflared.exe`,
		`C:\Program Files\cloudflared\cloudflared.exe`,
	} {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p, nil
		}
	}
	return "", errors.New("cloudflared is not installed. Install it from https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/downloads/ and try again")
}

type quickTunnel struct {
	cmd  *exec.Cmd
	URL  string
	done chan struct{}
}

// startQuickTunnel runs cloudflared for the local port and waits for its URL.
func startQuickTunnel(port int) (*quickTunnel, error) {
	bin, err := cloudflaredPath()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(bin, "tunnel", "--no-autoupdate", "--url", fmt.Sprintf("http://127.0.0.1:%d", port))
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("could not start cloudflared: %w", err)
	}
	t := &quickTunnel{cmd: cmd, done: make(chan struct{})}
	found := make(chan string, 1)
	var url, lastErr string
	go func() {
		sc := bufio.NewScanner(pr)
		for sc.Scan() {
			line := sc.Text()
			if u := quickTunnelURL.FindString(line); u != "" && url == "" {
				url = u
			}
			// the URL is printed first; links only work once the edge has a connection
			if url != "" && strings.Contains(line, "Registered tunnel connection") {
				select {
				case found <- url:
				default:
				}
			}
			if i := strings.Index(line, " ERR "); i >= 0 {
				lastErr = strings.TrimSpace(line[i+5:])
			}
		}
		close(t.done) // EOF: cloudflared has exited and its output is read
	}()
	go func() { cmd.Wait(); pw.Close() }()
	select {
	case t.URL = <-found:
		return t, nil
	case <-t.done:
		if lastErr == "" {
			lastErr = "cloudflared exited"
		}
		return nil, fmt.Errorf("internet link failed: %s", lastErr)
	case <-time.After(45 * time.Second):
		t.Stop()
		return nil, errors.New("internet link failed: cloudflared gave no address within 45 seconds (is this computer online?)")
	}
}

func (t *quickTunnel) alive() bool {
	select {
	case <-t.done:
		return false
	default:
		return true
	}
}

func (t *quickTunnel) Stop() {
	if t != nil && t.alive() {
		t.cmd.Process.Kill()
		<-t.done
	}
}
