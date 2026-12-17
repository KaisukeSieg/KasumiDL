package main

// Galerie : toutes les images, GIF et vidéos téléchargées, avec les séries d'un même post regroupées en album.
// Index dans gallery.json (dossier de KasumiDL) : il reste même quand on vide la liste des téléchargements.
// Les fichiers sont servis par numéro d'entrée (jamais par chemin), avec des miniatures en cache.

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type GalItem struct {
	ID        int    `json:"id"`
	Path      string `json:"-"`
	P         string `json:"path"` // pour l'info-bulle et la recherche
	Name      string `json:"name"`
	Kind      string `json:"kind"` // image | gif | video
	Site      string `json:"site"`
	Title     string `json:"title"`
	Uploader  string `json:"uploader"`
	URL       string `json:"url"`
	Album     string `json:"album"`     // dossier de la série ("" = image seule)
	AlbumName string `json:"albumName"` // nom affiché de la série
	Time      int64  `json:"time"`
	Size      int64  `json:"size"`
}

type gallery struct {
	mu    sync.Mutex
	items []GalItem
	next  int
	rev   int
	file  string
	sem   chan struct{} // miniatures : 2 à la fois
}

const galMax = 30000

func galKind(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch {
	case ext == ".gif":
		return "gif"
	case typeOf[ext] == "images":
		return "image"
	case typeOf[ext] == "videos":
		return "video"
	}
	return ""
}

// ------------------------------------------------------------------ séries d'images (un post = un dossier)

var postIDRe = regexp.MustCompile(`(\d{5,})`)

// Nom du dossier d'une série : « Auteur - Titre (id du post) ».
func postFolderName(j *Job) string {
	title := strings.TrimSpace(j.Title)
	if title == "" {
		title = "Série"
	}
	if r := []rune(title); len(r) > 60 {
		title = strings.TrimSpace(string(r[:60])) + "…"
	}
	name := title
	if up := strings.TrimSpace(strings.TrimPrefix(j.Uploader, "@")); up != "" && !strings.Contains(strings.ToLower(title), strings.ToLower(up)) {
		name = up + " - " + title
	}
	suffix := ""
	if id := postID(j.URL); id != "" && !strings.Contains(name, id) {
		suffix = " (" + id + ")"
	}
	// le numéro du post doit toujours rester entier à la fin (c'est lui qui reconnaît la série)
	name = sanitizeName(name, 200)
	if budget := 90 - len([]rune(suffix)); len([]rune(name)) > budget {
		name = strings.TrimSpace(string([]rune(name)[:budget-1])) + "…"
	}
	return name + suffix
}

// Numéro du post dans l'adresse (dernier groupe d'au moins 5 chiffres, hors paramètres).
func postID(u string) string {
	if i := strings.IndexAny(u, "?#"); i >= 0 {
		u = u[:i]
	}
	if ids := postIDRe.FindAllString(u, -1); len(ids) > 0 {
		return ids[len(ids)-1]
	}
	return ""
}

// Plusieurs images d'un même téléchargement → elles vont ensemble dans un dossier à leur nom.
// base : le dossier où seraient allées les images seules (ex. Images\ClipDL\JPG\Pixiv).
func groupSeries(j *Job, files []string, base func(ext string) string) []string {
	var imgs []int
	exts := map[string]int{}
	for i, f := range files {
		if typeOf[strings.ToLower(filepath.Ext(f))] == "images" {
			imgs = append(imgs, i)
			exts[strings.ToLower(filepath.Ext(f))]++
		}
	}
	if len(imgs) < 2 {
		return files
	}
	main, best := "", -1 // format le plus présent dans la série
	for e, n := range exts {
		if n > best || (n == best && e < main) {
			main, best = e, n
		}
	}
	dir := filepath.Join(base(main), postFolderName(j))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return files
	}
	out := append([]string(nil), files...)
	for _, i := range imgs {
		f := files[i]
		if filepath.Clean(filepath.Dir(f)) == filepath.Clean(dir) {
			continue
		}
		dst := uniquePath(filepath.Join(dir, filepath.Base(f)))
		if err := moveFile(f, dst); err == nil {
			out[i] = dst
			removeEmptyParents(filepath.Dir(f), filepath.Dir(dir))
		}
	}
	return out
}

