// Installation et mise à jour des outils : yt-dlp, ffmpeg, Deno, téléchargement et extraction.

package main

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// ------------------------------------------------------------------ installation yt-dlp / ffmpeg

// La file de téléchargement démarre (une seule fois), même si yt-dlp n'a pas pu être installé.
func (a *App) markReady() {
	a.readyOnce.Do(func() { close(a.ready) })
}

func (a *App) setupRoutine() {
	a.mu.Lock()
	a.setupBusy = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.setupBusy = false
		a.mu.Unlock()
		a.notify()
	}()

	if _, err := os.Stat(a.ytdlp); err != nil {
		if a.offline || runtime.GOOS != "windows" {
			a.setSetup(func(s *Setup) { s.Fatal = "yt-dlp introuvable (" + a.ytdlp + ")" })
			a.markReady()
			return
		}
		a.setSetup(func(s *Setup) { s.Msg, s.Pct = "Installation de yt-dlp…", 0 })
		err := download(context.Background(), ytdlpURL, a.ytdlp, nil, func(p float64) { a.setSetup(func(s *Setup) { s.Pct = p }) })
		if err != nil {
			a.setSetup(func(s *Setup) {
				s.Fatal = "Impossible de télécharger yt-dlp (" + err.Error() + "). Vérifie ta connexion puis relance KasumiDL."
			})
			a.markReady() // les fichiers directs, Pixiv et les modèles n'en ont pas besoin
			return
		}
		a.mu.Lock()
		a.cfg.LastUpdate = time.Now().Unix()
		a.saveConfigLocked()
		a.mu.Unlock()
	} else if !a.offline && time.Since(time.Unix(a.cfg.LastUpdate, 0)) > updateEach {
		a.setSetup(func(s *Setup) { s.Msg, s.Pct = "Mise à jour de yt-dlp…", -1 })
		_, _ = runQuiet(90*time.Second, a.ytdlp, "-U")
		a.mu.Lock()
		a.cfg.LastUpdate = time.Now().Unix()
		a.saveConfigLocked()
		a.mu.Unlock()
	}
	ver, _ := runQuiet(30*time.Second, a.ytdlp, "--version")

	// ffmpeg : systeme > deja installe > a installer
	ffDir, ffState := "", "missing"
	if _, err := exec.LookPath(exeName("ffmpeg")); err == nil {
		ffState = "ok"
	} else if _, err := os.Stat(filepath.Join(a.binDir, exeName("ffmpeg"))); err == nil {
		ffDir, ffState = a.binDir, "ok"
	}
	a.mu.Lock()
	a.ffmpegDir, a.hasFFmpeg = ffDir, ffState == "ok"
	a.setup.Ready, a.setup.Msg, a.setup.Pct = true, "", -1
	a.setup.Version = strings.TrimSpace(ver)
	a.setup.FFmpeg = ffState
	a.mu.Unlock()
	a.markReady()
	a.notify()

	a.setupDeno()
	if ffState == "ok" || a.offline || runtime.GOOS != "windows" {
		return
	}
	a.setSetup(func(s *Setup) {
		s.FFmpeg, s.Msg, s.Pct = "installing", "Installation de ffmpeg (meilleure qualité)…", 0
	})
	zipPath := filepath.Join(a.binDir, "ffmpeg.zip")
	err := download(context.Background(), ffmpegURL, zipPath, nil, func(p float64) { a.setSetup(func(s *Setup) { s.Pct = p }) })
	if err == nil {
		err = extractFiles(zipPath, a.binDir, "ffmpeg.exe", "ffprobe.exe")
	}
	_ = os.Remove(zipPath)
	a.mu.Lock()
	if err == nil {
		a.ffmpegDir, a.hasFFmpeg = a.binDir, true
		a.setup.FFmpeg = "ok"
	} else {
		a.setup.FFmpeg = "missing"
	}
	a.setup.Msg, a.setup.Pct = "", -1
	a.mu.Unlock()
	a.notify()
}

func runQuiet(timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	hideWindow(cmd)
	out, err := cmd.Output()
	return string(out), err
}

func download(ctx context.Context, src, dst string, hdr map[string]string, progress func(float64)) error {
	resp, err := httpGet(ctx, src, hdr)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %d sur %s", resp.StatusCode, shortURL(src))
	}
	tmp := dst + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	total := float64(resp.ContentLength)
	var done float64
	last := time.Now()
	buf := make([]byte, 256*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return werr
			}
			done += float64(n)
			if progress != nil && total > 0 && time.Since(last) > 250*time.Millisecond {
				progress(done * 100 / total)
				last = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if total > 0 && done < total {
		return errors.New("téléchargement incomplet")
	}
	_ = os.Remove(dst)
	return os.Rename(tmp, dst)
}

func extractFiles(zipPath, dir string, names ...string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()
	found := 0
	for _, f := range r.File {
		base := path.Base(f.Name)
		wanted := false
		for _, n := range names {
			wanted = wanted || base == n
		}
		if !wanted {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		tmp := filepath.Join(dir, base+".part")
		out, err := os.Create(tmp)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		out.Close()
		if err != nil {
			return err
		}
		_ = os.Remove(filepath.Join(dir, base))
		if err := os.Rename(tmp, filepath.Join(dir, base)); err != nil {
			return err
		}
		found++
	}
	if found == 0 {
		return errors.New(names[0] + " absent de l'archive")
	}
	return nil
}

// Deno : moteur JavaScript dont yt-dlp a besoin pour YouTube (depuis fin 2025).
func (a *App) setupDeno() {
	defer close(a.denoDone)
	local := filepath.Join(a.binDir, exeName("deno"))
	path, state := "", "missing"
	if _, err := os.Stat(local); err == nil {
		path, state = local, "ok"
	} else if p, err := exec.LookPath(exeName("deno")); err == nil {
		path, state = p, "ok"
	}
	if state != "ok" && !a.offline && runtime.GOOS == "windows" {
		a.setSetup(func(s *Setup) { s.Deno, s.Msg, s.Pct = "installing", "Installation du module YouTube…", 0 })
		zipPath := filepath.Join(a.binDir, "deno.zip")
		err := download(context.Background(), denoURL, zipPath, nil, func(p float64) { a.setSetup(func(s *Setup) { s.Pct = p }) })
		if err == nil {
			err = extractFiles(zipPath, a.binDir, "deno.exe")
		}
		_ = os.Remove(zipPath)
		if err == nil {
			path, state = local, "ok"
		}
	}
	a.mu.Lock()
	a.denoPath = path
	a.setup.Deno = state
	a.setup.Msg, a.setup.Pct = "", -1
	a.mu.Unlock()
	a.notify()
}
