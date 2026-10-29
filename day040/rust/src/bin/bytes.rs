// ステップ3: Go の borrow と同じ条件にした版。行を &[u8] のまま扱い（UTF-8 の確認をしない）、
// 区切りは SIMD の memchr クレートで探す。キーは初めて見た時だけ String にする。
use logsum::{Stat, print_report};
use memchr::{memchr, memrchr};
use std::collections::{BTreeMap, HashMap};
use std::env;
use std::fs::File;
use std::io::{BufRead, BufReader};

fn parse(line: &[u8]) -> Option<(&[u8], u16, u32)> {
    let q1 = memchr(b'"', line)?;
    let rest = &line[q1 + 1..];
    let q2 = memchr(b'"', rest)?;
    let req = &rest[..q2];
    let sp = memchr(b' ', req)?;
    let path = &req[sp + 1..];
    let path = &path[..memchr(b' ', path)?];
    let mid = rest[q2 + 1..].trim_ascii_start();
    let status = std::str::from_utf8(&mid[..memchr(b' ', mid)?]).ok()?.parse().ok()?;
    let last = line[memrchr(b' ', line)? + 1..].trim_ascii_end();
    let secs: f64 = std::str::from_utf8(last).ok()?.parse().ok()?;
    Some((path, status, (secs * 1000.0).round() as u32))
}

fn main() {
    let path = env::args().nth(1).expect("使い方: bytes <ログのファイル>");
    let mut reader = BufReader::with_capacity(1 << 20, File::open(path).unwrap());

    let mut total = 0u64;
    let mut by_status: BTreeMap<u16, u64> = BTreeMap::new();
    let mut by_path: HashMap<Box<[u8]>, Stat> = HashMap::new();
    let mut line = Vec::new();

    while reader.read_until(b'\n', &mut line).unwrap() > 0 {
        let (path, status, ms) = parse(&line).expect("形の違う行");
        total += 1;
        *by_status.entry(status).or_default() += 1;
        let stat = match by_path.get_mut(path) {
            Some(s) => s,
            None => by_path.entry(path.into()).or_default(),
        };
        stat.count += 1;
        stat.latencies_ms.push(ms);
        line.clear();
    }

    let by_path = by_path
        .into_iter()
        .map(|(k, v)| (String::from_utf8_lossy(&k).into_owned(), v));
    print_report(total, &by_status, by_path);
    logsum::report_allocs();
}