// ------------------------------------------------------------------ index

func (a *App) galleryInit() {
	g := &gallery{file: filepath.Join(a.dataDir, "gallery.json"), next: 1, sem: make(chan struct{}, 2)}
	a.gal = g
	go pruneThumbs(filepath.Join(a.dataDir, "thumbs"))
	if b, err := os.ReadFile(g.file); err == nil {
		var saved struct {
			Next  int       `json:"next"`
			Items []galDisk `json:"items"`
		}
		if json.Unmarshal(b, &saved) == nil {
			for _, d := range saved.Items {
				g.items = append(g.items, d.item())
			}
			g.next = saved.Next
			for _, it := range g.items {
				if it.ID >= g.next {
					g.next = it.ID + 1
				}
			}
			return
		}
	}
	// première fois : on reprend ce qu'il y a dans l'historique des téléchargements
	a.mu.Lock()
	var done []*Job
	for _, j := range a.jobs {
		if j.Status == "done" && len(j.Files) > 0 {
			done = append(done, j)
		}
	}
	a.mu.Unlock()
	sort.Slice(done, func(x, y int) bool { return done[x].Time < done[y].Time })
	for _, j := range done {
		a.galleryAdd(j, j.Files, false)
	}
	a.gallerySave()
}

// Sur disque, le chemin est gardé (il n'est pas envoyé à la page sous ce nom).
type galDisk struct {
	GalItem
	Path string `json:"p"`
}

func (d galDisk) item() GalItem { it := d.GalItem; it.Path = d.Path; return it }

func (a *App) gallerySave() {
	g := a.gal
	if g == nil {
		return
	}
	g.mu.Lock()
	out := struct {
		Next  int       `json:"next"`
		Items []galDisk `json:"items"`
	}{Next: g.next}
	for _, it := range g.items {
		out.Items = append(out.Items, galDisk{GalItem: it, Path: it.Path})
	}
	g.mu.Unlock()
	b, _ := json.Marshal(out)
	tmp := g.file + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, g.file)
	}
}

func (a *App) galleryAdd(j *Job, files []string, save bool) {
	g := a.gal
	if g == nil {
		return
	}
	nImg := 0
	for _, f := range files {
		if typeOf[strings.ToLower(filepath.Ext(f))] == "images" {
			nImg++
		}
	}
	t := j.Time
	if t == 0 {
		t = time.Now().Unix()
	}
	g.mu.Lock()
	known := map[string]bool{}
	for _, it := range g.items {
		known[it.Path] = true
	}
	added := false
	for _, f := range files {
		k := galKind(f)
		if k == "" || known[f] {
			continue
		}
		it := GalItem{ID: g.next, Path: f, Kind: k, Site: j.Site, Title: j.Title, Uploader: j.Uploader, URL: j.URL, Time: t}
		if fi, err := os.Stat(f); err == nil {
			it.Size = fi.Size()
		} else {
			continue
		}
		if nImg >= 2 && typeOf[strings.ToLower(filepath.Ext(f))] == "images" {
			it.Album = filepath.Dir(f)
			it.AlbumName = filepath.Base(it.Album)
		}
		g.next++
		g.items = append(g.items, it)
		added = true
	}
	if len(g.items) > galMax {
		g.items = g.items[len(g.items)-galMax:]
	}
	if added {
		g.rev++
	}
	g.mu.Unlock()
	if added && save {
		a.gallerySave()
		a.notify()
	}
}

func (a *App) galleryRev() int {
	if a.gal == nil {
		return 0
	}
	a.gal.mu.Lock()
	defer a.gal.mu.Unlock()
	return a.gal.rev
}

