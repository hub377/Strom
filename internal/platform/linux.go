package platform

import (
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Linux is the freedesktop implementation (used on every non-darwin OS).
type Linux struct {
	Log *log.Logger
}

func (l *Linux) Open(p string) error   { return start("xdg-open", p) }
func (l *Linux) Reveal(p string) error { return start("xdg-open", filepath.Dir(p)) }

func (l *Linux) Terminal(p string) error {
	for _, t := range []string{"x-terminal-emulator", "gnome-terminal", "konsole", "xfce4-terminal", "xterm"} {
		if _, err := exec.LookPath(t); err == nil {
			cmd := exec.Command(t)
			cmd.Dir = p
			if err := cmd.Start(); err != nil {
				return err
			}
			go cmd.Wait()
			return nil
		}
	}
	return fmt.Errorf("No terminal app found")
}

// Trash moves p into ~/.local/share/Trash/files and writes a .trashinfo file.
func (l *Linux) Trash(p string) (string, error) {
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dataHome = filepath.Join(home, ".local", "share")
	}
	trash := filepath.Join(dataHome, "Trash")
	files := filepath.Join(trash, "files")
	infos := filepath.Join(trash, "info")
	if err := os.MkdirAll(files, 0o700); err != nil {
		return "", err
	}
	os.MkdirAll(infos, 0o700)
	target, err := trashByRename(p, files)
	if target == "" {
		return "", err
	}
	u := url.URL{Path: p}
	info := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n",
		u.EscapedPath(), time.Now().Format("2006-01-02T15:04:05"))
	os.WriteFile(filepath.Join(infos, filepath.Base(target)+".trashinfo"), []byte(info), 0o600)
	return target, err
}

// LaunchBrowser opens url as an app window (Chromium-family --app mode when
// available, else the default browser).
func LaunchBrowser(url string, logger *log.Logger) error {
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}
	if runtime.GOOS == "darwin" {
		return launchDarwin(url, logger)
	}
	for _, b := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "brave-browser"} {
		if _, err := exec.LookPath(b); err == nil {
			args := append([]string{"--app=" + url, "--window-size=1280,800"}, ChromeQuietFlags...)
			if cfg, err := os.UserConfigDir(); err == nil {
				args = append(args, "--user-data-dir="+filepath.Join(cfg, "strom", "browser"))
			}
			if err := start(b, args...); err == nil {
				return nil
			} else {
				logger.Printf("launching %s failed: %v", b, err)
			}
		}
	}
	if strings.TrimSpace(url) == "" {
		return fmt.Errorf("Empty URL")
	}
	return start("xdg-open", url)
}
