// KasumiDL - Anime Master : regarde passer les boosters et prévient les compagnes de bureau (KasumiBureau).
// Lecture seule : ce script ne clique sur rien, ne modifie rien et n'envoie rien au site.
(() => {
  const RANGS = { "commune": 1, "peu commune": 2, "rare": 3, "epique": 4, "legendaire": 5, "mythique": 6, "manga": 7, "secret": 8, "secrete": 8 };
  const net = (s) => s.normalize("NFD").replace(/[\u0300-\u036f]/g, "").replace(/\s+/g, " ").trim().toLowerCase();
  const ici = () => /^anime master\b/i.test(document.title) || /^anime master$/i.test((document.querySelector('meta[property="og:site_name"],meta[name="application-name"]') || {}).content || "");

  let phase = "calme", meilleur = 0, vue = 0, signe = 0, finA = 0, minuteur = 0;

  // nom et série imprimés sur la carte dévoilée : le nom est juste sous l'étiquette de rareté, au même
  // alignement ; la série est plus bas. La pile contient aussi les cartes suivantes : on prend celle du dessus.
  function lis(txt, rang) {
    const vus = [];
    for (const [e, brut] of txt) {
      const s = brut.replace(/\s+/g, " ").trim();
      if (e && s.length > 1) { const r = visible(e); if (r && r.left > innerWidth * 0.15 && r.right < innerWidth * 0.85) vus.push({ e, s, r }); }
    }
    const neuve = vus.some((v) => net(v.s) === "nouvelle" && v.r.top < innerHeight * 0.5);
    let choix = null;
    for (const b of vus) {
      if (RANGS[net(b.s)] !== rang || b.r.top > innerHeight * 0.5) continue;
      const col = vus.filter((v) => v !== b && Math.abs(v.r.left - b.r.left) < 34 && v.r.top > b.r.top + 4 && !RANGS[net(v.s)]).sort((x, y) => x.r.top - y.r.top);
      const nom = col.find((v) => v.r.top < b.r.bottom + 45);
      if (!nom) continue;
      const serie = col.find((v) => v.r.top > nom.r.bottom + 60 && v.r.top < b.r.top + innerHeight * 0.5 && !/visuel officiel| · |\d\/\d|glisse/i.test(v.s));
      const c = { nom: nom.s, serie: serie ? serie.s : "", rang: 1e9, large: nom.r.height };
      const pile = document.elementsFromPoint((nom.r.left + nom.r.right) / 2, (nom.r.top + nom.r.bottom) / 2);
      const i = pile.findIndex((x) => x === nom.e || x.contains(nom.e) && x.contains(b.e) && !x.contains(document.querySelector("main,#root,#__next") || document.body));
      if (i >= 0) c.rang = i;
      if (!choix || c.rang < choix.rang || c.rang === choix.rang && c.large > choix.large) choix = c;
    }
    return choix ? { nom: choix.nom, serie: choix.serie, neuve } : { neuve };
  }

  function dit(quoi, rang, plus) {
    try {
      chrome.runtime.sendMessage({ type: "booster", quoi, rang: rang || 0, ...plus }, () => void chrome.runtime.lastError);
    } catch { clearInterval(minuteur); } // extension mise à jour : cette copie ne sert plus
  }
  const visible = (e) => {
    if (e.checkVisibility && !e.checkVisibility({ opacityProperty: true, visibilityProperty: true })) return null;
    const r = e.getBoundingClientRect();
    return r.width > 0 && r.height > 0 && r.bottom > 0 && r.top < innerHeight && r.right > 0 && r.left < innerWidth ? r : null;
  };

  // textes propres à chaque élément (React coupe « Booster 4 / 5 » en plusieurs morceaux)
  function textes() {
    const m = new Map(), w = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let n; (n = w.nextNode());) {
      if (n.data.length > 59) continue;
      const deja = m.get(n.parentElement) || "", colle = n.previousSibling && n.previousSibling.nodeType === 3;
      m.set(n.parentElement, deja + (deja && !colle ? " " : "") + n.data); // « Black<br>Jack » reste en deux mots
    }
    return m;
  }

  function regarde() {
    if (document.hidden || !document.body) return;
    const t = Date.now();
    let attente = false, revele = false, encours = false, resume = false, carte = 0, bilan = 0;
    const txt = textes();
    for (const [e, brut] of txt) {
      if (!e) continue;
      const s = net(brut);
      if (s.length < 3 || s.length > 45) continue;
      const m = /^(\d+ )?(.+?)s?$/.exec(s);
      const rang = m && !/^0+ $/.test(m[1] || "") ? RANGS[m[2]] || 0 : 0;
      if (rang) {
        const r = visible(e);
        if (!r) continue;
        bilan = Math.max(bilan, rang);
        // l'étiquette sous la carte dévoilée : au centre, dans la moitié basse. Celle imprimée sur les cartes
        // est plus haut ; on n'en tient pas compte, la pile contient déjà les suivantes.
        if (!m[1] && r.top > innerHeight * 0.5 && Math.abs((r.left + r.right) / 2 - innerWidth / 2) < Math.max(70, innerWidth * 0.05)) carte = rang;
      } else if (/^(reste appuye|maintiens|appuie|touche).* ouvrir/.test(s)) attente = attente || !!visible(e);
      else if (/^glisse vers le haut/.test(s) || /^booster \d+ ?\/ ?\d+$/.test(s)) revele = revele || !!visible(e);
      else if (s === "tout passer") encours = encours || !!visible(e);
      else if (/^\d+ boosters? ouverts?$|^boosters? ouverts?$/.test(s)) resume = resume || !!visible(e);
    }

    if (resume) {
      if (phase === "attente" || phase === "ouverture") { phase = "bilan"; finA = t + 600; }
      if (phase === "bilan" && t >= finA) { phase = "resume"; dit("fin", Math.max(meilleur, bilan)); }
      return;
    }
    if (phase === "resume" || phase === "bilan") phase = "calme";

    if (attente || encours || revele || carte && phase !== "calme") signe = t;
    if (attente && phase !== "attente") { phase = "attente"; meilleur = 0; vue = 0; dit("attente"); }
    if (revele && phase !== "ouverture") { phase = "ouverture"; meilleur = 0; vue = 0; dit("ouvre"); }
    if (phase === "ouverture" && carte !== vue) {
      vue = carte;
      meilleur = Math.max(meilleur, carte);
      if (carte >= 4) dit("carte", carte, lis(txt, carte));
    }
    if (phase === "attente" && t - signe > 7000) { phase = "calme"; dit("rien"); }
    if (phase === "ouverture" && t - signe > 2500) { phase = "calme"; dit(meilleur ? "fin" : "rien", meilleur); }
  }

  let essais = 0;
  const attends = setInterval(() => { // le titre peut n'arriver qu'une fois l'appli du site chargée
    if (ici()) { clearInterval(attends); minuteur = setInterval(regarde, 250); } else if (++essais > 8) clearInterval(attends);
  }, 1000);
})();
