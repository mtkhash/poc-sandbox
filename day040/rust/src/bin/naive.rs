// ステップ2: 素直に書いた版。行ごとに String を作り、マップのキーも毎回コピーする。
use std::collections::HashMap;
use std::env;
use std::fs::File;
use std::io::{BufRead, BufReader};

#[derive(Default)]
struct Stat {
    count: u64,
    latencies_ms: Vec<u32>,
}

fn main() {
    let path = env::args().nth(1).expect("使い方: naive <ログのファイル>");
    let reader = BufReader::new(File::open(path).unwrap());

    let mut total = 0u64;
    let mut by_status: HashMap<String, u64> = HashMap::new();
    let mut by_path: HashMap<String, Stat> = HashMap::new();

    for line in reader.lines() {
        let line = line.unwrap(); // 1行ごとに新しい String
        // 0: IP〜日時、1: "GET /path HTTP/1.1"、2: " 200 19814 "、…、6: " 0.021"
        let parts: Vec<String> = line.split('"').map(|s| s.to_string()).collect();
        let request: Vec<String> = parts[1].split(' ').map(|s| s.to_string()).collect();
        let status = parts[2].split_whitespace().next().unwrap().to_string();
        let secs: f64 = parts[6].trim().parse().unwrap();

        total += 1;
        *by_status.entry(status).or_default() += 1;
        let stat = by_path.entry(request[1].clone()).or_default();
        stat.count += 1;
        stat.latencies_ms.push((secs * 1000.0).round() as u32);
    }

    print_report(total, &by_status, &mut by_path);
    logsum::report_allocs();
}

fn percentile(sorted: &[u32], p: f64) -> u32 {
    // 最近接順位法: 小さい方から ceil(p*n) 番目
    let rank = (p * sorted.len() as f64).ceil() as usize;
    sorted[rank.max(1) - 1]
}

fn print_report(total: u64, by_status: &HashMap<String, u64>, by_path: &mut HashMap<String, Stat>) {
    println!("lines {total}");
    let mut statuses: Vec<_> = by_status.iter().collect();
    statuses.sort();
    for (s, n) in statuses {
        println!("status {s} {n}");
    }
    println!("paths {}", by_path.len());
    let mut paths: Vec<_> = by_path.iter_mut().collect();
    paths.sort_by(|a, b| b.1.count.cmp(&a.1.count).then(a.0.cmp(b.0)));
    for (p, st) in paths.into_iter().take(10) {
        st.latencies_ms.sort_unstable();
        let l = &st.latencies_ms;
        println!(
            "path {p} {} p50={}ms p95={}ms p99={}ms",
            st.count,
            percentile(l, 0.50),
            percentile(l, 0.95),
            percentile(l, 0.99)
        );
    }
}