func (a *App) galItem(id int) (GalItem, bool) {
	g := a.gal
	if g == nil {
		return GalItem{}, false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, it := range g.items {
		if it.ID == id {
			return it, true
		}
	}
	return GalItem{}, false
}

// ------------------------------------------------------------------ routes

func (a *App) galleryRoutes(mux *http.ServeMux, post func(string, func(map[string]any) (any, error))) {
	mux.HandleFunc("/api/extversion", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"version": extensionVersion()})
	})
	// liste (les fichiers supprimés ou déplacés disparaissent de l'index)
	mux.HandleFunc("/api/gallery", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-ClipDL") != "1" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		g := a.gal
		if g == nil {
			http.Error(w, "pas prêt", http.StatusServiceUnavailable)
			return
		}
		g.mu.Lock()
		keep := g.items[:0]
		gone := false
		for _, it := range g.items {
			if fi, err := os.Stat(it.Path); err == nil && !fi.IsDir() {
				keep = append(keep, it)
			} else {
				gone = true
			}
		}
		g.items = keep
		list := make([]GalItem, 0, len(keep))
		for i := len(keep) - 1; i >= 0; i-- { // plus récents d'abord
			it := keep[i]
			it.P, it.Name = it.Path, filepath.Base(it.Path)
			list = append(list, it)
		}
		rev := g.rev
		g.mu.Unlock()
		sort.SliceStable(list, func(x, y int) bool { return list[x].Time > list[y].Time })
		if gone {
			go a.gallerySave()
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{"items": list, "rev": rev})
	})
	// fichier ou miniature, par numéro
	mux.HandleFunc("/api/gfile", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.Atoi(r.URL.Query().Get("id"))
		it, ok := a.galItem(id)
		if !ok {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("thumb") == "1" {
			if p := a.galThumb(it); p != "" {
				w.Header().Set("Cache-Control", "max-age=604800")
				http.ServeFile(w, r, p)
				return
			}
			if it.Kind == "video" {
				http.NotFound(w, r) // pas de miniature possible sans ffmpeg
				return
			}
		}
		f, err := os.Open(it.Path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		fi, _ := f.Stat()
		w.Header().Set("Cache-Control", "max-age=3600")
		http.ServeContent(w, r, filepath.Base(it.Path), fi.ModTime(), f) // gère les plages (vidéos)
	})
	post("/api/gallery/act", func(b map[string]any) (any, error) {
		it, ok := a.galItem(int(toFloat(b["id"])))
		if !ok {
			return nil, errors.New("introuvable")
		}
		if _, err := os.Stat(it.Path); err != nil {
			return nil, errors.New("fichier déplacé ou supprimé")
		}
		switch b["act"] {
		case "open":
			return nil, shellOpen(it.Path)
		case "reveal":
			return nil, reveal(it.Path)
		case "link": // page d'origine du post
			if strings.HasPrefix(it.URL, "https://") || strings.HasPrefix(it.URL, "http://") {
				return nil, shellOpen(it.URL)
			}
			return nil, errors.New("pas de lien")
		case "album":
			if it.Album != "" {
				return nil, shellOpen(it.Album)
			}
			return nil, reveal(it.Path)
		case "forget": // retirer de la galerie (le fichier reste)
			g := a.gal
			g.mu.Lock()
			for i, x := range g.items {
				if x.ID == it.ID {
					g.items = append(g.items[:i], g.items[i+1:]...)
					break
				}
			}
			g.rev++
			g.mu.Unlock()
			go a.gallerySave()
			return nil, nil
		}
		return nil, errors.New("action inconnue")
	})
}

// ------------------------------------------------------------------ miniatures

const thumbSize = 360

