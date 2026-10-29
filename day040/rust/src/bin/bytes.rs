// ステップ3: Go の borrow と同じ条件にした版。行を &[u8] のまま扱い（UTF-8 の確認をしない）、
// 区切りは SIMD の memchr クレートで探す（parse_bytes はステップ4で lib.rs へ移した）。キーは初めて見た時だけ String にする。
use logsum::{Stat, parse_bytes, print_report};
use std::collections::{BTreeMap, HashMap};
use std::env;
use std::fs::File;
use std::io::{BufRead, BufReader};

fn main() {
    let path = env::args().nth(1).expect("使い方: bytes <ログのファイル>");
    let mut reader = BufReader::with_capacity(1 << 20, File::open(path).unwrap());

    let mut total = 0u64;
    let mut by_status: BTreeMap<u16, u64> = BTreeMap::new();
    let mut by_path: HashMap<Box<[u8]>, Stat> = HashMap::new();
    let mut line = Vec::new();

    while reader.read_until(b'\n', &mut line).unwrap() > 0 {
        let (path, status, ms) = parse_bytes(&line).expect("形の違う行");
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
    print_report(&mut std::io::stdout(), total, &by_status, by_path).unwrap();
    logsum::report_allocs();
}
