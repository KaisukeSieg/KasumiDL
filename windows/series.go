package main

// Ranger les anciennes séries : retrouve les images d'un même post déjà téléchargées (avant le rangement en dossier)
// et les regroupe. Le numéro du post vient du nom des fichiers (« … [123456789]_p0.jpg », « 123456789_p0.png »)
// ou de l'historique de KasumiDL (fichiers sortis d'un même téléchargement). Aperçu, puis rangement, puis annulation possible.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type seriesPlan struct {
	Key   string   `json:"key"`
	Name  string   `json:"name"` // dossier qui sera créé
	Dest  string   `json:"dest"` // chemin complet du dossier
	Site  string   `json:"site"`
	Files []string `json:"files"`
	Count int      `json:"count"`
	Cover int      `json:"cover"` // n° d'entrée de galerie pour la vignette (0 = aucune)

	title, uploader, url string
	t                    int64
}

type seriesMove struct{ From, To string }

var (
	seriesMu   sync.Mutex
	seriesLast map[string]*seriesPlan // dernier aperçu
	// « artiste - titre [123456789]_p0 » (Pixiv) ou « … [123456789]_2 » (X)
	serKDL = regexp.MustCompile(`^(.*?)\s*\[(\d{5,})\]_p?(\d{1,4})$`)
	// « 123456789_p0 » (Pixiv depuis le navigateur), « 123456789_p0_master1200 »
	serPix = regexp.MustCompile(`^(\d{6,})_p(\d{1,4})(?:_master\d+)?$`)
)

// Dossiers où chercher : le dossier Images de KasumiDL et le dossier KasumiDL.
func (a *App) seriesRoots() []string {
	a.mu.Lock()
	roots := a.rootsLocked()
	out := []string{roots["images"], a.cfg.OutDir}
	a.mu.Unlock()
	var keep []string
	for _, r := range out {
		if r == "" {
			continue
		}
		dup := false
		for _, k := range keep {
			if rel, err := filepath.Rel(k, r); err == nil && !strings.HasPrefix(rel, "..") {
				dup = true // déjà couvert par un dossier parent
			}
		}
		if !dup {
			keep = append(keep, r)
		}
	}
	return keep
}