func (a *App) galThumb(it GalItem) string {
	fi, err := os.Stat(it.Path)
	if err != nil {
		return ""
	}
	h := sha1.Sum([]byte(it.Path + "|" + strconv.FormatInt(fi.ModTime().Unix(), 10) + "|" + strconv.FormatInt(fi.Size(), 10)))
	dir := filepath.Join(a.dataDir, "thumbs")
	out := filepath.Join(dir, hex.EncodeToString(h[:10])+".jpg")
	if _, err := os.Stat(out); err == nil {
		return out
	}
	g := a.gal
	g.sem <- struct{}{}
	defer func() { <-g.sem }()
	if _, err := os.Stat(out); err == nil { // faite pendant l'attente
		return out
	}
	_ = os.MkdirAll(dir, 0o755)
	ext := strings.ToLower(filepath.Ext(it.Path))
	if ext == ".jpg" || ext == ".jpeg" || ext == ".jfif" || ext == ".png" || ext == ".gif" {
		if goThumb(it.Path, out) == nil {
			return out
		}
	}
	// webp, avif, vidéos… : ffmpeg s'il est là
	a.mu.Lock()
	ffDir, hasFF := a.ffmpegDir, a.hasFFmpeg
	a.mu.Unlock()
	if !hasFF {
		return ""
	}
	ff := exeName("ffmpeg")
	if ffDir != "" {
		ff = filepath.Join(ffDir, ff)
	}
	args := []string{"-v", "error", "-y"}
	if it.Kind == "video" {
		args = append(args, "-ss", "1")
	}
	args = append(args, "-i", it.Path, "-frames:v", "1",
		"-vf", "scale="+strconv.Itoa(thumbSize)+":"+strconv.Itoa(thumbSize)+":force_original_aspect_ratio=increase", "-q:v", "4", out)
	cmd := exec.Command(ff, args...)
	hideWindow(cmd)
	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		return ""
	}
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			if it.Kind == "video" { // vidéo de moins d'une seconde : première image
				c2 := exec.Command(ff, "-v", "error", "-y", "-i", it.Path, "-frames:v", "1", "-vf", "scale="+strconv.Itoa(thumbSize)+":-2", "-q:v", "4", out)
				hideWindow(c2)
				if c2.Run() != nil {
					return ""
				}
			} else {
				return ""
			}
		}
	case <-time.After(20 * time.Second):
		_ = cmd.Process.Kill()
		return ""
	}
	if _, err := os.Stat(out); err != nil {
		return ""
	}
	return out
}

// Le cache des miniatures ne grossit pas sans fin : celles de plus de 4 mois sont refaites au besoin.
func pruneThumbs(dir string) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	old := time.Now().Add(-120 * 24 * time.Hour)
	for _, e := range ents {
		if info, err := e.Info(); err == nil && !e.IsDir() && info.ModTime().Before(old) {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// Miniature JPEG sans ffmpeg (JPG, PNG, première image d'un GIF), côté court = thumbSize.
func goThumb(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return err
	}
	if cfg.Width*cfg.Height > 40_000_000 { // image géante : on laisse tomber
		return errors.New("trop grande")
	}
	if _, err := f.Seek(0, 0); err != nil {
		return err
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return errors.New("vide")
	}
	scale := float64(thumbSize) / float64(min(w, h))
	if scale > 1 {
		scale = 1
	}
	tw, th := max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))
	// on part d'une copie RGBA (fond sombre pour la transparence), puis réduction par moyenne de blocs
	src2 := image.NewRGBA(b)
	draw.Draw(src2, b, &image.Uniform{color.RGBA{24, 20, 28, 255}}, image.Point{}, draw.Src)
	draw.Draw(src2, b, img, b.Min, draw.Over)
	out := image.NewRGBA(image.Rect(0, 0, tw, th))
	for y := 0; y < th; y++ {
		y0, y1 := y*h/th, max((y+1)*h/th, y*h/th+1)
		for x := 0; x < tw; x++ {
			x0, x1 := x*w/tw, max((x+1)*w/tw, x*w/tw+1)
			var r, gg, bb, n uint32
			stepY, stepX := max(1, (y1-y0)/4), max(1, (x1-x0)/4) // échantillonnage : 16 points max par pixel
			for yy := y0; yy < y1; yy += stepY {
				row := src2.Pix[yy*src2.Stride:]
				for xx := x0; xx < x1; xx += stepX {
					p := row[xx*4:]
					r += uint32(p[0])
					gg += uint32(p[1])
					bb += uint32(p[2])
					n++
				}
			}
			o := out.Pix[y*out.Stride+x*4:]
			o[0], o[1], o[2], o[3] = uint8(r/n), uint8(gg/n), uint8(bb/n), 255
		}
	}
	tmp := dst + ".tmp"
	of, err := os.Create(tmp)
	if err != nil {
		return err
	}
	err = jpeg.Encode(of, out, &jpeg.Options{Quality: 82})
	of.Close()
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}
