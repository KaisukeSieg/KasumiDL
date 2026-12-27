// File de téléchargement : ajout des tâches, workers, appel de yt-dlp et fin de tâche.

package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ------------------------------------------------------------------ file d'attente

func (a *App) addURLs(urls []string) int { return a.addURLsWith(urls, "auto", nil) }

// a appeler avec a.mu verrouille
func (a *App) snapshotOpts(format string, jar []extCookie) jobOpts {
	sess := a.cfg.PixivSession
	for _, c := range jar {
		if c.Name == "PHPSESSID" && hostMatch(strings.TrimPrefix(c.Domain, "."), "pixiv.net") && c.Value != "" {
			sess = c.Value
		}
	}
	c := a.cfg
	return jobOpts{OutDir: c.OutDir, Cookies: c.Cookies, Gif: c.Gif, Format: format, Jar: jar, PixivSess: sess,
		MaxHeight: c.MaxHeight, Mp3Quality: c.Mp3Quality, Subs: c.EmbedSubs, Meta: c.EmbedMeta, Cover: c.Mp3Cover,
		GifMaxSec: c.GifMaxSec, GifWidth: c.GifWidth, GifFps: c.GifFps, RateLimit: c.RateLimit,
		PlaylistMax: c.PlaylistMax, NameTmpl: c.NameTmpl, Proxy: c.Proxy, Extra: splitArgs(c.ExtraArgs)}
}

// Liens copies / extension : "auto" suit le format par defaut choisi dans les parametres.
func (a *App) addURLsWith(urls []string, format string, jar []extCookie) int {
	return a.addJobs(urls, format, jar, false)
}

// explicit = format choisi a la main dans la fenetre (on le respecte tel quel).
func (a *App) addJobs(urls []string, format string, jar []extCookie, explicit bool) int {
	return a.addJobsOpt(urls, addOpts{Format: format, Jar: jar, Explicit: explicit})
}

type addOpts struct {
	Format   string
	Jar      []extCookie
	Explicit bool
	Queue    string // "" | night
	Name     string // fichier capture : nom propose par le navigateur
	Referrer string
	Size     int64
	Pages    []int // Pixiv : images précises de la série (n° à partir de 0)
	Pick     bool  // Pixiv : choisir les images dans KasumiDL
}