func (a *App) seriesScan() []*seriesPlan {
	type fileInfo struct {
		path, id, stem, site string
		t                    int64
	}
	groups := map[string][]fileInfo{}
	seen := map[string]bool{}
	add := func(key string, fi fileInfo) {
		if seen[fi.path] {
			return
		}
		seen[fi.path] = true
		groups[key] = append(groups[key], fi)
	}

	// 1) historique : fichiers images d'un même téléchargement
	meta := map[string]*Job{}
	a.mu.Lock()
	jobs := append([]*Job(nil), a.jobs...)
	a.mu.Unlock()
	for _, j := range jobs {
		if j.Status != "done" {
			continue
		}
		var imgs []string
		for _, f := range j.Files {
			if typeOf[strings.ToLower(filepath.Ext(f))] == "images" {
				if _, err := os.Stat(f); err == nil {
					imgs = append(imgs, f)
				}
			}
		}
		if len(imgs) < 2 {
			continue
		}
		key := "job:" + j.URL
		meta[key] = j
		for _, f := range imgs {
			add(key, fileInfo{path: f, site: j.Site, t: j.Time})
		}
	}

	// 2) noms de fichiers dans les dossiers d'images
	for _, root := range a.seriesRoots() {
		base := strings.Count(filepath.Clean(root), string(os.PathSeparator))
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if strings.Count(filepath.Clean(p), string(os.PathSeparator))-base > 5 {
					return filepath.SkipDir
				}
				return nil
			}
			ext := strings.ToLower(filepath.Ext(p))
			if typeOf[ext] != "images" || seen[p] {
				return nil
			}
			name := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
			var id, stem string
			if m := serKDL.FindStringSubmatch(name); m != nil {
				stem, id = strings.TrimSpace(m[1]), m[2]
			} else if m := serPix.FindStringSubmatch(name); m != nil {
				id = m[1]
			} else {
				return nil
			}
			info, _ := d.Info()
			var t int64
			if info != nil {
				t = info.ModTime().Unix()
			}
			add("id:"+id, fileInfo{path: p, id: id, stem: stem, site: siteFromPath(p), t: t})
			return nil
		})
	}

	// 3) un plan par série (au moins 2 images, pas déjà dans son dossier)
	var plans []*seriesPlan
	for key, fl := range groups {
		if len(fl) < 2 {
			continue
		}
		sort.Slice(fl, func(x, y int) bool { return fl[x].path < fl[y].path })
		id := fl[0].id
		var name, site, title, uploader, url string
		var t int64
		if j := meta[key]; j != nil {
			name, site, title, uploader, url, t = postFolderName(j), j.Site, j.Title, j.Uploader, j.URL, j.Time
			if pid := postID(j.URL); pid != "" {
				id = pid
			}
		} else {
			stem := fl[0].stem
			site = fl[0].site
			if stem == "" {
				stem = site
			}
			title = stem
			if stem == "" {
				name = sanitizeName("Pixiv - "+id, 90) // « 123456789_p0.png » : nom d'origine de Pixiv
				if site == "" {
					site = "Pixiv"
				}
			} else {
				name = sanitizeName(stem+" ("+id+")", 90)
			}
			if site == "Pixiv" || strings.HasPrefix(key, "id:") && serPix.MatchString(strings.TrimSuffix(filepath.Base(fl[0].path), filepath.Ext(fl[0].path))) {
				url = "https://www.pixiv.net/artworks/" + id
			}
			for _, f := range fl {
				if f.t > t {
					t = f.t
				}
			}
		}
		// dossier de départ : celui où il y a le plus d'images de la série
		dirs := map[string]int{}
		for _, f := range fl {
			dirs[filepath.Dir(f.path)]++
		}
		baseDir, best := "", -1
		for d, n := range dirs {
			if n > best || (n == best && d < baseDir) {
				baseDir, best = d, n
			}
		}
		// déjà rangée : toutes dans un même dossier qui porte le numéro du post ou le nom de la série
		// (les dossiers faits avant la 5.4.4 pouvaient avoir perdu le numéro, coupé quand le titre était long)
		if len(dirs) == 1 && alreadySeriesDir(filepath.Base(baseDir), name, id) {
			continue
		}
		var files []string
		for _, f := range fl {
			files = append(files, f.path)
		}
		plans = append(plans, &seriesPlan{Key: key, Name: name, Dest: filepath.Join(baseDir, name), Site: site,
			Files: files, Count: len(files), title: title, uploader: uploader, url: url, t: t})
	}
	sort.Slice(plans, func(x, y int) bool { return plans[x].t > plans[y].t })

	// vignette : une entrée de galerie existante pour la première image
	if g := a.gal; g != nil {
		g.mu.Lock()
		byPath := map[string]int{}
		for _, it := range g.items {
			byPath[it.Path] = it.ID
		}
		g.mu.Unlock()
		for _, p := range plans {
			p.Cover = byPath[p.Files[0]]
		}
	}
	seriesMu.Lock()
	seriesLast = map[string]*seriesPlan{}
	for _, p := range plans {
		seriesLast[p.Key] = p
	}
	seriesMu.Unlock()
	return plans
}

func alreadySeriesDir(dir, name, id string) bool {
	if id != "" && strings.Contains(dir, id) {
		return true
	}
	if dir == name {
		return true
	}
	// même début de nom (au moins 20 caractères) : c'est le dossier de cette série, avec un nom coupé
	d, n := []rune(strings.TrimSuffix(dir, "…")), []rune(name)
	k := 0
	for k < len(d) && k < len(n) && d[k] == n[k] {
		k++
	}
	return k >= 20 || (k == len(d) && k >= 8)
}

// Nom du site d'après le chemin (…\Pixiv\…, …\Twitter\…).
func siteFromPath(p string) string {
	for _, part := range strings.Split(filepath.ToSlash(filepath.Dir(p)), "/") {
		switch strings.ToLower(part) {
		case "pixiv":
			return "Pixiv"
		case "twitter", "x":
			return "X"
		case "instagram":
			return "Instagram"
		case "bluesky":
			return "Bluesky"
		}
	}
	return ""
}

func (a *App) seriesUndoFile() string { return filepath.Join(a.dataDir, "series-undo.json") }

