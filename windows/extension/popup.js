const API = "http://127.0.0.1:47391";
const $ = (s) => document.querySelector(s);
let tab = null;

function setStatus(ok) {
  $("#dot").className = "dot " + (ok ? "ok" : "bad");
  $("#status").textContent = ok ? "connecté" : "appli fermée";
  $("#launch").style.display = ok ? "none" : "block";
}

const stateText = (j) => {
  if (j.status === "running") {
    if (j.phase && j.phase.startsWith("convert")) return "Conversion…";
    return j.pct >= 0 ? Math.round(j.pct) + " %" : "Analyse…";
  }
  return { pending: "En attente", done: "Terminé ✓", error: "Erreur", canceled: "Annulé", paused: "En pause", scheduled: "Cette nuit", choose: "À choisir dans KasumiDL" }[j.status] || j.status;
};

function render(S) {
  const p = S.pixiv || {};
  $("#pixiv").textContent = p.connected
    ? `Connecté${p.name ? " · " + p.name : ""}${p.premium ? " · Premium" : ""} ✓`
    : p.checking ? "Vérification…" : "Pas connecté à Pixiv";
  $("#pixivBtn").hidden = !!p.connected;
  const jobs = [...(S.jobs || [])].reverse().slice(0, 4);
  $("#jobsSec").hidden = !jobs.length;
  $("#jobs").innerHTML = "";
  for (const j of jobs) {
    const d = document.createElement("div");
    d.className = "job " + j.status;
    d.innerHTML = `<div class="th"></div><div class="tx"><div class="t"></div><div class="s"></div>` +
      (j.status === "running" ? `<div class="bar"><i style="width:${j.pct >= 0 ? j.pct : 15}%"></i></div>` : "") + `</div>`;
    const th = d.querySelector(".th");
    if (j.thumb && /^https?:|^\/api\//.test(j.thumb)) th.style.backgroundImage = `url("${(j.thumb.startsWith("/") ? API : "") + j.thumb}")`;
    else th.textContent = j.kind === "file" ? "📄" : j.kind === "model" ? "🧠" : "🎬";
    d.querySelector(".t").textContent = (j.format && j.format !== "auto" ? "[" + j.format.toUpperCase() + "] " : "") + (j.title || j.url);
    d.querySelector(".s").textContent = j.site + " · " + stateText(j) + (j.note ? " · " + j.note : "");
    $("#jobs").appendChild(d);
  }
}

function connect() {
  const es = new EventSource(API + "/api/events");
  es.onmessage = (e) => { setStatus(true); render(JSON.parse(e.data)); };
  es.onerror = () => { setStatus(false); };
}

async function init() {
  [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
  const ok = tab && /^https?:/.test(tab.url);
  $("#page").textContent = ok ? (tab.title || tab.url) : "Rien à télécharger ici";
  $("#page").title = tab ? tab.url : "";
  $("#host").textContent = ok ? new URL(tab.url).hostname.replace(/^www\./, "") : "Ouvre une page avec une vidéo, une image ou un fichier.";
  if (ok && tab.favIconUrl && /^https?:|^data:/.test(tab.favIconUrl)) { $("#fav").onerror = () => ($("#fav").hidden = true); $("#fav").src = tab.favIconUrl; $("#fav").hidden = false; }
  document.querySelectorAll("button[data-f]").forEach((b) => {
    b.disabled = !ok;
    b.onclick = () => {
      $("#msg").textContent = "Envoi…";
      chrome.runtime.sendMessage({ type: "download", url: tab.url, format: b.dataset.f, tabId: tab.id }, (r) => {
        $("#msg").textContent = r && r.msg ? r.msg : "KasumiDL ne répond pas";
      });
    };
  });
  // Pixiv : choisir les images de la série
  const isPx = ok && /pixiv\.net\/(en\/)?artworks\/\d+/.test(tab.url);
  $("#pxBtn").style.display = isPx ? "" : "none";
  // autres sites (X, Bluesky, Reddit…) : la page ouverte nous donne les images de sa publication
  let postPages = null;
  if (ok && !isPx) {
    try {
      chrome.tabs.sendMessage(tab.id, { type: "postImgs" }, (r) => {
        if (chrome.runtime.lastError || !r || r.length < 2) return;
        postPages = r.map((t, i) => ({ i, t }));
        $("#pxBtn").textContent = `▦ Choisir les images de la publication (${r.length})…`;
        $("#pxBtn").style.display = "";
      });
    } catch {}
  }
  try { $("#ver").textContent = "v" + chrome.runtime.getManifest().version; } catch {}
  // choix image par image, directement ici
  const pxId = isPx ? tab.url.match(/artworks\/(\d+)/)[1] : "";
  const sel = new Set();
  let pages = [];
  const pkUpd = () => {
    document.querySelectorAll(".pki").forEach((el) => el.classList.toggle("on", sel.has(+el.dataset.i)));
    $("#pkInfo").textContent = pages.length ? (sel.size ? `${sel.size} image${sel.size > 1 ? "s" : ""} sur ${pages.length}` : `Clique sur les images à garder (${pages.length})`) : $("#pkInfo").textContent;
    $("#pkGo").disabled = !sel.size;
    $("#pkGo").textContent = sel.size ? `Télécharger ${sel.size === pages.length ? "toute la série" : sel.size + " image" + (sel.size > 1 ? "s" : "")}` : "Télécharger la sélection";
  };
  $("#pxBtn").onclick = async () => {
    const open = $("#pick").hidden;
    $("#pick").hidden = !open;
    if (!open || pages.length) return;
    try {
      if (postPages) pages = postPages;
      else {
        const r = await fetch(API + "/api/pixiv/pages?id=" + pxId, { headers: { "X-ClipDL": "1" } });
        const d = await r.json();
        if (d.error || !d.pages || !d.pages.length) { $("#pkInfo").textContent = d.error || "Aucune image trouvée"; return; }
        pages = d.pages;
      }
      if (pages.length === 1) { $("#pkInfo").textContent = "Une seule image dans cette œuvre"; }
      const g = $("#pkGrid"); g.innerHTML = "";
      let last = -1;
      for (const p of pages) {
        const el = document.createElement("div");
        el.className = "pki"; el.dataset.i = p.i; el.style.animationDelay = Math.min(p.i, 16) * 15 + "ms";
        el.innerHTML = `<img loading="lazy" alt=""><span class="n">${p.i + 1}</span><span class="ck">✓</span>`;
        el.querySelector("img").src = postPages ? p.t : API + "/api/pxthumb?u=" + encodeURIComponent(p.t);
        el.onclick = (e) => {
          if (e.shiftKey && last >= 0) { const on = !sel.has(p.i); for (let k = Math.min(last, p.i); k <= Math.max(last, p.i); k++) on ? sel.add(k) : sel.delete(k); }
          else sel.has(p.i) ? sel.delete(p.i) : sel.add(p.i);
          last = p.i; pkUpd();
        };
        g.appendChild(el);
      }
      pkUpd();
    } catch { $("#pkInfo").textContent = "KasumiDL ne répond pas : lance l'appli."; }
  };
  $("#pkAll").onclick = () => { pages.forEach((p) => sel.add(p.i)); pkUpd(); };
  $("#pkNone").onclick = () => { sel.clear(); pkUpd(); };
  // envoi direct à KasumiDL (sans passer par l'arrière-plan de l'extension : le choix arrive toujours)
  $("#pkGo").onclick = async () => {
    $("#msg").textContent = "Envoi…";
    const pagesSel = [...sel].sort((a, b) => a - b);
    let cookies = [];
    try {
      cookies = (await chrome.cookies.getAll({ url: tab.url })).map((c) => ({ domain: c.domain, path: c.path, name: c.name, value: c.value,
        secure: c.secure, httpOnly: c.httpOnly, hostOnly: c.hostOnly, expirationDate: c.expirationDate || 0 }));
    } catch {}
    try {
      const r = await fetch(API + "/api/add", { method: "POST", headers: { "X-ClipDL": "1", "Content-Type": "application/json" },
        body: JSON.stringify({ text: tab.url, format: "auto", pages: pagesSel, explicit: true, cookies }) });
      const d = await r.json();
      $("#msg").textContent = d.added ? `${pagesSel.length} image${pagesSel.length > 1 ? "s" : ""} envoyée${pagesSel.length > 1 ? "s" : ""} à KasumiDL ✓` : "Déjà dans KasumiDL";
    } catch { $("#msg").textContent = "KasumiDL ne répond pas"; }
  };
  $("#launchBtn").onclick = () => {
    $("#msg").textContent = "Lancement de KasumiDL… (accepte la demande de Chrome)";
    chrome.runtime.sendMessage({ type: "launch", tabId: tab && tab.id }, (r) => {
      $("#msg").textContent = r && r.ok ? "KasumiDL est lancé ✓" : "Impossible de lancer KasumiDL.";
    });
  };
  $("#open").onclick = () => fetch(API + "/api/open", { method: "POST", headers: { "X-ClipDL": "1" } });
  $("#pixivBtn").onclick = () => chrome.tabs.create({ url: "https://accounts.pixiv.net/login" });
  // bouton au survol : partout, et site par site
  const host = ok ? new URL(tab.url).hostname.replace(/^www\./, "") : "";
  chrome.storage.local.get({ hover: true, offSites: [] }, (v) => {
    $("#hover").checked = v.hover;
    $("#siteRow").hidden = !ok || !v.hover;
    $("#site").checked = !(v.offSites || []).includes(host);
    $("#siteTxt").textContent = "Aussi sur " + host;
  });
  $("#hover").onchange = (e) => { chrome.storage.local.set({ hover: e.target.checked }); $("#siteRow").hidden = !ok || !e.target.checked; };
  $("#site").onchange = (e) => chrome.storage.local.get({ offSites: [] }, (v) => {
    const set = new Set(v.offSites || []);
    if (e.target.checked) set.delete(host); else set.add(host);
    chrome.storage.local.set({ offSites: [...set] });
  });
  // extension pas à jour avec l'appli : on la recharge (KasumiDL a déjà mis les nouveaux fichiers en place)
  chrome.runtime.sendMessage({ type: "checkExt" });
  const capInfo = () => chrome.runtime.sendMessage({ type: "captureState" }, (c) => {
    if (!c) return;
    $("#capture").checked = !!c.capture;
    $("#capInfo").textContent = c.paused ? "En pause : le navigateur télécharge lui-même." :
      c.capture ? (c.minMB ? `Fichiers de plus de ${c.minMB} Mo, accélérés par KasumiDL.` : "Tous les fichiers, accélérés par KasumiDL.") : "Désactivé.";
  });
  $("#capture").onchange = async (e) => {
    try { await fetch(API + "/api/config", { method: "POST", headers: { "X-ClipDL": "1", "Content-Type": "application/json" }, body: JSON.stringify({ capture: e.target.checked }) }); } catch {}
    setTimeout(capInfo, 200);
  };
  $("#capPause").onclick = () => chrome.runtime.sendMessage({ type: "capturePause" }, capInfo);
  // dernier fichier laissé au navigateur, et pourquoi
  const WHY = {
    offline: "KasumiDL était fermé", pause: "capture en pause", blob: "fichier fabriqué par la page, sans lien à envoyer",
    type: "type laissé au navigateur (Paramètres de KasumiDL)", small: "plus petit que la taille minimum", error: "KasumiDL n'a pas répondu à temps",
  };
  chrome.storage.session.get("left", ({ left }) => {
    if (!left || !WHY[left.why]) return;
    $("#leftRow").hidden = false;
    $("#leftTxt").textContent = `Laissé au navigateur : ${left.name.length > 40 ? left.name.slice(0, 38) + "…" : left.name} (${WHY[left.why]})`;
    $("#leftAll").hidden = left.why !== "small";
  });
  $("#leftAll").onclick = async () => {
    try {
      const r = await fetch(API + "/api/config", { method: "POST", headers: { "X-ClipDL": "1", "Content-Type": "application/json" }, body: JSON.stringify({ captureMinMB: 0 }) });
      if (!r.ok) throw 0;
      $("#leftTxt").textContent = "C'est réglé : même les petits fichiers iront dans KasumiDL.";
      $("#leftAll").hidden = true;
      chrome.runtime.sendMessage({ type: "captureReset" }, capInfo);
    } catch { $("#leftTxt").textContent = "KasumiDL ne répond pas : lance l'appli."; }
  };
  capInfo();
  connect();
}
init();
