// ステップ5: 並列版。ファイルをバイトの範囲で N 個に分け、スレッドごとに自分のマップへ集計して最後に足す。
// thread::scope の中のスレッドは scope より長生きしないので、main の path を借りたまま渡せる。
use logsum::{Stat, parse_bytes, print_report};
use std::collections::{BTreeMap, HashMap};
use std::fs::File;
use std::io::{self, BufRead, BufReader, Seek, SeekFrom};

#[derive(Default)]
struct Part {
    total: u64,
    bad: u64,
    by_status: BTreeMap<u16, u64>,
    by_path: HashMap<Box<[u8]>, Stat>,
}

/// [start, end) で始まる行を集計する。start が行の途中なら、その行は前の範囲の担当
fn work(path: &str, start: u64, end: u64) -> io::Result<Part> {
    let mut f = File::open(path)?;
    let mut pos = start.saturating_sub(1);
    f.seek(SeekFrom::Start(pos))?;
    let mut reader = BufReader::with_capacity(1 << 20, f);
    let mut line = Vec::new();
    if start > 0 {
        // start-1 から最初の改行までを捨てる（start がちょうど行頭なら改行1文字だけ）
        pos += reader.read_until(b'\n', &mut line)? as u64;
        line.clear();
    }
    let mut part = Part::default();
    while pos < end {
        let n = reader.read_until(b'\n', &mut line)?;
        if n == 0 {
            break;
        }
        pos += n as u64;
        match parse_bytes(&line) {
            Ok((p, status, ms)) => {
                part.total += 1;
                *part.by_status.entry(status).or_default() += 1;
                let stat = match part.by_path.get_mut(p) {
                    Some(s) => s,
                    None => part.by_path.entry(p.into()).or_default(),
                };
                stat.count += 1;
                stat.latencies_ms.push(ms);
            }
            Err(_) => part.bad += 1,
        }
        line.clear();
    }
    Ok(part)
}

fn main() -> io::Result<()> {
    let path = std::env::args().nth(1).expect("使い方: par <ログのファイル> [スレッド数]");
    let n: u64 = std::env::args().nth(2).map_or(8, |s| s.parse().expect("スレッド数"));
    let size = File::open(&path)?.metadata()?.len();

    let parts: Vec<io::Result<Part>> = std::thread::scope(|s| {
        let handles: Vec<_> = (0..n)
            .map(|i| {
                let path = &path; // 借りるだけ。scope が終わるまで path は生きている
                s.spawn(move || work(path, size * i / n, size * (i + 1) / n))
            })
            .collect();
        handles.into_iter().map(|h| h.join().unwrap()).collect()
    });

    // 足し合わせは1つのスレッドで。マップを共有しないのでロックが要らない
    let mut all = Part::default();
    for part in parts {
        let part = part?;
        all.total += part.total;
        all.bad += part.bad;
        for (s, c) in part.by_status {
            *all.by_status.entry(s).or_default() += c;
        }
        for (p, st) in part.by_path {
            let e = all.by_path.entry(p).or_default();
            e.count += st.count;
            e.latencies_ms.extend(st.latencies_ms);
        }
    }
    if all.bad > 0 {
        eprintln!("飛ばした行: {}", all.bad);
    }
    let by_path = all
        .by_path
        .into_iter()
        .map(|(k, v)| (String::from_utf8_lossy(&k).into_owned(), v));
    print_report(&mut io::stdout(), all.total, &all.by_status, by_path)
}
