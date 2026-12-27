// Serveur HTTP local : routes de l'interface, actions sur les tâches, flux d'événements.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ------------------------------------------------------------------ HTTP

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		b, _ := assets.ReadFile("ui.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(b)
	})
	page := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			b, _ := assets.ReadFile(name)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(b)
		}
	}
	mux.HandleFunc("/mini", page("mini.html"))
	mux.HandleFunc("/done", page("done.html"))
	// icone de la fenetre / barre des taches : nouvelle adresse pour que le navigateur oublie l'ancien logo
	for route, file := range map[string]string{"/kasumi-icon-256.png": "icon256.png", "/kasumi-icon.png": "icon.png"} {
		file := file
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			b, _ := assets.ReadFile(file)
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Cache-Control", "no-cache")
			_, _ = w.Write(b)
		})
	}
	mux.HandleFunc("/icon.png", func(w http.ResponseWriter, r *http.Request) {
		b, _ := assets.ReadFile("icon.png")
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(b)
	})
	mux.HandleFunc("/themes/custom/", a.serveCustomTheme)
	mux.HandleFunc("/themes/", func(w http.ResponseWriter, r *http.Request) {
		b, err := assets.ReadFile("themes/" + path.Base(r.URL.Path))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "max-age=86400")
		_, _ = w.Write(b)
	})
	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "clipdl") })
	mux.HandleFunc("/api/events", a.handleEvents)
	// simple compteur, sans titre ni lien : les compagnons de bureau fêtent chaque fin de téléchargement
	mux.HandleFunc("/api/tally", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		n := a.finished
		a.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]int64{"done": n})
	})
	a.buddyRoutes(mux)
	mux.HandleFunc("/api/thumb", handleThumb)

	post := func(p string, h func(body map[string]any) (any, error)) {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.Header.Get("X-ClipDL") != "1" {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			body := map[string]any{}
			_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body)
			res, err := h(body)
			w.Header().Set("Content-Type", "application/json")
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			_ = json.NewEncoder(w).Encode(res)
		})
	}

	a.galleryRoutes(mux, post)
	a.seriesRoutes(post)

	post("/api/add", func(b map[string]any) (any, error) {
		s, _ := b["text"].(string)
		format, _ := b["format"].(string)
		var jar []extCookie
		if raw, ok := b["cookies"]; ok {
			bs, _ := json.Marshal(raw)
			_ = json.Unmarshal(bs, &jar)
		}
		for _, c := range jar { // l'extension nous donne la session Pixiv au passage
			if c.Name == "PHPSESSID" && hostMatch(strings.TrimPrefix(c.Domain, "."), "pixiv.net") {
				a.maybeSetPixiv(c.Value)
			}
		}
		var urls []string
		if format == "file" { // téléchargement du navigateur : l'adresse exacte, sans rien couper ni développer
			urls = browserURL(s)
		} else {
			urls = extractURLs(expandBatch(s))
		}
		ao := addOpts{Format: format, Jar: jar}
		ao.Explicit, _ = b["explicit"].(bool)
		ao.Queue, _ = b["queue"].(string)
		ao.Name, _ = b["name"].(string)
		ao.Referrer, _ = b["referrer"].(string)
		ao.Size = int64(toFloat(b["size"]))
		ao.Pick, _ = b["pick"].(bool)
		if raw, ok := b["pages"].([]any); ok {
			for _, v := range raw {
				if n := int(toFloat(v)); n >= 0 && n < 1000 {
					ao.Pages = append(ao.Pages, n)
				}
			}
		}
		return map[string]int{"found": len(urls), "added": a.addJobsOpt(urls, ao)}, nil
	})
	// reglages lus par l'extension (capture des telechargements du navigateur)
	post("/api/extcfg", func(map[string]any) (any, error) {
		a.mu.Lock()
		defer a.mu.Unlock()
		return map[string]any{"capture": a.cfg.Capture, "minMB": a.cfg.CaptureMinMB, "skip": a.cfg.CaptureSkip, "version": appVersion}, nil
	})
	post("/api/power", func(b map[string]any) (any, error) {
		if c, _ := b["cancel"].(bool); c {
			a.cancelPower()
			return nil, nil
		}
		v, _ := b["afterDone"].(string)
		if v != "" && v != "sleep" && v != "shutdown" {
			return nil, errors.New("choix inconnu")
		}
		a.mu.Lock()
		a.afterDone = v
		a.mu.Unlock()
		a.notify()
		return nil, nil
	})
	post("/api/pixiv/pick", func(b map[string]any) (any, error) {
		var pages []int
		if raw, ok := b["pages"].([]any); ok {
			for _, v := range raw {
				pages = append(pages, int(toFloat(v)))
			}
		}
		return nil, a.choosePixivPages(int(toFloat(b["id"])), pages)
	})
	// images d'une série Pixiv, pour la choisir depuis l'extension
	mux.HandleFunc("/api/pixiv/pages", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-ClipDL") != "1" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		id := r.URL.Query().Get("id")
		if !regexp.MustCompile(`^\d{3,12}$`).MatchString(id) {
			http.Error(w, "id", http.StatusBadRequest)
			return
		}
		a.mu.Lock()
		sess := a.cfg.PixivSession
		a.mu.Unlock()
		var info pxIllust
		var pages []struct {
			Urls          struct{ ThumbMini, Small, Regular string }
			Width, Height int
		}
		out := map[string]any{}
		if err := pixivAPI(r.Context(), sess, "illust/"+id, &info); err != nil {
			out["error"] = err.Error()
		} else if err := pixivAPI(r.Context(), sess, "illust/"+id+"/pages", &pages); err != nil {
			out["error"] = err.Error()
		} else {
			var list []PxPage
			for i, p := range pages {
				list = append(list, PxPage{I: i, W: p.Width, H: p.Height, T: firstNonEmpty(p.Urls.Small, p.Urls.Regular, p.Urls.ThumbMini)})
			}
			out["title"], out["user"], out["pages"], out["ugoira"] = info.IllustTitle, info.UserName, list, info.IllustType == 2
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	// miniatures des images d'une série Pixiv (Pixiv exige son en-tête Referer, impossible depuis une <img>)
	mux.HandleFunc("/api/pxthumb", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.Atoi(r.URL.Query().Get("id"))
		i, _ := strconv.Atoi(r.URL.Query().Get("i"))
		a.mu.Lock()
		j := a.find(id)
		src, sess := "", a.cfg.PixivSession
		if u := r.URL.Query().Get("u"); u != "" {
			src = u // depuis l'extension : adresse directe (seulement i.pximg.net, vérifié plus bas)
		} else if j != nil && i >= 0 && i < len(j.PxPages) {
			src, sess = j.PxPages[i].T, j.opts.PixivSess
		}
		a.mu.Unlock()
		if !strings.HasPrefix(src, "https://i.pximg.net/") {
			http.NotFound(w, r)
			return
		}
		req, _ := http.NewRequestWithContext(r.Context(), "GET", src, nil)
		for k, v := range pixivHeaders(sess) {
			req.Header.Set(k, v)
		}
		resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
		w.Header().Set("Cache-Control", "max-age=3600")
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	})
	post("/api/model", func(b map[string]any) (any, error) {
		id := int(toFloat(b["id"]))
		var files []string
		if raw, ok := b["files"].([]any); ok {
			for _, x := range raw {
				if s, ok := x.(string); ok {
					files = append(files, s)
				}
			}
		}
		dest, _ := b["dest"].(string)
		return nil, a.chooseModelFiles(id, files, dest)
	})
	post("/api/pixiv", func(b map[string]any) (any, error) {
		switch act, _ := b["action"].(string); act {
		case "set":
			sess, _ := b["session"].(string)
			sess = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(sess), "PHPSESSID="))
			if sess == "" {
				return nil, errors.New("session vide")
			}
			a.setPixivSession(sess)
		case "sync": // envoye par l'extension quand la session change
			sess, _ := b["session"].(string)
			a.maybeSetPixiv(sess)
		case "logout":
			a.mu.Lock()
			a.cfg.PixivSession = ""
			a.pixiv = PixivState{}
			a.saveConfigLocked()
			a.mu.Unlock()
			a.notify()
		case "openlogin":
			return nil, shellOpen("https://accounts.pixiv.net/login")
		}
		return nil, nil
	})
	post("/api/openroot", func(b map[string]any) (any, error) {
		cat, _ := b["cat"].(string)
		a.mu.Lock()
		d, ok := a.rootsLocked()[cat]
		a.mu.Unlock()
		if !ok {
			return nil, errors.New("dossier inconnu")
		}
		_ = os.MkdirAll(d, 0o755)
		return nil, shellOpen(d)
	})
	post("/api/focus", func(b map[string]any) (any, error) {
		f, _ := b["focused"].(bool)
		a.mu.Lock()
		a.uiFocused = f
		a.mu.Unlock()
		return nil, nil
	})
	post("/api/update", func(b map[string]any) (any, error) {
		switch act, _ := b["action"].(string); act {
		case "install":
			go a.installUpdate()
		case "check":
			return nil, a.checkUpdate(true)
		case "page":
			page := "https://github.com/KaisukeSieg/KasumiDL/releases"
			a.mu.Lock()
			if a.upd != nil && a.upd.Page != "" {
				page = a.upd.Page
			}
			a.mu.Unlock()
			return nil, shellOpen(page)
		case "dismiss":
			a.mu.Lock()
			if a.upd != nil && a.upd.State != "downloading" && a.upd.State != "installing" {
				a.upd = nil
			}
			a.mu.Unlock()
			a.notify()
		}
		return nil, nil
	})
	post("/api/theme", func(b map[string]any) (any, error) {
		switch act, _ := b["action"].(string); act {
		case "add":
			id, err := a.addCustomTheme()
			return map[string]string{"id": id}, err
		case "remove":
			id, _ := b["id"].(string)
			a.removeCustomTheme(id)
		}
		return nil, nil
	})
	post("/api/open", func(map[string]any) (any, error) {
		a.openWindow()
		return nil, nil
	})
	post("/api/extension", func(map[string]any) (any, error) {
		go a.installExtension()
		return nil, nil
	})
	post("/api/action", func(b map[string]any) (any, error) {
		id := int(toFloat(b["id"]))
		act, _ := b["action"].(string)
		return nil, a.action(id, act)
	})
	post("/api/clear", func(map[string]any) (any, error) {
		a.mu.Lock()
		keep := a.jobs[:0]
		for _, j := range a.jobs {
			if j.Status != "done" && j.Status != "canceled" {
				keep = append(keep, j)
			}
		}
		a.jobs = keep
		a.mu.Unlock()
		a.notify()
		a.saveHistory()
		return nil, nil
	})
	post("/api/maint", func(b map[string]any) (any, error) {
		act, _ := b["action"].(string)
		return a.maintenance(act)
	})
	post("/api/config", func(b map[string]any) (any, error) {
		err := a.applyConfig(b)
		if _, ok := b["buddy"]; ok {
			go a.buddySync()
		} else if _, ok := b["buddyCorner"]; ok {
			go a.buddySync()
		}
		return nil, err
	})
	post("/api/buddy/test", func(b map[string]any) (any, error) {
		id, _ := b["id"].(string)
		if !strings.HasPrefix(id, "dl.") {
			id = "dl.done"
		}
		a.mu.Lock()
		on, open := a.cfg.Buddy, a.buddy.open || os.Getenv("CLIPDL_BUDDY_TEST") != ""
		delete(a.buddy.last, id)
		a.mu.Unlock()
		if !on {
			return nil, errors.New("active d'abord les compagnons")
		}
		if !open {
			go a.buddySync()
			time.Sleep(1500 * time.Millisecond)
		}
		a.buddyEmit(id, map[string]any{"name": "Kasumi & Béa.mp4", "count": 12, "err": "Ce post ne contient pas de vidéo.", "site": "X",
			"speed": "24,0 Mo/s", "size": "3,20 Go", "free": "4,2 Go", "version": appVersion, "dest": "ComfyUI › loras"}, 0)
		return nil, nil
	})
	post("/api/buddy/folder", func(map[string]any) (any, error) {
		_ = os.MkdirAll(a.chibiDir(), 0o755)
		return nil, shellOpen(a.chibiDir())
	})
	post("/api/hint", func(b map[string]any) (any, error) {
		a.mu.Lock()
		h := a.clipHint
		a.clipHint = ""
		a.mu.Unlock()
		if accept, _ := b["accept"].(bool); accept && h != "" {
			a.addURLs([]string{h})
		}
		a.notify()
		return nil, nil
	})
	post("/api/closewin", func(b map[string]any) (any, error) {
		label, _ := b["label"].(string)
		if strings.HasPrefix(label, "done-") || label == "mini" {
			closeWindow(label)
		}
		return nil, nil
	})
	post("/api/mini", func(map[string]any) (any, error) {
		openMiniWindow(a.host)
		return nil, nil
	})
	post("/api/pickdir", func(b map[string]any) (any, error) {
		target, _ := b["target"].(string)
		a.mu.Lock()
		cur := a.cfg.OutDir
		switch target {
		case "comfyDir":
			cur = a.modelDirsLocked().Comfy
		case "lmstudioDir":
			cur = a.modelDirsLocked().LMStudio
		}
		a.mu.Unlock()
		d, err := pickFolder(cur)
		if err != nil || d == "" {
			return map[string]bool{"changed": false}, err
		}
		if target == "comfyDir" || target == "lmstudioDir" {
			return map[string]bool{"changed": true}, a.applyConfig(map[string]any{target: d})
		}
		a.mu.Lock()
		a.cfg.OutDir = d
		a.saveConfigLocked()
		a.mu.Unlock()
		a.notify()
		return map[string]bool{"changed": true}, nil
	})
	post("/api/quit", func(map[string]any) (any, error) {
		go func() { time.Sleep(200 * time.Millisecond); a.quit() }()
		return nil, nil
	})
	post("/api/opendir", func(map[string]any) (any, error) {
		a.mu.Lock()
		d := a.cfg.OutDir
		a.mu.Unlock()
		_ = os.MkdirAll(d, 0o755)
		return nil, shellOpen(d)
	})

	// protection : uniquement depuis notre propre origine (anti DNS-rebinding)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Host
		if h != a.host && h != strings.Replace(a.host, "127.0.0.1", "localhost", 1) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func toFloat(v any) float64 {
	f, _ := v.(float64)
	return f
}

