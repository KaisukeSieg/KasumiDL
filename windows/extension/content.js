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
    .wrap{position:fixed;z-index:2147483647;display:flex;align-items:center;font:600 12.5px/1 "Segoe UI Variable Text","Segoe UI",system-ui,sans-serif;
      background:rgba(22,12,20,.78);backdrop-filter:blur(12px) saturate(1.4);-webkit-backdrop-filter:blur(12px) saturate(1.4);
      border:1px solid rgba(255,255,255,.14);border-radius:999px;padding:3px;box-shadow:0 8px 26px rgba(0,0,0,.45),0 0 0 1px rgba(240,122,30,.12);
      animation:pop .22s cubic-bezier(.34,1.56,.64,1) both}
    @keyframes pop{from{opacity:0;transform:translateY(-4px) scale(.92)}}
    .wrap[hidden]{display:none}
    button{all:unset;cursor:pointer;color:#fff;box-sizing:border-box;display:flex;align-items:center;justify-content:center;transition:background .15s,transform .12s,filter .15s}
    button:active{transform:scale(.95)}
    .main{height:28px;padding:0 12px 0 4px;gap:7px;border-radius:999px}
    .main .ic{width:22px;height:22px;border-radius:50%;background:linear-gradient(135deg,#b3214f,#e0572e 45%,#f07a1e);display:grid;place-items:center;box-shadow:0 2px 8px rgba(240,122,30,.45)}
    .main:hover{background:rgba(255,255,255,.08)}
    .main:hover .ic{filter:brightness(1.12)}
    .more{width:26px;height:28px;border-radius:999px;color:#d9c6d0}
    .more:hover{background:rgba(255,255,255,.1);color:#fff}
    .sep{width:1px;height:16px;background:rgba(255,255,255,.16)}
    .menu{position:absolute;top:38px;right:0;background:rgba(24,13,22,.92);backdrop-filter:blur(14px);-webkit-backdrop-filter:blur(14px);
      border:1px solid rgba(255,255,255,.12);border-radius:13px;padding:5px;display:flex;flex-direction:column;min-width:200px;white-space:nowrap;
      box-shadow:0 14px 40px rgba(0,0,0,.55);animation:pop .18s cubic-bezier(.22,1,.36,1) both;transform-origin:top right}
    .menu[hidden]{display:none}
    .menu button{color:#f4ece4;padding:8px 11px;border-radius:9px;font:500 12.5px "Segoe UI Variable Text","Segoe UI",system-ui,sans-serif;justify-content:flex-start;gap:8px}
    .menu button:hover{background:linear-gradient(90deg,rgba(179,33,79,.35),rgba(240,122,30,.22))}
    .menu hr{border:0;border-top:1px solid rgba(255,255,255,.1);margin:4px 3px}
    .toast{position:fixed;right:18px;bottom:18px;z-index:2147483647;display:flex;align-items:center;gap:10px;
      background:rgba(24,13,22,.9);backdrop-filter:blur(14px);-webkit-backdrop-filter:blur(14px);color:#f4ece4;
      border:1px solid rgba(255,255,255,.12);padding:10px 15px 10px 10px;border-radius:14px;font:500 13px "Segoe UI Variable Text","Segoe UI",system-ui,sans-serif;
      box-shadow:0 12px 34px rgba(0,0,0,.5);animation:slide .3s cubic-bezier(.22,1,.36,1) both}
    .toast .ic{width:26px;height:26px;border-radius:50%;background:linear-gradient(135deg,#b3214f,#f07a1e);display:grid;place-items:center;flex:none}
    @keyframes slide{from{opacity:0;transform:translateY(12px)}}
    .toast[hidden]{display:none}
    .pkr{position:fixed;inset:0;z-index:2147483647;background:rgba(10,5,10,.55);backdrop-filter:blur(4px);display:grid;place-items:center;animation:fade .2s both}
    .pkr[hidden]{display:none}
    @keyframes fade{from{opacity:0}}
    .pkb{width:min(640px,92vw);max-height:84vh;display:flex;flex-direction:column;background:rgba(24,13,22,.96);border:1px solid rgba(255,255,255,.12);border-radius:18px;
      box-shadow:0 24px 60px rgba(0,0,0,.6);padding:16px;color:#f4ece4;font:13px "Segoe UI Variable Text","Segoe UI",system-ui,sans-serif;animation:pop .25s cubic-bezier(.22,1,.36,1) both}
    .pkh{display:flex;align-items:center;gap:8px;margin-bottom:10px}
    .pkh b{font-size:15px;flex:1;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
    .pkb .btn{padding:6px 11px;border-radius:9px;background:rgba(255,255,255,.08);border:1px solid rgba(255,255,255,.12);font:600 12px "Segoe UI",system-ui,sans-serif;color:#fff}
    .pkb .btn:hover{background:rgba(255,255,255,.14)}
    .pkg{display:grid;grid-template-columns:repeat(auto-fill,minmax(110px,1fr));gap:8px;overflow:auto;padding:3px;min-height:120px;flex:1 1 auto;align-content:start}
    .pki{position:relative;aspect-ratio:1;border-radius:11px;overflow:clip;cursor:pointer;background:rgba(255,255,255,.06);outline:2px solid transparent;opacity:.55;transition:outline-color .12s,transform .12s,opacity .12s}
    .pki:hover{transform:scale(1.03);opacity:.85}
    .pki img{width:100%;height:100%;object-fit:cover;display:block}
    .pki .n{position:absolute;left:6px;bottom:4px;font-size:11px;font-weight:700;color:#fff;text-shadow:0 1px 3px #000}
    .pki .ck{position:absolute;top:6px;right:6px;width:20px;height:20px;border-radius:50%;border:2px solid rgba(255,255,255,.85);background:rgba(0,0,0,.35);display:grid;place-items:center;font-size:12px;font-weight:800;color:transparent}
    .pki.on{opacity:1;outline-color:#f07a1e}
    .pki.on .ck{background:linear-gradient(135deg,#b3214f,#f07a1e);border-color:transparent;color:#fff}
    .pkf{display:flex;align-items:center;gap:8px;margin-top:12px}
    .pkf span{flex:1;color:#c9b3c0;font-size:12px}
    .pkf .go{padding:9px 16px;border-radius:11px;background:linear-gradient(135deg,#b3214f,#e0572e 45%,#f07a1e);font:700 13px "Segoe UI",system-ui,sans-serif;color:#fff}
    .pkf .go[disabled]{opacity:.4;cursor:default}
  </style>
  <div class="wrap" hidden>
    <button class="main" title="Télécharger avec KasumiDL"><span class="ic"><svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="3.2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 4v11M6.5 10.5 12 16l5.5-5.5M5 20h14"/></svg></span>KasumiDL</button>
    <span class="sep"></span>
    <button class="more" title="Plus de choix"><svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg></button>
    <div class="menu" hidden></div>
  </div>
  <div class="pkr" hidden><div class="pkb"><div class="pkh"><b class="pt">Choisir les images</b><button class="btn all">Tout</button><button class="btn none">Aucune</button><button class="btn x">✕</button></div>
    <div class="pkg"></div><div class="pkf"><span class="inf">Chargement…</span><button class="go" disabled>Télécharger</button></div></div></div>
  <div class="toast" hidden><span class="ic"><svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"><path d="M12 4v11M6.5 10.5 12 16l5.5-5.5M5 20h14"/></svg></span><span class="tx"></span></div>`;
  const wrap = sh.querySelector(".wrap"), menu = sh.querySelector(".menu"), toastEl = sh.querySelector(".toast");

  // Pixiv : n° de l'image survolée dans sa série (…/123456789_p3_master1200.jpg)
  function pixivPage(el) {
    if (!on("pixiv.net") || !el || el.tagName !== "IMG") return -1;
    const url = bestUrl(el), m = url && url.match(/\/artworks\/(\d+)/);
    const s = (el.currentSrc || el.src || "").match(/\/(\d+)_p(\d+)[_.]/);
    return m && s && s[1] === m[1] ? +s[2] : -1;
  }
  // Autres sites : les images d'une même publication, dans l'ordre (le même que les fichiers téléchargés)
  function postImages(el) {
    if (!el || (el.tagName !== "IMG" && el.tagName !== "VIDEO")) return null;
    let box = null, sel = "";
    if (on("x.com") || on("twitter.com")) {
      // X : photos, GIF et vidéos du tweet, dans l'ordre de la publication (sans ceux d'un tweet cité)
      const art = el.closest("article"), id = ((bestUrl(el) || "").match(/\/status\/(\d+)/) || [])[1];
      if (!art || !id) return null;
      // X a retiré ses repères (data-testid) : on prend les vrais médias du tweet, dans l'ordre de la page
      const isMedia = (n) => n.tagName === "VIDEO" ? true : /pbs\.twimg\.com\/(media|tweet_video_thumb|amplify_video_thumb|ext_tw_video_thumb)\//.test(n.currentSrc || n.src || "");
      const otherTweet = (n) => { // média d'un tweet cité (lien vers un autre statut)
        for (let p = n.parentElement; p && p !== art; p = p.parentElement) {
          const h = (p.matches("a[href]") && p.getAttribute("href")) || "";
          if (/\/status\/\d+/.test(h) && !h.includes(`/status/${id}`)) return true;
        }
        return false;
      };
      const nearVideo = (n) => { let p = n; for (let k = 0; k < 4 && p; k++) { p = p.parentElement; if (p && p.querySelector("video")) return true; } return false; };
      const cands = [...art.querySelectorAll("video, img")].filter((n) => isMedia(n) && !otherTweet(n) && !(n.tagName === "IMG" && nearVideo(n)));
      if (cands.length < 2) return null;
      const imgs = cands, kinds = cands.map((n) => (n.tagName === "VIDEO" || /video_thumb/.test(n.src) ? "video" : "img"));
      const thumbs = cands.map((n) => (n.tagName === "VIDEO" ? n.poster : n.currentSrc || n.src));
      // case survolée : le média dont un ancêtre proche contient l'élément sous la souris (souvent un aperçu par-dessus)
      let i = cands.indexOf(el), best = 9;
      if (i < 0) cands.forEach((c, k) => { let p = c; for (let lv = 0; lv < 5 && p; lv++, p = p.parentElement) { if (p.contains(el) && lv < best) { best = lv; i = k; } } });
      return i >= 0 ? { imgs, thumbs, kinds, i } : null;
    }
    else if (on("bsky.app")) { box = el.closest('[data-testid^="feedItem"], [data-testid^="postThreadItem"]'); sel = 'img[src*="cdn.bsky.app/img/"]'; }
    else if (on("reddit.com")) { box = el.closest("shreddit-post"); sel = 'gallery-carousel img, img[src*="preview.redd.it"], img[src*="i.redd.it"]'; }
    else if (on("tumblr.com")) { box = el.closest("article"); sel = 'img[srcset*="media.tumblr.com"], img[src*="media.tumblr.com"]'; }
    if (!box) return null;
    const seen = new Set(), imgs = [];
    for (const im of box.querySelectorAll(sel)) {
      const key = (im.currentSrc || im.src || "").split("?")[0];
      if (!key || seen.has(key) || im.closest('[role="link"] [role="link"]')) continue; // pas les publications citées
      seen.add(key); imgs.push(im);
    }
    const i = imgs.indexOf(el);
    return imgs.length >= 2 && i >= 0 ? { imgs, thumbs: imgs.map((im) => im.currentSrc || im.src), i } : null;
  }
  // Publication de la page ouverte (pour la fenêtre de l'extension)
  function pagePostImages() {
    let first = null;
    if (on("x.com") || on("twitter.com")) {
      const id = (location.pathname.match(/\/status\/(\d+)/) || [])[1];
      for (const art of document.querySelectorAll("article")) {
        const n = art.querySelector('video, img[src*="pbs.twimg.com/media/"], img[src*="video_thumb/"]');
        if (n && id && (bestUrl(n) || "").includes(`/status/${id}`)) { first = n; break; }
      }
    } else if (on("bsky.app") && /\/post\//.test(location.pathname)) {
      for (const it of document.querySelectorAll('[data-testid^="postThreadItem"]')) { const im = it.querySelector('img[src*="cdn.bsky.app/img/"]'); if (im) { first = im; break; } }
    } else if (on("reddit.com") && /\/comments\//.test(location.pathname)) {
      const p = document.querySelector("shreddit-post");
      first = p && p.querySelector('gallery-carousel img, img[src*="preview.redd.it"], img[src*="i.redd.it"]');
    } else if (on("tumblr.com") && /\/post\//.test(location.pathname)) {
      const a = document.querySelector("article");
      first = a && a.querySelector('img[srcset*="media.tumblr.com"], img[src*="media.tumblr.com"]');
    }
    const post = first && postImages(first);
    return post ? post.thumbs : [];
  }
  try {
    chrome.runtime.onMessage.addListener((m, _s, reply) => { if (m && m.type === "postImgs") reply(pagePostImages()); });
  } catch {}
  // menu ▾ : sur Pixiv et les publications à plusieurs images, toute la série / juste celle-ci / choisir ; ailleurs, les formats
  function buildMenu() {
    let items;
    const post = !on("pixiv.net") && postImages(current);
    if (on("pixiv.net")) {
      const p = pixivPage(current);
      items = [["all", "▦  Toute la série"]];
      if (p >= 0) items.push(["one", `◻  Juste cette image (n° ${p + 1})`]);
      items.push(["pick", "☑  Choisir les images…"], ["-"], ["gif", "GIF  ·  animation"], ["mp4", "MP4  ·  animation"]);
    } else if (post) {
      items = [["all", `▦  Toute la publication (${post.imgs.length})`], ["one", `◻  Juste ${(post.kinds ? post.kinds[post.i] === "video" : post.imgs[post.i].tagName === "VIDEO") ? "celle-ci" : "cette image"} (n° ${post.i + 1})`], ["pick", "☑  Choisir lesquelles…"], ["-"],
        ...FORMATS.filter(([id]) => id !== "auto").map(([id, t]) => [id, id === "mp3" ? "♪  " + t + "  ·  audio" : "▶  " + t])];
    } else items = FORMATS.map(([id, t]) => [id, id === "auto" ? "✦  Auto" : id === "mp3" ? "♪  " + t + "  ·  audio" : "▶  " + t]);
    menu.innerHTML = items.map(([id, t]) => (id === "-" ? "<hr>" : `<button data-f="${id}">${t}</button>`)).join("");
  }
  (document.body || document.documentElement).appendChild(root);
  new MutationObserver(() => { if (!root.isConnected) (document.body || document.documentElement).appendChild(root); })
    .observe(document.documentElement, { childList: true });

  let current = null, hideTimer = 0, raf = 0, lastX = 0, lastY = 0, showTimer = 0, pending = null;

  function place(el) {
    const r = el.getBoundingClientRect();
    if (r.bottom < 0 || r.top > innerHeight) return hide();
    wrap.hidden = false;
    const w = wrap.offsetWidth || 130;
    wrap.style.top = Math.max(6, r.top + 8) + "px";
    wrap.style.left = Math.min(innerWidth - w - 6, Math.max(6, r.right - w - 8)) + "px";
  }
  function hide() { wrap.hidden = true; menu.hidden = true; current = null; pending = null; clearTimeout(showTimer); }

  function onMove() {
    raf = 0;
    if (!enabled || !pkr.hidden) return;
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
    toastEl.querySelector(".tx").textContent = msg;
    toastEl.hidden = true; void toastEl.offsetWidth; // relance l'animation
    toastEl.hidden = false;
    clearTimeout(toastEl._t);
    toastEl._t = setTimeout(() => (toastEl.hidden = true), 2600);
  }

  function download(format) {
    if (!current) return;
    const url = bestUrl(current);
    const msg = { type: "download", url, format };
    if (format === "all") msg.format = "auto";
    if (format === "one") {
      msg.format = "auto";
      const post = !on("pixiv.net") && postImages(current);
      msg.pages = [post ? post.i : pixivPage(current)];
      msg.type = "downloadSel";
    }
    if (format === "pick") { menu.hidden = true; openPicker(url, !on("pixiv.net") && postImages(current)); return; }
    menu.hidden = true;
    toast("Envoi à KasumiDL…");
    try {
      chrome.runtime.sendMessage(msg, (res) => {
        if (chrome.runtime.lastError) return toast("Recharge la page (extension mise à jour).");
        toast(res && res.msg ? res.msg : "KasumiDL ne répond pas");
      });
    } catch {
      toast("Recharge la page (extension mise à jour).");
    }
  }
  // ------------------------------------------------------------ choix des images d'une série Pixiv, sur la page
  const pkr = sh.querySelector(".pkr");
  for (const t of ["mousedown", "mouseup", "pointerdown", "pointerup", "click", "wheel", "keydown"]) pkr.addEventListener(t, (e) => e.stopPropagation());
  async function openPicker(url, post) {
    const m = url && url.match(/artworks\/(\d+)/);
    if (!m && !post) return toast("Rien à choisir ici");
    const id = m ? m[1] : "", sel = new Set(), g = pkr.querySelector(".pkg"), inf = pkr.querySelector(".inf"), go = pkr.querySelector(".go");
    const sendUrl = m ? `https://www.pixiv.net/artworks/${id}` : url;
    let pages = [], last = -1;
    hide(); // le bouton au survol ne reste pas par-dessus
    g.innerHTML = ""; inf.textContent = "Chargement…"; go.disabled = true; pkr.hidden = false;
    const upd = () => {
      g.querySelectorAll(".pki").forEach((el) => el.classList.toggle("on", sel.has(+el.dataset.i)));
      inf.textContent = sel.size ? `${sel.size} image${sel.size > 1 ? "s" : ""} sur ${pages.length}` : `Clique sur les images à garder (${pages.length})`;
      go.disabled = !sel.size;
      go.textContent = !sel.size ? "Télécharger" : sel.size === pages.length ? "Tout télécharger" : `Télécharger ${sel.size}`;
    };
    if (post) { // images déjà dans la page
      pages = post.thumbs.map((t) => ({ urls: { small: t } }));
      pkr.querySelector(".pt").textContent = "Choisir dans la publication";
    } else try {
      const r = await fetch(`/ajax/illust/${id}/pages`, { credentials: "include" });
      const d = await r.json();
      pages = (d && d.body) || [];
      const t = document.querySelector("h1"); pkr.querySelector(".pt").textContent = t && t.textContent.trim() ? t.textContent.trim() : "Choisir les images";
    } catch { inf.textContent = "Impossible de lire la série"; return; }
    pages.forEach((p, i) => {
      const el = document.createElement("div");
      el.className = "pki"; el.dataset.i = i;
      el.innerHTML = `<img loading="lazy" alt=""><span class="n">${i + 1}</span><span class="ck">✓</span>`;
      el.querySelector("img").src = p.urls.small || p.urls.thumb_mini || p.urls.regular;
      el.onclick = (e) => {
        if (e.shiftKey && last >= 0) { const on = !sel.has(i); for (let k = Math.min(last, i); k <= Math.max(last, i); k++) on ? sel.add(k) : sel.delete(k); }
        else sel.has(i) ? sel.delete(i) : sel.add(i);
        last = i; upd();
      };
      g.appendChild(el);
    });
    upd();
    pkr.querySelector(".all").onclick = () => { pages.forEach((_, i) => sel.add(i)); upd(); };
    pkr.querySelector(".none").onclick = () => { sel.clear(); upd(); };
    pkr.querySelector(".x").onclick = () => (pkr.hidden = true);
    pkr.onclick = (e) => { if (e.target === pkr) pkr.hidden = true; };
    go.onclick = () => {
      pkr.hidden = true;
      toast("Envoi à KasumiDL…");
      try {
        chrome.runtime.sendMessage({ type: "downloadSel", url: sendUrl, format: "auto", pages: [...sel].sort((a, b) => a - b) }, (res) => {
          if (chrome.runtime.lastError || !res) return toast("Extension à recharger : chrome://extensions › KasumiDL › ↻, puis recharge la page.");
          toast(res.msg || "KasumiDL ne répond pas");
        });
      } catch { toast("Recharge la page (extension mise à jour)."); }
    };
  }
  document.addEventListener("keydown", (e) => { if (e.key === "Escape" && !pkr.hidden) pkr.hidden = true; }, true);

  const stop = (e) => { e.preventDefault(); e.stopPropagation(); };
  for (const t of ["mousedown", "mouseup", "pointerdown", "pointerup", "click", "dblclick"]) {
    wrap.addEventListener(t, (e) => e.stopPropagation()); // ne pas declencher le lecteur du site
  }
  sh.querySelector(".main").addEventListener("click", (e) => { stop(e); download("auto"); });
  sh.querySelector(".more").addEventListener("click", (e) => { stop(e); if (menu.hidden) buildMenu(); menu.hidden = !menu.hidden; });
  menu.addEventListener("click", (e) => {
    const b = e.target.closest("button[data-f]");
    if (b) { stop(e); download(b.dataset.f); }
  });
})();