func (a *App) addJobsOpt(urls []string, ao addOpts) int {
	format, jar, explicit := ao.Format, ao.Jar, ao.Explicit
	if !validFormats[format] {
		format = "auto"
	}
	if ao.Queue != "night" {
		ao.Queue = ""
	}
	a.mu.Lock()
	if format == "auto" && !explicit {
		format = a.cfg.DefaultFormat
	}
	added := 0
	for _, u := range urls {
		a.seen[u] = true
		if a.clipHint == u {
			a.clipHint = ""
		}
		dup := false
		for _, j := range a.jobs {
			active := j.Status == "pending" || j.Status == "running"
			if j.URL == u && (active || (a.cfg.SkipDupes && j.Status == "done" && j.Format == format && format != "file")) && len(ao.Pages) == 0 && !ao.Pick {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		a.nextID++
		j := &Job{ID: a.nextID, URL: u, Site: siteLabel(u), Status: "pending", Pct: -1, Format: format, ETA: -1,
			Queue: ao.Queue, opts: a.snapshotOpts(format, jar)}
		if format == "file" { // envoye par l'extension (telechargement du navigateur)
			hdr := map[string]string{}
			if ao.Referrer != "" {
				hdr["Referer"] = ao.Referrer
			}
			j.Kind, j.req = "file", &FileReq{URL: u, Name: ao.Name, Headers: hdr, Size: ao.Size}
			if ao.Name != "" {
				j.Title = ao.Name
			}
		}
		if isModelURL(u) {
			j.Kind = "model"
		}
		if len(ao.Pages) > 0 {
			j.PxSel = append([]int(nil), ao.Pages...)
		}
		j.pxPick = ao.Pick && len(ao.Pages) == 0
		if j.Queue == "night" && !a.inNightLocked(time.Now()) {
			j.Status = "scheduled"
		} else {
			a.queue <- j.ID
		}
		a.jobs = append(a.jobs, j)
		added++
	}
	a.mu.Unlock()
	a.notify()
	if added > 0 {
		a.saveQueue()
		if ao.Queue == "night" {
			name := ao.Name
			if name == "" && len(urls) > 0 {
				name = siteLabel(urls[0])
			}
			go a.buddyEmit("dl.night", map[string]any{"name": name}, 5*time.Second)
		}
	}
	return added
}

func (a *App) find(id int) *Job {
	for _, j := range a.jobs {
		if j.ID == id {
			return j
		}
	}
	return nil
}

func (a *App) worker() {
	<-a.ready
	for id := range a.queue {
		a.mu.Lock()
		j := a.find(id)
		if j == nil || j.Status != "pending" {
			a.mu.Unlock()
			continue
		}
		a.acquireSlotLocked()      // respecte le nombre de telechargements simultanes
		if j.Status != "pending" { // annule pendant l'attente
			a.mu.Unlock()
			a.releaseSlot()
			continue
		}
		j.Status, j.Pct, j.Part, j.Count, j.Err, j.Files, j.Phase = "running", -1, 0, 0, "", nil, ""
		j.pausing, j.Speed, j.ETA, j.Hist, j.Sha, j.ShaVal = false, 0, -1, nil, "", ""
		ctx, stop := context.WithCancel(context.Background())
		j.stop = stop
		opts, ffDir, hasFF := j.opts, a.ffmpegDir, a.hasFFmpeg
		a.mu.Unlock()
		a.notify()
		a.saveQueue()
		files, msg := a.process(ctx, j, opts, ffDir, hasFF)
		if len(files) > 0 && !a.isCanceled(j) && msg == "" && (j.req == nil || !j.req.NoSort) {
			files = a.sortFiles(j, opts, files)
		}
		stop()
		a.finish(j, files, msg)
		a.releaseSlot()
	}
}

func buildArgs(u string, o jobOpts, ffDir string, hasFF bool, cookieFile string) []string {
	tmpl := nameTemplates[o.NameTmpl]
	if tmpl == "" {
		tmpl = outTmpl
	}
	args := []string{
		"--ignore-config", "--newline", "--progress", "--no-simulate",
		"--progress-template", "download:CLIPDL_PROG %(progress.downloaded_bytes)s %(progress.total_bytes)s %(progress.total_bytes_estimate)s %(progress.fragment_index)s %(progress.fragment_count)s %(progress.speed)s %(progress.eta)s",
		"--print", "video:CLIPDL_INFO %(id)j %(title)j %(uploader,uploader_id,channel)j %(thumbnail)j",
		"--print", "after_move:CLIPDL_DONE %(filepath)j",
		"--paths", "home:" + o.OutDir,
		"-o", tmpl,
		"--windows-filenames", "--trim-filenames", "150", "--no-mtime",
		"--retries", "5", "--fragment-retries", "5", "-N", "4",
	}
	if o.PlaylistMax > 0 {
		args = append(args, "--playlist-end", strconv.Itoa(o.PlaylistMax))
	}
	sortKey := "res,fps,vcodec:h264,acodec:aac"
	if o.MaxHeight > 0 {
		sortKey = fmt.Sprintf("res:%d,fps,vcodec:h264,acodec:aac", o.MaxHeight)
	}
	args = append(args, "-S", sortKey)
	if ffDir != "" {
		args = append(args, "--ffmpeg-location", ffDir)
	}
	if o.RateLimit > 0 {
		args = append(args, "-r", fmt.Sprintf("%dM", o.RateLimit))
	}
	if o.Proxy != "" {
		args = append(args, "--proxy", o.Proxy)
	}
	if o.Meta && hasFF {
		args = append(args, "--embed-metadata")
	}
	audio := o.Format == "mp3" || ((o.Format == "auto" || o.Format == "") && o.Audio)
	video := !audio && o.Format != "gif"
	if o.Subs && hasFF && video {
		args = append(args, "--write-subs", "--sub-langs", "fr.*,en.*,-live_chat", "--embed-subs")
	}
	switch {
	case audio && hasFF:
		q := "0"
		if o.Mp3Quality != "" && o.Mp3Quality != "best" {
			q = o.Mp3Quality + "K"
		}
		args = append(args, "-f", "ba/b", "-x", "--audio-format", "mp3", "--audio-quality", q)
		if o.Cover {
			args = append(args, "--embed-thumbnail", "--convert-thumbnails", "jpg")
		}
	case o.Format == "mkv" && hasFF:
		args = append(args, "-f", "bv*+ba/b", "--merge-output-format", "mkv", "--remux-video", "mkv")
	case (o.Format == "mp4" || o.Format == "gif") && hasFF:
		args = append(args, "-f", "bv*+ba/b", "--merge-output-format", "mp4", "--remux-video", "mp4")
	case hasFF:
		args = append(args, "-f", "bv*+ba/b", "--merge-output-format", "mp4")
	default:
		args = append(args, "-f", "b[ext=mp4]/b")
	}
	if cookieFile != "" {
		args = append(args, "--cookies", cookieFile)
	} else if o.Cookies != "" {
		args = append(args, "--cookies-from-browser", o.Cookies)
	}
	args = append(args, o.Extra...) // arguments avances ajoutes a la main
	return append(args, "--", u)
}

func (a *App) runYtdlp(j *Job, o jobOpts, ffDir string, hasFF bool) ([]string, string) {
	if _, err := os.Stat(a.ytdlp); err != nil {
		return nil, "Le module vidéo (yt-dlp) n'est pas installé : vérifie ta connexion puis relance KasumiDL pour l'installer. Les fichiers directs, Pixiv et les modèles marchent quand même."
	}
	_ = os.MkdirAll(o.OutDir, 0o755)
	cookieFile := ""
	if len(o.Jar) > 0 {
		cookieFile = filepath.Join(a.dataDir, fmt.Sprintf("cookies-%d.txt", j.ID))
		if writeCookieFile(cookieFile, o.Jar) == nil {
			defer os.Remove(cookieFile)
		} else {
			cookieFile = ""
		}
	}
	args := buildArgs(j.URL, o, ffDir, hasFF, cookieFile)
	a.mu.Lock()
	if a.denoPath != "" { // YouTube : yt-dlp a besoin d'un moteur JavaScript
		args = append([]string{"--js-runtimes", "deno:" + a.denoPath}, args...)
	}
	a.mu.Unlock()
	cmd := exec.Command(a.ytdlp, args...)
	hideWindow(cmd)
	cmd.Env = append(os.Environ(), "PYTHONIOENCODING=utf-8", "PYTHONUTF8=1")
	stdout, _ := cmd.StdoutPipe()
	stderr, _ := cmd.StderrPipe()
	if err := cmd.Start(); err != nil {
		return nil, "Impossible de lancer yt-dlp : " + err.Error()
	}
	a.mu.Lock()
	j.cmd = cmd
	a.mu.Unlock()

	var errLines, tail []string
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		sc := bufio.NewScanner(stderr)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			l := strings.TrimSpace(sc.Text())
			if l == "" {
				continue
			}
			if strings.HasPrefix(l, "ERROR:") {
				errLines = append(errLines, l)
			}
			tail = append(tail, l)
			if len(tail) > 15 {
				tail = tail[1:]
			}
		}
	}()

	var files []string
	var lastD float64 = -1
	lastHist := time.Time{}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "CLIPDL_PROG "):
			f := strings.Fields(line[len("CLIPDL_PROG "):])
			for len(f) < 7 {
				f = append(f, "NA")
			}
			spd, eta := num(f[5]), num(f[6])
			d, t, te, fi, fc := num(f[0]), num(f[1]), num(f[2]), num(f[3]), num(f[4])
			if t <= 0 {
				t = te
			}
			pct := -1.0
			if t > 0 && d >= 0 {
				pct = d * 100 / t
			} else if fc > 0 && fi >= 0 {
				pct = fi * 100 / fc
			}
			if pct > 100 {
				pct = 100
			}
			a.mu.Lock()
			if lastD > 0 && d >= 0 && d < lastD*0.5 { // nouveau fichier (piste audio, video suivante…)
				j.Part++
			}
			lastD = d
			j.Pct = pct
			if spd >= 0 {
				j.Speed = spd
				if time.Since(lastHist) >= time.Second {
					lastHist = time.Now()
					j.Hist = append(j.Hist, spd)
					if len(j.Hist) > 120 {
						j.Hist = j.Hist[len(j.Hist)-120:]
					}
				}
			}
			if eta >= 0 {
				j.ETA = int(eta)
			}
			if t > 0 {
				j.Size, j.Done = int64(t), int64(d)
			}
			a.mu.Unlock()
			a.notify()
		case strings.HasPrefix(line, "CLIPDL_INFO "):
			t := parseTokens(line[len("CLIPDL_INFO "):])
			for len(t) < 4 {
				t = append(t, "")
			}
			a.mu.Lock()
			j.Count++
			if j.Count == 1 {
				j.Title = cleanTitle(t[1], t[0])
				j.Uploader = t[2]
				if strings.HasPrefix(t[3], "http") {
					j.Thumb = t[3]
				}
			}
			a.mu.Unlock()
			a.notify()
		case strings.HasPrefix(line, "CLIPDL_DONE "):
			t := parseTokens(line[len("CLIPDL_DONE "):])
			if len(t) > 0 && t[0] != "" {
				files = append(files, t[0])
			}
		}
	}
	err := cmd.Wait()
	wg.Wait()

	msg := ""
	if err != nil {
		switch {
		case len(errLines) > 0:
			msg = errLines[len(errLines)-1]
		case len(tail) > 0:
			msg = tail[len(tail)-1]
		default:
			msg = err.Error()
		}
	}
	if err != nil && len(files) > 0 { // playlist partiellement reussie
		msg = ""
	}
	return files, msg
}

