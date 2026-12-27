// Types partagés : réglages, tâches, état diffusé à l'interface, application.

package main

import (
	"context"
	"net/http"
	"os/exec"
	"sync"
	"time"
)

// ------------------------------------------------------------------ types

type Config struct {
	OutDir       string `json:"outDir"`
	Watch        bool   `json:"watch"`
	AudioOnly    bool   `json:"audioOnly"`
	Cookies      string `json:"cookies"`
	Gif          bool   `json:"gif"`
	PixivSession string `json:"pixivSession"`
	Sort         string `json:"sort"`         // type | site
	SortRoot     string `json:"sortRoot"`     // windows (Images/Videos/Musique) | clipdl
	SortSite     bool   `json:"sortSite"`     // sous-dossier par site
	Background   bool   `json:"background"`   // reste dans la zone de notification quand on ferme la fenetre
	ToldBack     bool   `json:"toldBack"`     // astuce "ClipDL reste actif" deja montree
	NotifyDetect bool   `json:"notifyDetect"` // petite notif quand un lien est detecte
	Theme        string `json:"theme"`
	ThemeV       int    `json:"themeV"`
	SeenVersion  string `json:"seenVersion"` // dernière version lancée (scène « mise à jour installée »)
	// 5.3 : compagnons chibis
	Buddy        bool          `json:"buddy"`
	BuddySfx     string        `json:"buddySfx"` // melange | manga | comics | none
	BuddySound   bool          `json:"buddySound"`
	BuddyVolume  int           `json:"buddyVolume"`
	BuddyCorner  string        `json:"buddyCorner"` // br | bl
	DoneTotal    int           `json:"doneTotal"`   // 2 = le fond « Soirée téléchargements » a été proposé
	CustomThemes []CustomTheme `json:"customThemes"`
	LastUpdate   int64         `json:"lastUpdate"`

	// v3.8 : section Parametres
	DefaultFormat string   `json:"defaultFormat"` // auto | mp4 | mkv | gif | mp3 (liens copies, extension)
	MaxHeight     int      `json:"maxHeight"`     // qualite video max (0 = la meilleure)
	Mp3Quality    string   `json:"mp3Quality"`    // best | 320 | 192 | 128
	EmbedSubs     bool     `json:"embedSubs"`     // sous-titres FR/EN integres
	EmbedMeta     bool     `json:"embedMeta"`     // titre, auteur, date dans le fichier
	Mp3Cover      bool     `json:"mp3Cover"`      // miniature en pochette des MP3
	GifMaxSec     int      `json:"gifMaxSec"`     // GIF auto : duree max
	GifWidth      int      `json:"gifWidth"`      // largeur max des GIF (0 = d'origine)
	GifFps        int      `json:"gifFps"`        // images/s max des GIF (0 = d'origine)
	Parallel      int      `json:"parallel"`      // telechargements simultanes
	RateLimit     int      `json:"rateLimit"`     // Mo/s (0 = illimite)
	PlaylistMax   int      `json:"playlistMax"`   // elements max d'une playlist / d'un album (0 = tout)
	NameTmpl      string   `json:"nameTmpl"`      // author | title | date
	WatchSites    []string `json:"watchSites"`    // sites surveilles dans le presse-papiers
	Hotkey        bool     `json:"hotkey"`        // Ctrl+Alt+D
	NotifyDone    bool     `json:"notifyDone"`
	NotifyError   bool     `json:"notifyError"`
	NotifySound   bool     `json:"notifySound"`
	KeepHistory   bool     `json:"keepHistory"`
	SkipDupes     bool     `json:"skipDupes"`
	AutoCheck     bool     `json:"autoCheck"`
	AutoInstall   bool     `json:"autoInstall"`
	Proxy         string   `json:"proxy"`
	ExtraArgs     string   `json:"extraArgs"`
	UIScale       int      `json:"uiScale"`
	BgDim         int      `json:"bgDim"`
	Blur          int      `json:"blur"`
	Compact       bool     `json:"compact"`
	Motion        bool     `json:"motion"`

	// v4 : moteur accelere, capture navigateur, modeles IA, planification
	Connections  int    `json:"connections"`  // connexions par fichier (1 a 32)
	Capture      bool   `json:"capture"`      // l'extension envoie les telechargements du navigateur
	CaptureMinMB int    `json:"captureMinMB"` // taille mini pour capturer (0 = tout)
	CaptureSkip  string `json:"captureSkip"`  // extensions laissees au navigateur (".pdf .torrent")
	DoneWindow   bool   `json:"doneWindow"`   // petite fenetre « termine » pour les fichiers
	HFToken      string `json:"hfToken"`
	HFMirror     bool   `json:"hfMirror"` // hf-mirror.com
	CivitaiToken string `json:"civitaiToken"`
	ComfyDir     string `json:"comfyDir"`    // dossier models de ComfyUI
	LMStudioDir  string `json:"lmstudioDir"` // dossier models de LM Studio
	GGUFQuant    string `json:"ggufQuant"`   // quantification preferee
	VerifyHash   bool   `json:"verifyHash"`  // verifier le SHA-256 des modeles
	NightStart   string `json:"nightStart"`  // "01:00"
	NightEnd     string `json:"nightEnd"`    // "07:00"
	NightRate    int    `json:"nightRate"`   // Mo/s pendant la plage (0 = illimite)
	NightAfter   string `json:"nightAfter"`  // "" | "sleep" | "shutdown" quand la file de nuit est finie
}

