// ステップ3: ファイルを丸ごと読み、マップのキーまで全部 &str で借りる版。
// 借りる元（text）が main の最後まで生きているので、キーをコピーしなくてよい。
use logsum::{Stat, parse, print_report};
use std::collections::{BTreeMap, HashMap};
use std::{env, fs};

/// 'a = 借りている元の文字列の寿命。Agg は text より長く生きられない
#[derive(Default)]
struct Agg<'a> {
    total: u64,
    by_status: BTreeMap<u16, u64>,
    by_path: HashMap<&'a str, Stat>,
}

fn aggregate(text: &str) -> Agg<'_> {
    let mut agg = Agg::default();
    for line in text.lines() {
        let (path, status, ms) = parse(line).expect("形の違う行");
        agg.total += 1;
        *agg.by_status.entry(status).or_default() += 1;
        let stat = agg.by_path.entry(path).or_default();
        stat.count += 1;
        stat.latencies_ms.push(ms);
    }
    agg
}

fn main() {
    let path = env::args().nth(1).expect("使い方: whole <ログのファイル>");
    let text = fs::read_to_string(path).unwrap(); // 785MB を一度に
    let agg = aggregate(&text);
    print_report(
        &mut std::io::stdout(),
        agg.total,
        &agg.by_status,
        agg.by_path,
    )
    .unwrap();
    logsum::report_allocs();
}
