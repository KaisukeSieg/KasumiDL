// KasumiDL - bouton de telechargement au survol des videos, GIF et images.
(() => {
  if (window.__clipdlLoaded) return;
  window.__clipdlLoaded = true;

  const FORMATS = [["auto", "Auto"], ["mp4", "MP4"], ["mkv", "MKV"], ["gif", "GIF"], ["mp3", "MP3"]];
  const MEDIA_EXT = /\.(gif|gifv|webp|png|jpe?g|mp4|webm|mov|m4v|avif)(\?|#|$)/i;
  const host = location.hostname.replace(/^www\./, "");
  const on = (d) => host === d || host.endsWith("." + d);

  // Plateformes protégées (DRM : rien à télécharger), musique en streaming, visios et outils de travail :
  // pas de bouton au survol, il ne ferait que gêner.
  const QUIET = ["netflix.com", "disneyplus.com", "primevideo.com", "crunchyroll.com", "animationdigitalnetwork.fr",
    "animationdigitalnetwork.com", "adn.fr", "canalplus.com", "mycanal.fr", "max.com", "hbomax.com", "tv.apple.com",
    "paramountplus.com", "hulu.com", "peacocktv.com", "molotov.tv", "salto.fr", "wakanim.tv", "funimation.com",
    "hidive.com", "rakuten.tv", "starplus.com", "skyshowtime.com", "pluto.tv", "arte.tv",
    "spotify.com", "deezer.com", "music.apple.com", "music.youtube.com", "tidal.com", "music.amazon.com", "qobuz.com",
    "meet.google.com", "teams.microsoft.com", "teams.live.com", "zoom.us", "discord.com", "web.whatsapp.com",
    "messenger.com", "web.telegram.org", "docs.google.com", "mail.google.com", "drive.google.com", "photos.google.com",
    "outlook.live.com", "outlook.office.com", "figma.com", "canva.com", "notion.so", "claude.ai", "chatgpt.com"];
  // Sites où le bouton sert vraiment : images comprises, quelle que soit leur taille raisonnable.
  const MEDIA_SITES = ["x.com", "twitter.com", "pixiv.net", "instagram.com", "tiktok.com", "reddit.com", "bsky.app",
    "youtube.com", "giphy.com", "tenor.com", "civitai.com", "imgur.com", "tumblr.com", "pinterest.com", "pinterest.fr",
    "deviantart.com", "artstation.com", "danbooru.donmai.us", "gelbooru.com", "safebooru.org", "zerochan.net",
    "facebook.com", "threads.net", "vimeo.com", "dailymotion.com", "twitch.tv", "streamable.com", "9gag.com"];
  const quiet = QUIET.some(on) || (on("amazon.com") || on("amazon.fr")) && /\/(gp\/video|video)\//.test(location.pathname);
  const mediaSite = MEDIA_SITES.some(on);
  let enabled = !quiet, offHere = false;
  try {
    chrome.storage.local.get({ hover: true, offSites: [] }, (v) => {
      offHere = (v.offSites || []).includes(host);
      enabled = v.hover && !quiet && !offHere;
    });
    chrome.storage.onChanged.addListener((c) => {
      if (c.hover || c.offSites) {
        chrome.storage.local.get({ hover: true, offSites: [] }, (v) => {
          offHere = (v.offSites || []).includes(host);
          enabled = v.hover && !quiet && !offHere;
          if (!enabled) hide();
        });
      }
    });
  } catch {}

  // ------------------------------------------------------------ URL a envoyer
  const abs = (u) => { try { return new URL(u, location.href).href; } catch { return null; } };
  const httpOnly = (u) => (u && /^https?:/i.test(u) ? u : null);

  function bestUrl(el) {
    const here = location.href;
    if (on("x.com") || on("twitter.com")) {
      const art = el.closest("article");
      if (art) {
        const links = [...art.querySelectorAll('a[href*="/status/"]')];
        const a = links.find((l) => l.querySelector("time")) || links[0];
        if (a) { const m = a.href.match(/^https:\/\/[^/]+\/[^/]+\/status\/\d+/); if (m) return m[0]; }
      }
      if (/\/status\/\d+/.test(location.pathname)) return here;
    }
    if (on("pixiv.net")) {
      const a = el.closest('a[href*="/artworks/"]');
      if (a) return a.href;
      if (/\/artworks\/\d+/.test(location.pathname)) return here;
    }
    if (on("instagram.com")) {
      const sel = 'a[href*="/p/"], a[href*="/reel/"], a[href*="/tv/"]';
      const a = el.closest(sel) || (el.closest("article") || document.createElement("i")).querySelector(sel);
      if (a) return a.href;
      if (/\/(p|reels?|tv)\//.test(location.pathname)) return here;
    }
    if (on("tiktok.com")) {
      const a = el.closest('a[href*="/video/"]');
      if (a) return a.href;
      const item = el.closest("[data-e2e='recommend-list-item-container'], article");
      const b = item && item.querySelector('a[href*="/video/"]');
      if (b) return b.href;
      return here;
    }
    if (on("reddit.com")) {
      const post = el.closest("shreddit-post");
      if (post && post.getAttribute("permalink")) return abs(post.getAttribute("permalink"));
      return here;
    }
    if (on("bsky.app")) {
      const item = el.closest('[data-testid^="feedItem"], [data-testid^="postThreadItem"]');
      const a = item && item.querySelector('a[href*="/post/"]');
      if (a) return a.href;
      return here;
    }
    if (on("youtube.com")) {
      const a = el.closest('a[href*="/watch"], a[href*="/shorts/"]');
      return a ? a.href : here;
    }
    // generique
    const link = el.closest("a[href]");
    if (link && MEDIA_EXT.test(link.href)) return link.href;
    if (el.tagName === "IMG") return httpOnly(el.currentSrc || el.src) || here;
    if (el.tagName === "VIDEO") {
      const s = el.currentSrc || el.src || (el.querySelector("source") || {}).src;
      return httpOnly(s) || here; // blob: -> on laisse yt-dlp lire la page
    }
    return here;
  }

  function mediaAt(x, y) {
    for (const el of document.elementsFromPoint(x, y)) {
      if (el === root) return "self";
      const tag = el.tagName;
      if (tag !== "VIDEO" && tag !== "IMG" && !(tag === "CANVAS" && on("pixiv.net"))) continue;
      if (tag === "VIDEO" && el.mediaKeys) return null; // vidéo protégée (DRM) : impossible à télécharger
      if (el.closest("[contenteditable=''], [contenteditable='true'], button, [role='button'], nav, header")) {
        if (!mediaSite) continue; // logos, avatars, icônes de menus…
      }
      const r = el.getBoundingClientRect();
      // ailleurs que sur les sites de médias, seulement les vraies grandes images / vidéos
      const minW = mediaSite ? 120 : tag === "VIDEO" ? 200 : 260, minH = mediaSite ? 90 : tag === "VIDEO" ? 120 : 180;
      if (r.width >= minW && r.height >= minH) return el;
    }
    return null;
  }

  // ------------------------------------------------------------ clic droit -> menu "Telecharger avec KasumiDL"
  document.addEventListener("contextmenu", (e) => {
    let best = null;
    const m = mediaAt(e.clientX, e.clientY);
    if (m && m !== "self") best = bestUrl(m);
    else {
      const a = e.target.closest && e.target.closest("a[href]");
      if (a && /^https?:/.test(a.href)) best = a.href;
    }
    try { chrome.runtime.sendMessage({ type: "ctx", best }); } catch {}
  }, true);

  // ------------------------------------------------------------ bouton flottant
  const root = document.createElement("clipdl-root");
  const sh = root.attachShadow({ mode: "closed" });
  sh.innerHTML = `
  <style>
    :host{all:initial}
    .wrap{position:fixed;z-index:2147483647;display:flex;gap:2px;font:600 12px/1 "Segoe UI",system-ui,sans-serif;
      filter:drop-shadow(0 2px 8px rgba(0,0,0,.35));transition:opacity .12s}
    .wrap[hidden]{display:none}
    button{all:unset;cursor:pointer;color:#fff;background:linear-gradient(135deg,#b3214f,#f07a1e);height:30px;
      display:flex;align-items:center;justify-content:center;box-sizing:border-box}
    .main{padding:0 10px 0 8px;border-radius:9px 0 0 9px;gap:5px}
    .more{width:22px;border-radius:0 9px 9px 0;border-left:1px solid rgba(255,255,255,.35)}
    button:hover{filter:brightness(1.15)}
    .menu{position:absolute;top:34px;right:0;background:#1d1119;border:1px solid #3b2333;border-radius:10px;padding:4px;
      display:flex;flex-direction:column;min-width:96px}
    .menu[hidden]{display:none}
    .menu button{all:unset;cursor:pointer;color:#f4ece4;padding:7px 10px;border-radius:7px;font:500 12.5px "Segoe UI",system-ui,sans-serif}
    .menu button:hover{background:#35202f}
    .toast{position:fixed;right:18px;bottom:18px;z-index:2147483647;background:#1d1119;color:#f4ece4;border:1px solid #5a3049;
      padding:10px 14px;border-radius:11px;font:500 13px "Segoe UI",system-ui,sans-serif;box-shadow:0 6px 24px rgba(0,0,0,.4)}
    .toast[hidden]{display:none}
  </style>
  <div class="wrap" hidden>
    <button class="main" title="Télécharger avec KasumiDL"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"><path d="M12 4v11M6.5 10.5 12 16l5.5-5.5M5 20h14"/></svg>KasumiDL</button>
    <button class="more" title="Choisir le format">▾</button>
    <div class="menu" hidden>${FORMATS.map(([id, t]) => `<button data-f="${id}">${t}</button>`).join("")}</div>
  </div>
  <div class="toast" hidden></div>`;
  const wrap = sh.querySelector(".wrap"), menu = sh.querySelector(".menu"), toastEl = sh.querySelector(".toast");
  (document.body || document.documentElement).appendChild(root);
  new MutationObserver(() => { if (!root.isConnected) (document.body || document.documentElement).appendChild(root); })
    .observe(document.documentElement, { childList: true });

  let current = null, hideTimer = 0, raf = 0, lastX = 0, lastY = 0, showTimer = 0, pending = null;

  function place(el) {
    const r = el.getBoundingClientRect();
    if (r.bottom < 0 || r.top > innerHeight) return hide();
    wrap.hidden = false;
    const w = wrap.offsetWidth || 110;
    wrap.style.top = Math.max(6, r.top + 8) + "px";
    wrap.style.left = Math.min(innerWidth - w - 6, Math.max(6, r.right - w - 8)) + "px";
  }
  function hide() { wrap.hidden = true; menu.hidden = true; current = null; pending = null; clearTimeout(showTimer); }

  function onMove() {
    raf = 0;
    if (!enabled) return;
    if (document.fullscreenElement) { if (current) hide(); return; } // plein écran : on ne recouvre pas le lecteur
    const m = mediaAt(lastX, lastY);
    if (m === "self") { clearTimeout(hideTimer); return; }
    if (m) {
      clearTimeout(hideTimer);
      if (m === current) { place(m); return; }
      if (m !== pending) { // nouveau média : on attend que la souris s'y pose un instant
        pending = m; clearTimeout(showTimer);
        showTimer = setTimeout(() => { if (pending === m && enabled) { current = m; pending = null; menu.hidden = true; place(m); } }, current ? 60 : 220);
      }
    } else if (pending && !current) {
      clearTimeout(showTimer); pending = null;
    } else if (current && menu.hidden) {
      clearTimeout(hideTimer);
      hideTimer = setTimeout(hide, 350);
    }
  }
  document.addEventListener("mousemove", (e) => {
    lastX = e.clientX; lastY = e.clientY;
    if (!raf) raf = requestAnimationFrame(onMove);
  }, { passive: true });
  addEventListener("scroll", () => { if (current) place(current); }, { passive: true, capture: true });
  document.addEventListener("fullscreenchange", () => { if (document.fullscreenElement) hide(); });

  function toast(msg) {
    toastEl.textContent = msg;
    toastEl.hidden = false;
    clearTimeout(toastEl._t);
    toastEl._t = setTimeout(() => (toastEl.hidden = true), 2600);
  }

  function download(format) {
    if (!current) return;
    const url = bestUrl(current);
    menu.hidden = true;
    toast("Envoi à KasumiDL…");
    try {
      chrome.runtime.sendMessage({ type: "download", url, format }, (res) => {
        if (chrome.runtime.lastError) return toast("Recharge la page (extension mise à jour).");
        toast(res && res.msg ? res.msg : "KasumiDL ne répond pas");
      });
    } catch {
      toast("Recharge la page (extension mise à jour).");
    }
  }
  const stop = (e) => { e.preventDefault(); e.stopPropagation(); };
  for (const t of ["mousedown", "mouseup", "pointerdown", "pointerup", "click", "dblclick"]) {
    wrap.addEventListener(t, (e) => e.stopPropagation()); // ne pas declencher le lecteur du site
  }
  sh.querySelector(".main").addEventListener("click", (e) => { stop(e); download("auto"); });
  sh.querySelector(".more").addEventListener("click", (e) => { stop(e); menu.hidden = !menu.hidden; });
  menu.addEventListener("click", (e) => {
    const b = e.target.closest("button[data-f]");
    if (b) { stop(e); download(b.dataset.f); }
  });
})();
