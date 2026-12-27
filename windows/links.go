// Liens : reconnaissance des sites, extraction d'URL, petits outils de texte et messages d'erreur lisibles.

package main

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// ------------------------------------------------------------------ liens

var urlRe = regexp.MustCompile("https?://[^\\s<>\"'\\[\\]{}|\\\\^`]+")

func extractURLs(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, u := range urlRe.FindAllString(s, -1) {
		u = strings.TrimRight(u, ".,;:!?)")
		if len(u) > 2048 || seen[u] {
			continue
		}
		seen[u] = true
		out = append(out, u)
	}
	return out
}

// Adresse d'un téléchargement du navigateur, telle quelle. Les liens signés (Hugging Face, S3, Drive…)
// dépassent souvent 2048 caractères et peuvent finir par une ponctuation : extractURLs les abîmerait.
func browserURL(s string) []string {
	s = strings.TrimSpace(s)
	p, err := url.Parse(s)
	if err != nil || p.Host == "" || (p.Scheme != "http" && p.Scheme != "https") {
		return nil
	}
	return []string{s}
}

func hostOf(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return ""
	}
	return strings.ToLower(p.Hostname())
}

func hostMatch(h, d string) bool { return h == d || strings.HasSuffix(h, "."+d) }

var watchedHosts = []string{"x.com", "twitter.com", "fxtwitter.com", "vxtwitter.com", "fixupx.com",
	"instagram.com", "tiktok.com", "pixiv.net", "giphy.com", "tenor.com", "imgur.com", "bsky.app"}

// Liens surveilles dans le presse-papiers : sites connus + tout lien direct vers un GIF/une video.
func isWatched(u string) bool {
	h := hostOf(u)
	for _, d := range watchedHosts {
		if hostMatch(h, d) {
			return true
		}
	}
	return mediaExt(u) != ""
}

var siteNames = [][2]string{
	{"x.com", "X"}, {"twitter.com", "X"}, {"instagram.com", "Instagram"}, {"tiktok.com", "TikTok"},
	{"youtube.com", "YouTube"}, {"youtu.be", "YouTube"}, {"reddit.com", "Reddit"},
	{"twitch.tv", "Twitch"}, {"facebook.com", "Facebook"}, {"vimeo.com", "Vimeo"},
	{"pixiv.net", "Pixiv"}, {"pximg.net", "Pixiv"}, {"giphy.com", "Giphy"}, {"tenor.com", "Tenor"},
	{"imgur.com", "Imgur"}, {"tumblr.com", "Tumblr"}, {"bsky.app", "Bluesky"},
	{"discordapp.com", "Discord"}, {"discordapp.net", "Discord"}, {"discord.com", "Discord"},
	{"fxtwitter.com", "X"}, {"vxtwitter.com", "X"}, {"fixupx.com", "X"},
}

func siteLabel(u string) string {
	h := hostOf(u)
	for _, s := range siteNames {
		if hostMatch(h, s[0]) {
			return s[1]
		}
	}
	return strings.TrimPrefix(h, "www.")
}

func num(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return -1
	}
	return v
}

// Decoupe "\"a b\" NA \"c\"" en ["a b", "", "c"] (chaines JSON ou mots nus).
func parseTokens(s string) []string {
	var out []string
	for {
		s = strings.TrimLeft(s, " \t")
		if s == "" {
			return out
		}
		if s[0] == '"' {
			dec := json.NewDecoder(strings.NewReader(s))
			var v string
			if err := dec.Decode(&v); err == nil {
				out = append(out, v)
				s = s[dec.InputOffset():]
				continue
			}
		}
		i := strings.IndexAny(s, " \t")
		if i < 0 {
			i = len(s)
		}
		w := s[:i]
		if w == "NA" || w == "null" || w == "None" {
			w = ""
		}
		out = append(out, w)
		s = s[i:]
	}
}

func cleanTitle(t, id string) string {
	t = strings.Join(strings.Fields(t), " ")
	if t == "" {
		t = id
	}
	if r := []rune(t); len(r) > 140 {
		t = string(r[:139]) + "…"
	}
	return t
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)
var prefixRe = regexp.MustCompile(`^\[[^\]]+\]\s*[^:\s]*:\s*`)

func humanizeError(m string) string {
	m = ansiRe.ReplaceAllString(m, "")
	m = strings.TrimSpace(strings.TrimPrefix(m, "ERROR:"))
	if s := prefixRe.ReplaceAllString(m, ""); s != "" {
		m = s
	}
	if i := strings.Index(m, " Use --"); i > 0 { // conseils en ligne de commande : inutiles ici
		m = strings.TrimSpace(m[:i])
	}
	if i := strings.Index(m, ". See  https://"); i > 0 {
		m = m[:i+1]
	}
	low := strings.ToLower(m)
	has := func(ks ...string) bool {
		for _, k := range ks {
			if strings.Contains(low, k) {
				return true
			}
		}
		return false
	}
	switch {
	case has("requested format is not available", "no supported javascript runtime", "challenge"):
		return "YouTube n'a donné aucun format téléchargeable.\n" +
			"Si l'installation du « module YouTube » est en cours (en haut à droite), attends qu'elle finisse puis Réessayer. " +
			"Sinon relance KasumiDL : yt-dlp se mettra à jour."
	case has("confirm you") && has("bot"):
		return "YouTube demande de prouver que tu n'es pas un robot.\n" +
			"Astuce : télécharge la vidéo avec l'extension KasumiDL (elle transmet ta connexion YouTube), puis Réessayer."
	case has("unsupported url"):
		return "Aucune vidéo ni GIF trouvé sur cette page."
	case has("no video"):
		return "Ce post ne contient pas de vidéo."
	case has("could not copy") && has("cookie"):
		return m + "\n\nAstuce : ferme complètement le navigateur choisi dans « Cookies », puis Réessayer."
	case has("cookie") && has("decrypt", "dpapi", "app-bound"):
		return m + "\n\nAstuce : Chrome/Edge chiffrent leurs cookies. Utilise Firefox dans « Cookies »."
	case has("login", "log in", "sign in", "cookies", "private", "rate-limit", "rate limit", "authentication", "not available"):
		return "Le site demande d'être connecté (ou limite les téléchargements).\n" +
			"Astuce : dans « Cookies » en bas, choisis le navigateur où tu es connecté à ce site (Firefox marche le mieux), puis Réessayer."
	case has("ffmpeg"):
		return m + "\n\nffmpeg semble manquer : attends la fin de son installation puis Réessayer."
	}
	return m
}