func (a *App) action(id int, act string) error {
	a.mu.Lock()
	j := a.find(id)
	if j == nil {
		a.mu.Unlock()
		return errors.New("introuvable")
	}
	var file string
	if len(j.Files) > 0 {
		file = j.Files[len(j.Files)-1]
	}
	switch act {
	case "retry": // aussi « re-telecharger » un fichier deja termine
		if j.Status == "error" || j.Status == "canceled" || j.Status == "done" {
			if j.Status == "done" && j.req != nil {
				j.req.Target = "" // nouveau fichier (l'ancien reste)
			}
			j.Status, j.Err, j.Pct, j.Part, j.canceled, j.Files, j.Old = "pending", "", -1, 0, false, nil, false
			j.opts = a.snapshotOpts(j.Format, j.opts.Jar)
			a.queue <- j.ID
		}
	case "pause":
		a.pauseLocked(j)
	case "resume":
		a.resumeLocked(j)
	case "night": // a faire cette nuit
		if j.Status == "pending" || j.Status == "paused" || j.Status == "error" || j.Status == "scheduled" {
			j.Queue, j.Err = "night", ""
			if a.inNightLocked(time.Now()) {
				if j.Status != "pending" {
					j.Status = "pending"
					a.queue <- j.ID
				}
			} else {
				j.Status = "scheduled"
			}
		}
	case "now": // sortir de la file de nuit
		j.Queue = ""
		if j.Status == "scheduled" || j.Status == "paused" {
			j.Status, j.Err = "pending", ""
			a.queue <- j.ID
		}
	case "verify": // empreinte SHA-256 d'un fichier termine
		if j.Status != "done" || file == "" {
			a.mu.Unlock()
			return errors.New("aucun fichier")
		}
		go func() { _ = a.verifyFile(context.Background(), j, file, "") }()
	case "cancel":
		switch j.Status {
		case "pending", "paused", "scheduled", "choose":
			j.Status = "canceled"
			dropPartial(j)
		case "running":
			j.canceled = true
			if j.stop != nil {
				j.stop()
			}
			if j.cmd != nil && j.cmd.Process != nil {
				killTree(j.cmd.Process.Pid)
			}
		}
	case "remove":
		if j.Status == "running" {
			a.mu.Unlock()
			return errors.New("en cours")
		}
		dropPartial(j)
		j.Status = "removed"
		for i, x := range a.jobs {
			if x.ID == id {
				a.jobs = append(a.jobs[:i], a.jobs[i+1:]...)
				break
			}
		}
		defer a.saveHistory()
	case "open", "reveal":
		a.mu.Unlock()
		if file == "" {
			return errors.New("aucun fichier")
		}
		if _, err := os.Stat(file); err != nil {
			return errors.New("fichier déplacé ou supprimé")
		}
		if act == "open" {
			return shellOpen(file)
		}
		return reveal(file)
	}
	a.mu.Unlock()
	a.notify()
	a.saveQueue()
	return nil
}