type Setup struct {
	Ready   bool    `json:"ready"`
	Msg     string  `json:"msg"`
	Pct     float64 `json:"pct"`
	FFmpeg  string  `json:"ffmpeg"` // ok | installing | missing
	Deno    string  `json:"deno"`   // moteur JavaScript requis par yt-dlp pour YouTube
	Version string  `json:"version"`
	Fatal   string  `json:"fatal"`
}

type jobOpts struct {
	OutDir    string
	Audio     bool
	Cookies   string
	Gif       bool
	Format    string      // auto | mp4 | mkv | gif | mp3
	Jar       []extCookie // cookies envoyes par l'extension pour ce lien
	PixivSess string

	MaxHeight   int
	Mp3Quality  string
	Subs, Meta  bool
	Cover       bool
	GifMaxSec   int
	GifWidth    int
	GifFps      int
	RateLimit   int
	PlaylistMax int
	NameTmpl    string
	Proxy       string
	Extra       []string
}

// Cookie tel que renvoye par chrome.cookies.getAll
type extCookie struct {
	Domain     string  `json:"domain"`
	Path       string  `json:"path"`
	Name       string  `json:"name"`
	Value      string  `json:"value"`
	Secure     bool    `json:"secure"`
	HTTPOnly   bool    `json:"httpOnly"`
	HostOnly   bool    `json:"hostOnly"`
	Expiration float64 `json:"expirationDate"`
}

type PixivState struct {
	Connected bool   `json:"connected"`
	Name      string `json:"name"`
	Premium   bool   `json:"premium"`
	Checking  bool   `json:"checking"`
	Err       string `json:"err"`
}

var validFormats = map[string]bool{"auto": true, "mp4": true, "mkv": true, "gif": true, "mp3": true, "file": true}

