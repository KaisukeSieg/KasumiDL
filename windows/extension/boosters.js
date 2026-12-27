// KasumiDL - Anime Master : regarde passer les boosters et prévient les compagnes de bureau (KasumiBureau).
// Lecture seule : ce script ne clique sur rien, ne modifie rien et n'envoie rien au site.
(() => {
  if (!/(^|\.)animemastercard\.cc$/.test(location.hostname)) return;
  // du plus précis au plus court : « peu commune » avant « commune », « manga signée » avant « manga »
  const RANGS = [[/signee|signature/, 9], [/manga/, 8], [/secret/, 7], [/mythique/, 6], [/legendaire/, 5], [/epique/, 4], [/peu commune/, 2], [/\brare/, 3], [/commune/, 1]];
  const net = (s) => (s || "").normalize("NFD").replace(/[\u0300-\u036f]/g, "").replace(/\s+/g, " ").trim().toLowerCase();
  const rangDe = (s) => { const t = net(s), r = t && RANGS.find(([m]) => m.test(t)); return r ? r[1] : 0; };
  const $ = (s, d = document) => d.querySelector(s);
  const visible = (e) => {
    if (!e || e.checkVisibility && !e.checkVisibility({ visibilityProperty: true })) return false;
    const r = e.getBoundingClientRect();
    return r.width > 0 && r.height > 0;
  };
  // le texte affiché, mots séparés même quand le nom est coupé sur deux lignes
  const lit = (e) => {
    if (!e) return "";
    const w = document.createTreeWalker(e, NodeFilter.SHOW_TEXT), l = [];
    for (let n; (n = w.nextNode());) l.push(n.data);
    return l.join(" ").replace(/\s+/g, " ").trim();
  };

  let phase = "calme", meilleur = 0, finA = 0, sans = 0, vides = 0, minuteur = 0, vues = new WeakSet(), derniere = "";

  function dit(quoi, rang, plus) {
    try {
      chrome.runtime.sendMessage({ type: "booster", quoi, rang: rang || 0, ...plus }, () => void chrome.runtime.lastError);
    } catch { clearInterval(minuteur); } // extension mise à jour : cette copie ne sert plus
  }

  // la carte du dessus de la pile, face visible
  function dessus(zone) {
    const r = zone.getBoundingClientRect(), x = r.left + r.width / 2;
    for (const q of [0.5, 0.35, 0.65]) {
      for (const e of document.elementsFromPoint(x, r.top + r.height * q)) {
        const c = zone.contains(e) && e.closest(".acard");
        if (c) return c;
        if (zone.contains(e) && e.closest(".back,.rv-dos")) return null; // encore de dos : on ne gâche pas la surprise
      }
    }
    return null;
  }

  function carte(t) {
    const zone = $("#r-zone");
    if (!zone) return;
    const e = $("#r-info .rar") || $("#r-info"), mot = visible(e) ? net(lit(e)) : "";
    let rang = rangDe(mot), c = dessus(zone);
    if (!rang) { // pas (encore) d'étiquette : au bout d'une seconde, on se fie à la carte elle-même
      derniere = "";
      vides = vides || t;
      if (!c || vues.has(c) || t - vides < 1000) return;
      rang = rangDe(lit($(".ctab", c)));
      if (!rang) return;
    } else {
      vides = 0;
      if (c && rangDe(lit($(".ctab", c))) !== rang) c = null;
      if (!c) c = [...zone.querySelectorAll(".acard")].find((x) => !vues.has(x) && visible(x) && rangDe(lit($(".ctab", x))) === rang) || null;
      if (c ? vues.has(c) : mot === derniere) return;
      derniere = mot;
    }
    if (c) vues.add(c);
    meilleur = Math.max(meilleur, rang);
    if (rang >= 4) {
      const neuve = [...document.querySelectorAll("#reveal .badge-new")].some(visible);
      dit("carte", rang, { nom: c ? lit($(".cname", c)) : "", serie: c ? lit($(".cser", c)) : "", neuve });
    }
  }

  function regarde() {
    if (document.hidden) return;
    const t = Date.now();
    if (visible($("#recap"))) {
      if (phase === "attente" || phase === "ouverture") { phase = "bilan"; finA = t + 800; }
      if (phase === "bilan" && t >= finA) {
        phase = "resume";
        for (const e of document.querySelectorAll("#recap .acard .ctab")) meilleur = Math.max(meilleur, rangDe(lit(e)));
        dit("fin", meilleur);
      }
      return;
    }
    if (phase === "resume" || phase === "bilan") phase = "calme";
    if (visible($("#opening"))) {
      sans = 0;
      if (phase === "calme") { phase = "attente"; meilleur = 0; vues = new WeakSet(); derniere = ""; vides = 0; dit("attente"); }
      if (visible($("#reveal"))) {
        if (phase === "attente") { phase = "ouverture"; dit("ouvre"); }
        carte(t);
      }
      return;
    }
    if (phase === "calme") return;
    sans = sans || t;
    if (t - sans > 1500) { dit(phase === "ouverture" && meilleur ? "fin" : "rien", meilleur); phase = "calme"; sans = 0; }
  }

  minuteur = setInterval(regarde, 200);
  dit("bonjour");
})();
