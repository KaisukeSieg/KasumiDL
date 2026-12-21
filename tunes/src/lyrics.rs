// Paroles synchronisées depuis LRCLIB (gratuit, sans compte).

use crate::state::{LyricLine, Lyrics, Track};
use serde_json::Value;
use std::time::Duration;

const UA: &str = "KasumiTunes/1.0 (https://github.com/KaisukeSieg/KasumiDL)";

pub fn fetch(t: &Track) -> Lyrics {
    let mut out = Lyrics { key: t.id.clone(), status: "none".into(), ..Default::default() };
    if t.title.is_empty() {
        return out;
    }
    let agent = ureq::AgentBuilder::new().timeout(Duration::from_secs(12)).user_agent(UA).build();
    let has = |v: &Value| {
        !v["syncedLyrics"].as_str().unwrap_or("").is_empty() || !v["plainLyrics"].as_str().unwrap_or("").is_empty()
    };

    // 1) correspondance exacte (titre, artiste, album, durée)
    let mut req = agent.get("https://lrclib.net/api/get").query("track_name", &t.title).query("artist_name", &t.artist);
    if !t.album.is_empty() {
        req = req.query("album_name", &t.album);
    }
    let dur = t.duration.round() as i64;
    if dur > 0 {
        req = req.query("duration", &dur.to_string());
    }
    let mut found: Option<Value> = req.call().ok().and_then(|r| r.into_json::<Value>().ok()).filter(|v: &Value| has(v));

    // 2) recherche plus large. Des paroles synchronisées ne servent que si leur durée colle au morceau
    //    (±3 s) : une version live, remix ou longue a d'autres temps, et la synchro serait décalée.
    //    Sinon on garde le texte seul, sans synchro, plutôt qu'un défilement faux.
    let mut plain_only = false;
    if found.is_none() {
        for title in search_titles(&t.title) {
            let q = agent.get("https://lrclib.net/api/search").query("track_name", &title).query("artist_name", &t.artist);
            let list = match q.call().ok().and_then(|r| r.into_json::<Value>().ok()) {
                Some(Value::Array(l)) => l,
                _ => continue,
            };
            let gap = |v: &Value| (v["duration"].as_f64().unwrap_or(0.0) - t.duration).abs();
            let synced_ok = |v: &Value| !v["syncedLyrics"].as_str().unwrap_or("").is_empty() && (t.duration <= 0.0 || gap(v) <= 3.0);
            if let Some(v) = list.iter().filter(|v| synced_ok(*v)).min_by_key(|v| (gap(*v) * 10.0) as i64) {
                found = Some(v.clone());
                break;
            }
            if found.is_none() {
                if let Some(v) = list.iter().filter(|v| has(*v)).min_by_key(|v| (gap(*v) * 10.0) as i64) {
                    found = Some(v.clone());
                    plain_only = true;
                }
            }
        }
    }

    if let Some(v) = found {
        let synced = if plain_only { vec![] } else { parse_lrc(v["syncedLyrics"].as_str().unwrap_or("")) };
        out.plain = v["plainLyrics"].as_str().unwrap_or("").to_string();
        if out.plain.is_empty() {
            // texte seul tiré des paroles synchronisées (sans les [mm:ss])
            out.plain = parse_lrc(v["syncedLyrics"].as_str().unwrap_or("")).into_iter().map(|l| l.text).collect::<Vec<_>>().join("\n");
        }
        if !synced.is_empty() {
            out.synced = synced;
            out.status = "ok".into();
        } else if !out.plain.is_empty() {
            out.status = "plain".into();
        }
    }
    out
}

// Titre tel quel, puis sans les mentions de version (« (Live) », « - Live at… », « [Remastered] »…),
// pour retrouver au moins le texte quand la version live n'existe pas sur LRCLIB.
fn search_titles(title: &str) -> Vec<String> {
    let mut out = vec![title.to_string()];
    let mut base = title.to_string();
    for (open, close) in [('(', ')'), ('[', ']')] {
        while let (Some(a), Some(b)) = (base.find(open), base.rfind(close)) {
            if b <= a {
                break;
            }
            base.replace_range(a..=b, "");
        }
    }
    if let Some(i) = base.find(" - ") {
        base.truncate(i);
    }
    let base = base.split_whitespace().collect::<Vec<_>>().join(" ");
    if !base.is_empty() && base != title {
        out.push(base);
    }
    out
}

fn parse_time(tag: &str) -> Option<f64> {
    let (m, s) = tag.split_once(':')?;
    let m: f64 = m.trim().parse().ok()?;
    let s: f64 = s.trim().parse().ok()?;
    Some(m * 60.0 + s)
}

fn parse_lrc(s: &str) -> Vec<LyricLine> {
    let mut out = Vec::new();
    for line in s.lines() {
        let mut rest = line.trim();
        let mut times = Vec::new();
        while rest.starts_with('[') {
            match rest.find(']') {
                Some(end) => {
                    if let Some(t) = parse_time(&rest[1..end]) {
                        times.push(t);
                    }
                    rest = &rest[end + 1..];
                }
                None => break,
            }
        }
        let text = rest.trim().to_string();
        for t in times {
            out.push(LyricLine { t, text: text.clone() });
        }
    }
    out.sort_by(|a, b| a.t.partial_cmp(&b.t).unwrap_or(std::cmp::Ordering::Equal));
    out
}