type Job struct {
	ID       int      `json:"id"`
	URL      string   `json:"url"`
	Site     string   `json:"site"`
	Status   string   `json:"status"` // pending | running | done | error | canceled
	Title    string   `json:"title"`
	Uploader string   `json:"uploader"`
	Thumb    string   `json:"thumb"`
	Pct      float64  `json:"pct"`
	Part     int      `json:"part"`
	Count    int      `json:"count"`
	Files    []string `json:"files"`
	Err      string   `json:"err"`
	Phase    string   `json:"phase"`
	Format   string   `json:"format"`
	Time     int64    `json:"time"` // fin du telechargement (unix)
	Old      bool     `json:"old"`  // vient de l'historique d'une session precedente

	// v4 : fichiers (moteur accelere) et modeles IA
	Kind     string       `json:"kind"`  // "" (video/media) | file | model
	Queue    string       `json:"queue"` // "" (tout de suite) | night
	Target   string       `json:"target"`
	Size     int64        `json:"size"`
	Done     int64        `json:"done"`
	Speed    float64      `json:"speed"` // octets/s
	ETA      int          `json:"eta"`   // s (-1 = inconnu)
	Conns    int          `json:"conns"`
	Ranges   bool         `json:"ranges"`
	SegMap   [][3]float64 `json:"segMap,omitempty"`
	Hist     []float64    `json:"hist,omitempty"`
	AvgSpeed float64      `json:"avgSpeed"`
	Took     int          `json:"took"`
	Sha      string       `json:"sha"` // computing | ok | bad | done
	ShaVal   string       `json:"shaVal"`
	Dest     string       `json:"dest"`              // modele : dossier choisi
	Choices  []ModelFile  `json:"choices,omitempty"` // modele : fichiers proposes
	PxPages  []PxPage     `json:"pxPages,omitempty"` // Pixiv : images de la série proposées au choix
	PxSel    []int        `json:"pxSel,omitempty"`   // Pixiv : images choisies (vide = toute la série)
	Note     string       `json:"note"`

	req                             *FileReq
	pausing                         bool
	choosing                        bool
	pxPick                          bool // Pixiv : demander quelles images de la série télécharger
	buddyStart, buddyFast, buddyBig bool // scènes des compagnons déjà jouées pour ce téléchargement

	opts     jobOpts
	cmd      *exec.Cmd
	stop     context.CancelFunc
	canceled bool
}

type State struct {
	Jobs       []*Job            `json:"jobs"`
	Cfg        Config            `json:"cfg"`
	Setup      Setup             `json:"setup"`
	ClipHint   string            `json:"clipHint"`
	Platform   string            `json:"platform"`
	Startup    bool              `json:"startup"`
	CanStartup bool              `json:"canStartup"`
	Pixiv      PixivState        `json:"pixiv"`
	Roots      map[string]string `json:"roots"`
	Version    string            `json:"version"`
	Update     *UpdateInfo       `json:"update"`

	AfterDone   string       `json:"afterDone"`
	Power       string       `json:"power"`     // extinction / veille programmee
	PowerLeft   int          `json:"powerLeft"` // secondes
	Night       bool         `json:"night"`     // dans la plage de nuit
	ModelDirs   ModelDirs    `json:"modelDirs"`
	Speed       float64      `json:"speed"` // vitesse totale
	WatchGroups []watchGroup `json:"watchGroups"`
	HotkeyErr   string       `json:"hotkeyErr"`
	UICmd       string       `json:"uiCmd"`
	UICmdSeq    int          `json:"uiCmdSeq"`
	DataDir     string       `json:"dataDir"`
	MaxWorkers  int          `json:"maxWorkers"`
	DiskFree    int64        `json:"diskFree"` // octets libres sur le disque du dossier KasumiDL (-1 = inconnu)
	GalleryRev  int          `json:"galleryRev"`
}

type App struct {
	mu        sync.Mutex
	cfg       Config
	jobs      []*Job
	nextID    int
	setup     Setup
	clipHint  string
	seen      map[string]bool
	clients   map[chan []byte]struct{}
	lastSeen  time.Time
	finished  int64 // téléchargements finis depuis le lancement (pour les compagnons de bureau)
	started   time.Time
	setupBusy bool
	startup   bool // lancement auto a l'ouverture de session (= reste en arriere-plan)
	keepAlive bool // lance par l'extension : reste en arriere-plan
	uiFocused bool // la fenetre ClipDL est au premier plan
	upd       *UpdateInfo
	pixiv     PixivState
	slot      *sync.Cond // telechargements simultanes (cfg.Parallel)
	running   int
	histSave  chan struct{}
	hotkeyErr string
	uiCmd     string
	uiCmdSeq  int
	uiCmdAt   time.Time

	limit      limiter
	clientOnce sync.Once
	client     *http.Client
	hostMu     sync.Mutex
	hosts      map[string]int
	afterDone  string // "" | sleep | shutdown (une fois, quand tout est fini)
	buddy      buddyHub
	powerAt    time.Time
	powerWhat  string
	mdirs      *ModelDirs
	mdirsCfg   string

	dataDir, binDir, ytdlp string
	ffmpegDir              string
	gal                    *gallery
	readyOnce              sync.Once
	hasFFmpeg              bool
	denoPath               string
	denoDone               chan struct{}
	offline                bool

	queue   chan int
	ready   chan struct{}
	changed chan struct{}
	host    string
}