func (a *App) finish(j *Job, files []string, errMsg string) {
	a.mu.Lock()
	j.cmd, j.stop, j.Phase = nil, nil, ""
	j.Files = files
	j.Speed, j.Conns, j.ETA = 0, 0, -1
	switch {
	case j.canceled:
		j.Status, j.Err = "canceled", ""
		dropPartial(j)
	case j.choosing: // modele : choix des fichiers (ou deja remplace par les fichiers)
		j.choosing = false
		if j.Status != "removed" {
			j.Status, j.Err = "choose", ""
		}
	case j.pausing:
		j.Status, j.Err = "paused", ""
		if j.Queue == "night" && !a.inNightLocked(time.Now()) {
			j.Status = "scheduled" // fin de la plage de nuit : reprise la nuit prochaine
		}
	case errMsg != "":
		j.Status, j.Err = "error", errMsg
	default:
		j.Status, j.Pct = "done", 100
		j.Time, j.Old = time.Now().Unix(), false
		a.finished++
	}
	status, title, nFiles, quiet := j.Status, j.Title, len(files), a.uiFocused
	if (status == "done" && !a.cfg.NotifyDone) || (status == "error" && !a.cfg.NotifyError) {
		quiet = true
	}
	if status == "done" && len(files) > 0 {
		j.Target = files[len(files)-1]
		if j.Size <= 0 { // videos : taille des fichiers pour les statistiques
			var tot int64
			for _, f := range files {
				if fi, err := os.Stat(f); err == nil {
					tot += fi.Size()
				}
			}
			j.Size = tot
		}
	}
	if status != "done" && status != "error" {
		quiet = true
	}
	kind := j.Kind
	showDone := status == "done" && kind != "" && a.cfg.DoneWindow && !a.buddyActiveLocked()
	a.mu.Unlock()
	a.notify()
	a.saveHistory() // historique + file d'attente
	if status == "done" || status == "error" {
		go a.buddyFinished(j, status)
	}
	if status == "done" && len(files) > 0 {
		go a.galleryAdd(j, files, true)
	}
	if showDone {
		openDoneWindow(a.host, j.ID)
	}
	if quiet { // fenetre ouverte (ou notification desactivee)
		return
	}
	if title == "" {
		title = j.URL
	}
	switch status {
	case "done":
		head := "Vidéo téléchargée ✓"
		if nFiles > 1 {
			head = fmt.Sprintf("%d vidéos téléchargées ✓", nFiles)
		}
		trayNotify(head, title)
	case "error":
		trayNotify("Échec du téléchargement", title+"\nOuvre KasumiDL pour voir le détail.")
	}
}