func (a *App) seriesApply(keys []string) (int, int, error) {
	seriesMu.Lock()
	var plans []*seriesPlan
	for _, k := range keys {
		if p := seriesLast[k]; p != nil {
			plans = append(plans, p)
		}
	}
	seriesMu.Unlock()
	if len(plans) == 0 {
		return 0, 0, errors.New("rien à ranger (relance l'aperçu)")
	}
	var moves []seriesMove
	nSeries := 0
	for _, p := range plans {
		if err := os.MkdirAll(p.Dest, 0o755); err != nil {
			continue
		}
		moved := 0
		for _, f := range p.Files {
			if _, err := os.Stat(f); err != nil {
				continue
			}
			dst := uniquePath(filepath.Join(p.Dest, filepath.Base(f)))
			if err := moveFile(f, dst); err != nil {
				continue
			}
			moves = append(moves, seriesMove{From: f, To: dst})
			moved++
		}
		if moved > 0 {
			nSeries++
		}
	}
	if len(moves) == 0 {
		return 0, 0, errors.New("aucun fichier n'a pu être déplacé")
	}
	roots := a.seriesRoots()
	for _, m := range moves { // dossiers vidés (ex. PNG\Pixiv quand la série est partie dans JPG\Pixiv)
		from := filepath.Dir(m.From)
		stop := filepath.Dir(from)
		for _, r := range roots {
			if rel, err := filepath.Rel(r, from); err == nil && !strings.HasPrefix(rel, "..") && rel != "." {
				stop = r
			}
		}
		removeEmptyParents(from, stop)
	}
	b, _ := json.Marshal(map[string]any{"time": time.Now().Unix(), "moves": moves})
	_ = os.WriteFile(a.seriesUndoFile(), b, 0o644)
	a.seriesRepath(moves, false)
	for _, p := range plans {
		a.seriesIndex(p, moves)
	}
	a.gallerySave()
	a.notify()
	seriesMu.Lock()
	seriesLast = nil
	seriesMu.Unlock()
	return nSeries, len(moves), nil
}

// Ajoute à la galerie les images rangées qu'elle ne connaissait pas encore (déjà à leur nouvelle place).
func (a *App) seriesIndex(p *seriesPlan, moves []seriesMove) {
	j := &Job{Site: p.Site, Title: p.title, Uploader: p.uploader, URL: p.url, Time: p.t}
	var files []string
	for _, m := range moves {
		if filepath.Dir(m.To) == p.Dest {
			files = append(files, m.To)
		}
	}
	if len(files) >= 2 {
		a.galleryAdd(j, files, false)
	}
}

// Met à jour la galerie et l'historique après un déplacement (ou son annulation).
func (a *App) seriesRepath(moves []seriesMove, undo bool) {
	to := map[string]string{}
	for _, m := range moves {
		if undo {
			to[m.To] = m.From
		} else {
			to[m.From] = m.To
		}
	}
	if g := a.gal; g != nil {
		g.mu.Lock()
		for i := range g.items {
			it := &g.items[i]
			n, ok := to[it.Path]
			if !ok {
				continue
			}
			it.Path = n
			if it.Kind == "video" {
				continue
			}
			if undo {
				it.Album, it.AlbumName = "", ""
			} else {
				it.Album, it.AlbumName = filepath.Dir(n), filepath.Base(filepath.Dir(n))
			}
		}
		g.rev++
		g.mu.Unlock()
		a.gallerySave()
	}
	a.mu.Lock()
	for _, j := range a.jobs {
		for i, f := range j.Files {
			if n, ok := to[f]; ok {
				j.Files[i] = n
				if j.Target == f {
					j.Target = n
				}
			}
		}
	}
	a.mu.Unlock()
	a.saveHistory()
	a.notify()
}

func (a *App) seriesUndo() (int, error) {
	b, err := os.ReadFile(a.seriesUndoFile())
	if err != nil {
		return 0, errors.New("rien à annuler")
	}
	var saved struct {
		Moves []seriesMove `json:"moves"`
	}
	if json.Unmarshal(b, &saved) != nil || len(saved.Moves) == 0 {
		return 0, errors.New("rien à annuler")
	}
	var back []seriesMove
	for _, m := range saved.Moves {
		if _, err := os.Stat(m.To); err != nil {
			continue
		}
		if _, err := os.Stat(m.From); err == nil {
			continue // quelque chose a pris sa place : on ne l'écrase pas
		}
		if moveFile(m.To, m.From) == nil {
			back = append(back, m)
			removeEmptyParents(filepath.Dir(m.To), filepath.Dir(filepath.Dir(m.To)))
		}
	}
	_ = os.Remove(a.seriesUndoFile())
	if len(back) > 0 {
		a.seriesRepath(back, true)
	}
	return len(back), nil
}

func (a *App) seriesRoutes(post func(string, func(map[string]any) (any, error))) {
	post("/api/series/scan", func(map[string]any) (any, error) {
		plans := a.seriesScan()
		_, err := os.Stat(a.seriesUndoFile())
		return map[string]any{"series": plans, "canUndo": err == nil}, nil
	})
	post("/api/series/apply", func(b map[string]any) (any, error) {
		var keys []string
		if raw, ok := b["keys"].([]any); ok {
			for _, k := range raw {
				if s, ok := k.(string); ok {
					keys = append(keys, s)
				}
			}
		}
		n, files, err := a.seriesApply(keys)
		return map[string]int{"series": n, "files": files}, err
	})
	post("/api/series/undo", func(map[string]any) (any, error) {
		n, err := a.seriesUndo()
		return map[string]int{"files": n}, err
	})
}
