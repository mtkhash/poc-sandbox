// ステップ3: 借用で書き直した版。行のバッファを使い回し、断片は &str で借りる。
// マップのキーだけは次の行より長生きするので、初めて見たパスの時だけ String にコピーする。
use logsum::{Stat, parse, print_report};
use std::collections::{BTreeMap, HashMap};
use std::env;
use std::fs::File;
use std::io::{BufRead, BufReader};

fn main() {
    let path = env::args().nth(1).expect("使い方: borrow <ログのファイル>");
    let mut reader = BufReader::with_capacity(1 << 20, File::open(path).unwrap());

    let mut total = 0u64;
    let mut by_status: BTreeMap<u16, u64> = BTreeMap::new();
    let mut by_path: HashMap<String, Stat> = HashMap::new();
    let mut line = String::new(); // この1つを使い回す

    while reader.read_line(&mut line).unwrap() > 0 {
        let (path, status, ms) = parse(&line).expect("形の違う行");
        total += 1;
        *by_status.entry(status).or_default() += 1;
        // entry(path.to_string()) だと毎回コピーになるので、まず借りたまま探す
        let stat = match by_path.get_mut(path) {
            Some(s) => s,
            None => by_path.entry(path.to_string()).or_default(),
        };
        stat.count += 1;
        stat.latencies_ms.push(ms);
        line.clear();
    }

    print_report(&mut std::io::stdout(), total, &by_status, by_path).unwrap();
    logsum::report_allocs();
}
