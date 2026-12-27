// KasumiDL - Anime Master : regarde passer les boosters et prévient les compagnes de bureau (KasumiBureau).
// Lecture seule : ce script ne clique sur rien, ne modifie rien et n'envoie rien au site.
(() => {
  if (!/(^|\.)animemastercard\.cc$/.test(location.hostname)) return;
  // du plus précis au plus court : « peu commune » avant « commune », « manga signée » avant « manga »
  const RANGS = [[/signee|signature/, 9], [/manga/, 8], [/secret/, 7], [/mythique/, 6], [/legendaire/, 5], [/epique/, 4], [/peu commune/, 2], [/\brare/, 3], [/commune/, 1]];
  const net = (s) => (s || "").normalize("NFD").replace(/[\u0300-\u036f]/g, "").replace(/\s+/g, " ").trim().toLowerCase();
  // cartes d'événement, au niveau d'une Mythique : elles ont leur propre étiquette et leurs propres couleurs
  const genreDe = (s) => (/^(noel|hiver|halloween)\b/.exec(net(s)) || [])[1] || "";
  const evenement = (s) => { const t = net(s); return t.length > 2 && t.length < 25 && !RANGS.some(([m]) => m.test(t)); };
  const rangDe = (s) => genreDe(s) ? 6 : rangSimple(s);
  const rangSimple = (s) => { const t = net(s), r = t && RANGS.find(([m]) => m.test(t)); return r ? r[1] : 0; };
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

  const special = (e) => genreDe(e) ? { genre: genreDe(e), etiquette: e } : evenement(e) ? { genre: "evenement", etiquette: e } : {};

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
    // étiquette inconnue, la même sous la carte et dessus : un nouvel événement
    if (!rang && c && evenement(mot) && net(lit($(".ctab", c))) === mot.replace(/[^a-z0-9' ]/g, "").trim()) rang = 6;
    if (!rang) { // pas (encore) d'étiquette : au bout d'une seconde, on se fie à la carte elle-même
      derniere = "";
      vides = vides || t;
      if (!c || vues.has(c) || t - vides < 1000) return;
      const e = lit($(".ctab", c));
      rang = rangDe(e) || (evenement(e) ? 6 : 0);
      if (!rang) return;
    } else {
      vides = 0;
      const pareil = (x) => { const e = lit($(".ctab", x)); return (rangDe(e) || (evenement(e) ? 6 : 0)) === rang && genreDe(e) === genreDe(mot); };
      if (c && !pareil(c)) c = null;
      if (!c) c = [...zone.querySelectorAll(".acard")].find((x) => !vues.has(x) && visible(x) && pareil(x)) || null;
      if (c ? vues.has(c) : mot === derniere) return;
      derniere = mot;
    }
    if (c) vues.add(c);
    meilleur = Math.max(meilleur, rang);
    { // toutes les cartes : elles piochent en même temps
      const neuve = [...document.querySelectorAll("#reveal .badge-new")].some(visible);
      dit("carte", rang, { nom: c ? lit($(".cname", c)) : "", serie: c ? lit($(".cser", c)) : "", neuve, ...special(c ? lit($(".ctab", c)) : mot) });
    }
  }

  // ---- le reste du site : réserve, doré commun, fusion, évolution, duels
  const dits = {};
  let objectif = "", reserveVue = "", reserveA = 0, dore = false, fusion = "", evolution = null, duel = null, fini = null;

  function autour(t) {
    const pile = $("#pill-stock"), n = pile && /^\s*(\d+)/.exec(lit($("b", pile)));
    if (n) {
      const s = lit($("small", pile)), h = /(\d+):(\d+)/.exec(s), b = /toutes les (\d+) min, (\d+) en/.exec(pile.title || "");
      const cle = n[1] + (h ? "" : s);
      if (cle !== reserveVue || t - reserveA > 60000) {
        reserveVue = cle; reserveA = t;
        dit("reserve", 0, { stock: +n[1], reste: h ? h[1] * 60 + +h[2] : 0, tous: b ? +b[1] : 5, max: b ? +b[2] : 20, pleine: /max/i.test(s) });
      }
    }
    let o = $(".go-tx"), m = null; // objectif commun : « 124 / 20 000 »
    for (let i = 0; o && i < 4 && !(m = /(\d[\d\s]*)\/\s*(\d[\d\s]*\d)/.exec(lit(o))); i++) o = o.parentElement;
    if (m) {
      const cle = net(m[0]);
      if (cle !== objectif) { objectif = cle; dit("objectif", 0, { fait: +m[1].replace(/\D/g, ""), but: +m[2].replace(/\D/g, "") }); }
    }
    const une = (cle, quoi, plus) => { if (dits[quoi] !== cle) { dits[quoi] = cle; dit(quoi, 0, plus); } };
    for (const p of document.querySelectorAll(".pk")) { // Booster Mystère : « 4 / 4 aujourd'hui »
      if (!/myst/i.test(lit($(".pk-badge", p)))) continue;
      const k = /(\d+)\s*\/\s*(\d+)\s*aujourd/i.exec(lit($(".pk-prog", p)));
      if (k) une(k[0], "mystere", { fait: +k[1], but: +k[2] });
    }
    const vs = $(".bv-q .bv-ql b"); // duels gratuits
    if (vs) {
      const r = lit($(".bv-q small")), h = /(\d+):(\d+)/.exec(r), mn = /(\d+)\s*min/.exec(r), x = /\/\s*(\d+)/.exec(($(".bv-q .bv-dt") || document.body).getAttribute("aria-label") || "");
      une(lit(vs) + /pleine/i.test(r), "duels", { stock: parseInt(lit(vs), 10) || 0, reste: h ? h[1] * 60 + +h[2] : mn ? mn[1] * 60 : 0, max: x ? +x[1] : 10, pleine: /pleine/i.test(r) });
    }
    const auj = $(".jo-bonus .jo-days li.now"); // bonus de connexion
    if (auj && visible(auj)) { const pris = auj.classList.contains("had") || !!$(".jo-bonus .jo-ch.got"); une(new Date().toDateString() + pris, "bonus", { pleine: pris }); }

    const g = visible($(".go-get"));
    if (g && !dore) dit("dore");
    dore = g;

    const res = $("#fuse .fz-res"), nom = res && $(".fz-name", res);
    if (nom && visible(res)) {
      if (fusion !== "faite") { fusion = "faite"; dit("fusion", rangDe(lit($(".rar", res))), { ...special(lit($(".rar .rname", res))), nom: ([...nom.childNodes].find((x) => x.nodeType === 3) || {}).data || "", neuve: !!$(".fz-new", nom) }); }
    } else if (visible($("#fuse .charge"))) {
      if (fusion !== "encours") { fusion = "encours"; dit("fusionne"); }
    } else if (fusion === "faite" || !visible($("#fuse"))) fusion = "";

    const evo = $(".evo-ov"), er = evo && $(".evo-res", evo);
    if (evo && evo !== evolution && er && !er.hidden) { evolution = evo; dit("evolution", 8, { nom: lit($(".evo-b .cname", evo)) }); }

    // duel de boosters (à deux, à trois, arène) puis Duel d'aura
    const scene = $(".bds-arena,.bch-arena,.b3-arena"), ban = $(".bds-banner.show"), aura = $(".d2-end[data-fin]");
    if (!ban && !aura) fini = null; // revanche
    if (!scene) duel = null;
    if (scene && visible(scene) && scene !== duel) { duel = scene; if (!ban) dit("duel"); }
    if (ban && ban !== fini && /\b(win|lose|draw)\b/.test(ban.className)) {
      fini = ban;
      dit(/\bwin\b/.test(ban.className) ? "gagne" : /\blose\b/.test(ban.className) ? "perdu" : "egal");
    } else if (aura && aura !== fini) {
      fini = aura;
      dit({ gagne: "gagne", perdu: "perdu" }[aura.dataset.fin] || "egal");
    }
  }

  function regarde() {
    if (document.hidden) return;
    const t = Date.now();
    autour(t);
    if (visible($("#recap"))) {
      if (phase === "attente" || phase === "ouverture") { phase = "bilan"; finA = t + 800; }
      if (phase === "bilan" && t >= finA) {
        phase = "resume";
        let top = null, haut = meilleur; // ouverture passée d'un coup : la meilleure carte n'a pas encore été annoncée
        for (const c of document.querySelectorAll("#recap .acard")) {
          const e = lit($(".ctab", c)), r = rangDe(e) || (evenement(e) ? 6 : 0);
          if (r > haut) { haut = r; top = c; }
        }
        for (const e of document.querySelectorAll("#recap .rr-tiers li span")) haut = Math.max(haut, rangDe(lit(e)));
        if (haut >= 4 && haut > meilleur) dit("carte", haut, top ? { nom: lit($(".cname", top)), serie: lit($(".cser", top)), neuve: !!$(".badge-new", top.parentElement), ...special(lit($(".ctab", top))) } : {});
        meilleur = haut;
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