func (a *App) handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no stream", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	ch := make(chan []byte, 8)
	a.mu.Lock()
	a.clients[ch] = struct{}{}
	a.lastSeen = time.Now()
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.clients, ch)
		a.lastSeen = time.Now()
		if len(a.clients) == 0 {
			a.uiFocused = false
		}
		a.mu.Unlock()
		go a.maybeTellBackground()
	}()
	fmt.Fprintf(w, "retry: 1000\ndata: %s\n\n", a.stateJSON())
	fl.Flush()
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case m := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", m)
			fl.Flush()
		case <-ping.C:
			_, _ = io.WriteString(w, ": ping\n\n")
			fl.Flush()
		}
	}
}

// Premiere fermeture de la fenetre : on explique que ClipDL continue en arriere-plan.
func (a *App) maybeTellBackground() {
	time.Sleep(3 * time.Second)
	a.mu.Lock()
	tell := len(a.clients) == 0 && a.cfg.Background && !a.cfg.ToldBack
	if tell {
		a.cfg.ToldBack = true
		a.saveConfigLocked()
	}
	a.mu.Unlock()
	if tell {
		trayNotify("KasumiDL reste actif ici", "Il continue d'attraper les liens copiés. Clic sur l'icône pour le rouvrir, clic droit → Quitter pour le fermer.")
	}
}

var (
	diskMu   sync.Mutex
	diskPath string
	diskAt   time.Time
	diskVal  int64 = -1
)

// cachedDiskFree : espace libre du disque, rafraichi toutes les 15 s au plus.
func cachedDiskFree(path string) int64 {
	diskMu.Lock()
	defer diskMu.Unlock()
	if path != diskPath || time.Since(diskAt) > 15*time.Second {
		diskPath, diskAt = path, time.Now()
		if v, err := diskFree(path); err == nil {
			diskVal = v
		} else {
			diskVal = -1
		}
	}
	return diskVal
}
