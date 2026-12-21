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

    // 2) recherche plus large, sur plusieurs formulations. YouTube Music écrit « A et B » là où LRCLIB a
    //    « A x B », « A, B » ou juste « A » : on compare donc artiste par artiste, et il en faut au moins un
    //    en commun (sinon on tomberait sur des reprises de même durée). Des paroles synchronisées ne
    //    servent que si leur durée colle au morceau (±3 s) ; sinon on garde le texte seul.
    let mut plain_only = false;
    if found.is_none() {
        let artists = split_artists(&t.artist);
        let main = artists.first().cloned().unwrap_or_default();
        let titles = search_titles(&t.title);
        let base = titles.last().cloned().unwrap_or_default();
        let mut queries: Vec<Vec<(&str, String)>> = vec![];
        for ti in &titles {
            queries.push(vec![("track_name", ti.clone()), ("artist_name", t.artist.clone())]);
            if main != t.artist {
                queries.push(vec![("track_name", ti.clone()), ("artist_name", main.clone())]);
            }
        }
        queries.push(vec![("q", format!("{} {}", base, main))]);
        queries.push(vec![("track_name", base.clone())]);
        let gap = |v: &Value| (v["duration"].as_f64().unwrap_or(0.0) - t.duration).abs();
        let same_artist = |v: &Value| {
            let theirs = v["artistName"].as_str().unwrap_or("").to_lowercase();
            artists.iter().any(|a| !a.is_empty() && theirs.contains(&a.to_lowercase()))
        };
        let synced_ok = |v: &Value| !v["syncedLyrics"].as_str().unwrap_or("").is_empty() && (t.duration <= 0.0 || gap(v) <= 3.0);
        let mut plain_pick: Option<Value> = None;
        let mut others: Vec<Value> = vec![]; // résultats d'un autre artiste (gardés pour le dernier recours)
        for qs in queries {
            let mut q = agent.get("https://lrclib.net/api/search");
            for (k, v) in &qs {
                q = q.query(k, v);
            }
            let list = match q.call().ok().and_then(|r| r.into_json::<Value>().ok()) {
                Some(Value::Array(l)) => l,
                _ => continue,
            };
            let mine: Vec<&Value> = list.iter().filter(|v| same_artist(*v) && has(*v)).collect();
            others.extend(list.iter().filter(|v| !same_artist(*v) && synced_ok(*v)).cloned());
            if let Some(v) = mine.iter().filter(|v| synced_ok(**v)).min_by_key(|v| (gap(**v) * 10.0) as i64) {
                found = Some((*v).clone());
                break;
            }
            if plain_pick.is_none() {
                plain_pick = mine.iter().min_by_key(|v| (gap(**v) * 10.0) as i64).map(|v| (*v).clone());
            }
        }
        // Dernier recours : artiste écrit dans une autre langue (« Houshou Marine » / « 宝鐘マリン »).
        // On accepte seulement le même titre, à 1 s près, et le même album ou une seule version possible.
        if found.is_none() && t.duration > 0.0 {
            let norm = |x: &str| x.to_lowercase().split_whitespace().collect::<Vec<_>>().join(" ");
            let close: Vec<&Value> = others
                .iter()
                .filter(|v| norm(v["trackName"].as_str().unwrap_or("")) == norm(&base) && gap(*v) <= 1.0)
                .collect();
            let same_album = close.iter().find(|v| !t.album.is_empty() && norm(v["albumName"].as_str().unwrap_or("")) == norm(&t.album));
            let mut artists_seen: Vec<String> = close.iter().map(|v| norm(v["artistName"].as_str().unwrap_or(""))).collect();
            artists_seen.sort();
            artists_seen.dedup();
            if let Some(v) = same_album {
                found = Some((*v).clone());
            } else if artists_seen.len() == 1 {
                found = close.first().map(|v| (*v).clone());
            }
        }
        if found.is_none() && plain_pick.is_some() {
            found = plain_pick;
            plain_only = true;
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

// « MAN WITH A MISSION et milet », « A & B », « A, B feat. C » → chaque artiste à part.
fn split_artists(artist: &str) -> Vec<String> {
    let mut parts = vec![artist.to_string()];
    for sep in [" et ", " & ", ", ", " x ", " × ", " feat. ", " feat ", " ft. "] {
        parts = parts
            .iter()
            .flat_map(|p| {
                let low = p.to_lowercase();
                if low.len() != p.len() {
                    return vec![p.clone()]; // casse non ASCII : on ne découpe pas (indices différents)
                }
                let mut out = vec![];
                let mut rest = p.as_str();
                let mut lr = low.as_str();
                while let Some(i) = lr.find(sep) {
                    out.push(rest[..i].to_string());
                    rest = &rest[i + sep.len()..];
                    lr = &lr[i + sep.len()..];
                }
                out.push(rest.to_string());
                out
            })
            .collect();
    }
    parts.into_iter().map(|p| p.trim().to_string()).filter(|p| p.chars().count() >= 2).collect()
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
