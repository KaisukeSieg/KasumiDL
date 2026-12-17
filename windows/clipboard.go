// Surveillance du presse-papiers : un lien copié lance le téléchargement.

package main

import (
	"fmt"
	"time"
)

// ------------------------------------------------------------------ presse-papiers

func (a *App) watchClipboard() {
	last := clipboardSeq()
	if t, ok := clipboardText(); ok {
		a.mu.Lock()
		for _, u := range extractURLs(t) {
			if a.watchedLocked(u) {
				a.seen[u] = true
				if a.clipHint == "" {
					a.clipHint = u // propose le lien deja copie au lancement
				}
			}
		}
		a.mu.Unlock()
	}
	for range time.Tick(450 * time.Millisecond) {
		s := clipboardSeq()
		if s == last {
			continue
		}
		last = s
		t, ok := clipboardText()
		if !ok {
			continue
		}
		var urls []string
		a.mu.Lock()
		watch := a.cfg.Watch
		for _, u := range extractURLs(t) {
			if a.watchedLocked(u) && !a.seen[u] {
				urls = append(urls, u)
			}
		}
		if len(urls) > 0 && !watch {
			a.clipHint = urls[0]
			go a.buddyEmit("dl.link", map[string]any{"site": siteLabel(urls[0])}, 8*time.Second)
		}
		a.mu.Unlock()
		if len(urls) == 0 {
			continue
		}
		a.mu.Lock()
		show := a.cfg.NotifyDetect && !a.uiFocused
		a.mu.Unlock()
		what := siteLabel(urls[0])
		if len(urls) > 1 {
			what = fmt.Sprintf("%d liens", len(urls))
		}
		if watch {
			if n := a.addURLs(urls); n > 0 && show {
				trayNotify("Lien détecté ↓", what+" · téléchargement lancé")
			}
		} else {
			a.notify()
			if show {
				trayNotify("Lien copié", what+" · clique ici pour le télécharger")
			}
		}
	}
}
