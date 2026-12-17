// KasumiDL pour Windows (ex-ClipDL) : télécharge vidéos, GIF, images et musiques en un geste.
//
// Un seul .exe : il installe yt-dlp, ffmpeg et Deno au premier lancement dans
// %LOCALAPPDATA%\KasumiDL\bin, sert l'interface sur http://127.0.0.1:47391 et l'affiche
// dans sa fenêtre native (windows/window, Tauri).
//
// Plan des fichiers :
//
//	main.go        démarrage, réglages, diffusion de l'état, fenêtres
//	types.go       types partagés (Config, Job, State, App)
//	routes.go      serveur HTTP local et actions sur les tâches
//	jobs.go        file de téléchargement, workers, appel de yt-dlp
//	queue.go       file persistante, pause / reprise, file de nuit, ajout en lot
//	engine.go      moteur accéléré multi-connexions
//	extras.go      moteurs en plus de yt-dlp (Pixiv, FxTwitter, liens directs…)
//	features.go    formats, cookies de l'extension, protocole clipdl://
//	models.go      modèles IA (Hugging Face, Civitai) vers ComfyUI / LM Studio
//	sorting.go     rangement par type ou par site, dossiers de séries
//	gallery.go     galerie et miniatures
//	series.go      « Ranger les anciennes séries »
//	buddy.go       compagnes Kasumi et Béatrix
//	settings.go    page Paramètres et historique
//	themes.go      thèmes et fonds perso
//	update.go      mises à jour depuis les Releases GitHub
//	install.go     installation de yt-dlp, ffmpeg et Deno
//	links.go       reconnaissance des liens et messages d'erreur lisibles
//	clipboard.go   surveillance du presse-papiers
//	sys_*.go, tray_windows.go   fonctions propres à Windows (icône, dialogues…)
package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed ui.html mini.html done.html icon.png icon256.png themes/*.jpg
var assets embed.FS

// Themes disponibles (le premier est celui par defaut).
var themeIDs = []string{"bureau", "plage", "duo"}

const (
	appVersion = "5.5.11"
	fixedPort  = 47391
	ytdlpURL   = "https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp.exe"
	ffmpegURL  = "https://github.com/yt-dlp/FFmpeg-Builds/releases/download/latest/ffmpeg-master-latest-win64-gpl.zip"
	denoURL    = "https://github.com/denoland/deno/releases/latest/download/deno-x86_64-pc-windows-msvc.zip"
	outTmpl    = "%(extractor_key)s/%(uploader,uploader_id,channel|Inconnu).40B - %(title,id).70B [%(id)s].%(ext)s"
	workers    = 2
	updateEach = 24 * time.Hour
)

// ------------------------------------------------------------------ main

func main() {
	startupLaunch, installExt, protoLaunch, restartLaunch := false, false, false, false
	var argURLs []string
	argFormat := "auto"
	for _, arg := range os.Args[1:] {
		low := strings.ToLower(arg)
		switch {
		case arg == "--startup" || arg == "/startup":
			startupLaunch = true
		case arg == "--install-extension":
			installExt = true
		case arg == "--restart": // relance demandee par KasumiDL lui-meme : on laisse l'ancien se fermer
			time.Sleep(1500 * time.Millisecond)
			restartLaunch = true
		case strings.HasPrefix(low, "clipdl:"): // lance par l'extension (clipdl://start ou clipdl://add?url=…)
			protoLaunch = true
			if u, f := parseProto(arg); u != "" {
				argURLs, argFormat = append(argURLs, u), f
			}
		case strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://"):
			argURLs = append(argURLs, arg)
		}
	}
	a := newApp()
	if installExt {
		a.installExtension()
		return
	}
	ensureProtocol()

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", fixedPort))
	if err != nil {
		if pingExisting(fixedPort) { // deja lance : on lui transmet les liens / on rouvre la fenetre
			if len(argURLs) > 0 {
				forwardAdd(fixedPort, argURLs, argFormat)
			} else if !startupLaunch && !protoLaunch && !focusAppWindow() { // une seule fenetre
				openAppWindow(fmt.Sprintf("http://127.0.0.1:%d/", fixedPort))
			}
			return
		}
		if ln, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			fatalBox("KasumiDL", "Impossible de démarrer : "+err.Error())
			return
		}
	}
	port := ln.Addr().(*net.TCPAddr).Port
	a.host = fmt.Sprintf("127.0.0.1:%d", port)

	go a.broadcaster()
	go a.setupRoutine()
	for i := 0; i < maxWorkers; i++ {
		go a.worker()
	}
	go a.historyWriter()
	go a.scheduler()
	go a.watchClipboard()
	go a.idleExit()
	go runTray(a)
	a.keepAlive = protoLaunch
	if len(argURLs) > 0 {
		a.addURLsWith(argURLs, argFormat, nil)
	}
	if a.cfg.PixivSession != "" && !a.offline {
		go a.verifyPixiv(a.cfg.PixivSession)
	}
	if !a.offline {
		go a.updateLoop()
	}
	if _, err := os.Stat(a.extensionDir()); err == nil {
		go func() { _, _ = a.writeExtension() }() // extension deja installee : on la tient a jour
	}

	go a.buddyLoop()
	if os.Getenv("CLIPDL_NOWINDOW") == "" && !startupLaunch && !protoLaunch {
		go func() {
			wait := 150 * time.Millisecond
			if restartLaunch {
				wait = 4 * time.Second // la fenetre deja ouverte se reconnecte toute seule
			}
			time.Sleep(wait)
			a.mu.Lock()
			connected := len(a.clients) > 0
			a.mu.Unlock()
			if !connected {
				openAppWindow("http://" + a.host + "/")
			}
		}()
	}
	_ = http.Serve(ln, a.routes())
}

func newApp() *App {
	base, _ := os.UserCacheDir() // %LOCALAPPDATA% sous Windows
	dataDir := filepath.Join(base, "KasumiDL")
	if d := os.Getenv("CLIPDL_DATA"); d != "" {
		dataDir = d
	}
	binDir := filepath.Join(dataDir, "bin")
	_ = os.MkdirAll(binDir, 0o755)
	ytdlp := filepath.Join(binDir, exeName("yt-dlp"))
	if p := os.Getenv("CLIPDL_YTDLP"); p != "" {
		ytdlp = p
	}
	a := &App{
		cfg:      defaultConfig(),
		histSave: make(chan struct{}, 1),
		seen:     map[string]bool{},
		clients:  map[chan []byte]struct{}{},
		buddy:    buddyHub{subs: map[chan []byte]struct{}{}, last: map[string]time.Time{}},
		dataDir:  dataDir,
		binDir:   binDir,
		ytdlp:    ytdlp,
		offline:  os.Getenv("CLIPDL_OFFLINE") != "",
		queue:    make(chan int, 4096),
		ready:    make(chan struct{}),
		denoDone: make(chan struct{}),
		changed:  make(chan struct{}, 1),
		started:  time.Now(),
		startup:  startupEnabled(),
		lastSeen: time.Now(),
		setup:    Setup{Pct: -1, FFmpeg: "missing", Msg: "Démarrage…"},
	}
	a.slot = sync.NewCond(&a.mu)
	a.loadConfig()
	a.loadHistory()
	a.galleryInit()
	a.loadQueue()
	setNotifySound(a.cfg.NotifySound)
	return a
}

func exeName(n string) string {
	if runtime.GOOS == "windows" {
		return n + ".exe"
	}
	return n
}

func pingExisting(port int) bool {
	c := http.Client{Timeout: 1500 * time.Millisecond}
	r, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/api/ping", port))
	if err != nil {
		return false
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 64))
	return strings.TrimSpace(string(b)) == "clipdl"
}

// ------------------------------------------------------------------ config

func (a *App) cfgPath() string { return filepath.Join(a.dataDir, "config.json") }

func (a *App) loadConfig() {
	b, err := os.ReadFile(a.cfgPath())
	if err == nil {
		_ = json.Unmarshal(b, &a.cfg)
	}
	if err == nil && !strings.Contains(string(b), `"watchSites"`) {
		a.cfg.WatchSites = defaultWatchSites() // config d'avant la v3.8
	}
	sanitizeConfig(&a.cfg)
	if a.cfg.ThemeV < 2 { // une seule fois : le nouveau fond remplace l'ancien thème par défaut
		if a.cfg.Theme == "plage" {
			a.cfg.Theme = "bureau"
		}
		a.cfg.ThemeV = 2
		if err == nil {
			a.saveConfigLocked()
		}
	}
	if !a.themeOK(a.cfg.Theme) {
		a.cfg.Theme = themeIDs[0]
	}
}

// a appeler avec a.mu verrouille
func (a *App) saveConfigLocked() {
	b, _ := json.MarshalIndent(a.cfg, "", "  ")
	_ = os.WriteFile(a.cfgPath(), b, 0o644)
}

// a appeler avec a.mu verrouille (ou avant le demarrage)
func (a *App) themeOK(t string) bool {
	for _, x := range themeIDs {
		if x == t {
			return true
		}
	}
	return a.customTheme(t) != nil
}

var browsers = []string{"firefox", "chrome", "edge", "brave", "opera", "vivaldi"}

func validBrowser(b string) bool {
	if b == "" {
		return true
	}
	for _, x := range browsers {
		if x == b {
			return true
		}
	}
	return false
}

// ------------------------------------------------------------------ etat / diffusion

func (a *App) notify() {
	select {
	case a.changed <- struct{}{}:
	default:
	}
}

func (a *App) stateJSON() []byte {
	a.mu.Lock()
	defer a.mu.Unlock()
	jobs := a.jobs
	if jobs == nil {
		jobs = []*Job{}
	}
	cmd := ""
	if time.Since(a.uiCmdAt) < 6*time.Second {
		cmd = a.uiCmd
	}
	left := 0
	if a.powerWhat != "" {
		left = max(0, int(time.Until(a.powerAt).Seconds()))
	}
	total := 0.0
	for _, j := range jobs {
		if j.Status == "running" {
			total += j.Speed
		}
	}
	b, _ := json.Marshal(State{AfterDone: a.afterDone, Power: a.powerWhat, PowerLeft: left, Night: a.inNightLocked(time.Now()),
		ModelDirs: a.modelDirsLocked(), Speed: total, Jobs: jobs, Cfg: a.cfg, Setup: a.setup, ClipHint: a.clipHint, Platform: runtime.GOOS,
		Startup: a.startup, CanStartup: startupSupported(), Pixiv: a.pixiv, Version: appVersion, Roots: a.rootsLocked(), Update: a.upd,
		WatchGroups: watchGroups, HotkeyErr: a.hotkeyErr, UICmd: cmd, UICmdSeq: a.uiCmdSeq, DataDir: a.dataDir, MaxWorkers: maxWorkers, DiskFree: cachedDiskFree(a.cfg.OutDir), GalleryRev: a.galleryRev()})
	return b
}

func (a *App) broadcaster() {
	for range a.changed {
		time.Sleep(120 * time.Millisecond) // regroupe les mises a jour rapprochees
		msg := a.stateJSON()
		a.mu.Lock()
		for ch := range a.clients {
			select {
			case ch <- msg:
			default:
			}
		}
		a.mu.Unlock()
	}
}

func (a *App) setSetup(f func(s *Setup)) {
	a.mu.Lock()
	f(&a.setup)
	a.mu.Unlock()
	a.notify()
}

// Ferme l'appli quand la fenetre est fermee et qu'il n'y a plus rien en cours.
func (a *App) idleExit() {
	for range time.Tick(5 * time.Second) {
		a.mu.Lock()
		busy := a.setupBusy || a.startup || a.keepAlive || a.cfg.Background // on reste dans la zone de notification
		for _, j := range a.jobs {
			if j.Status == "pending" || j.Status == "running" {
				busy = true
			}
		}
		idle := len(a.clients) == 0 && time.Since(a.lastSeen) > 20*time.Second &&
			time.Since(a.started) > 45*time.Second && !busy
		a.mu.Unlock()
		if idle {
			os.Exit(0)
		}
	}
}

// Ouvre la fenetre directement sur les parametres (menu de l'icone).
func (a *App) openSettings() {
	a.mu.Lock()
	a.uiCmd, a.uiCmdAt = "settings", time.Now()
	a.uiCmdSeq++
	a.mu.Unlock()
	a.notify()
	a.openWindow()
}

// Ramene la fenetre existante au premier plan, ou en ouvre une s'il n'y en a pas.
func (a *App) openWindow() {
	if !focusAppWindow() {
		openAppWindow("http://" + a.host + "/")
	}
}

func (a *App) setWatch(on bool) {
	a.mu.Lock()
	a.cfg.Watch = on
	if on {
		a.clipHint = ""
	}
	a.saveConfigLocked()
	a.mu.Unlock()
	a.notify()
}

func (a *App) setStartupMode(on bool) error {
	if err := setStartup(on); err != nil {
		return errors.New("impossible de modifier le démarrage automatique")
	}
	a.mu.Lock()
	a.startup = startupEnabled()
	a.mu.Unlock()
	a.notify()
	return nil
}

func (a *App) quit() {
	a.mu.Lock()
	for _, j := range a.jobs {
		if j.cmd != nil && j.cmd.Process != nil {
			killTree(j.cmd.Process.Pid)
		}
	}
	a.mu.Unlock()
	trayRemove()
	hostQuit() // ferme aussi les fenetres Tauri
	os.Exit(0)
}
