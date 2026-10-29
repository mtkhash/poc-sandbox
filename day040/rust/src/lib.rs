// 計測用の道具。`--features count` の時だけ、メモリの確保の回数を数える。
#[cfg(feature = "count")]
pub mod count {
    use std::alloc::{GlobalAlloc, Layout, System};
    use std::sync::atomic::{AtomicU64, Ordering::Relaxed};

    pub struct Counting;
    pub static ALLOCS: AtomicU64 = AtomicU64::new(0);

    unsafe impl GlobalAlloc for Counting {
        unsafe fn alloc(&self, l: Layout) -> *mut u8 {
            ALLOCS.fetch_add(1, Relaxed);
            unsafe { System.alloc(l) }
        }
        unsafe fn dealloc(&self, p: *mut u8, l: Layout) {
            unsafe { System.dealloc(p, l) }
        }
        unsafe fn realloc(&self, p: *mut u8, l: Layout, n: usize) -> *mut u8 {
            ALLOCS.fetch_add(1, Relaxed);
            unsafe { System.realloc(p, l, n) }
        }
    }

    pub fn report() {
        eprintln!("allocs {}", ALLOCS.load(Relaxed));
    }
}

#[cfg(feature = "count")]
#[global_allocator]
static GLOBAL: count::Counting = count::Counting;

/// 確保の回数を stderr に出す（`count` の機能がない時は何もしない）
pub fn report_allocs() {
    #[cfg(feature = "count")]
    count::report();
}

/// 1行から（パス, 状態コード, 応答時間 ms）を借りて取り出す。返す &str は line の中を指す。
/// 形が違う行は None（ステップ4で、どこが違うかを返すようにする）
pub fn parse(line: &str) -> Option<(&str, u16, u32)> {
    let mut parts = line.split('"');
    let _head = parts.next()?;
    let request = parts.next()?; // GET /path HTTP/1.1
    let mid = parts.next()?; //      200 19814
    let path = request.split(' ').nth(1)?;
    let status = mid.split_whitespace().next()?.parse().ok()?;
    let secs: f64 = line.rsplit(' ').next()?.trim_end().parse().ok()?;
    Some((path, status, (secs * 1000.0).round() as u32))
}

#[derive(Default)]
pub struct Stat {
    pub count: u64,
    pub latencies_ms: Vec<u32>,
}

fn percentile(sorted: &[u32], p: f64) -> u32 {
    let rank = (p * sorted.len() as f64).ceil() as usize;
    sorted[rank.max(1) - 1]
}

/// naive と同じ形で出す。K は String でも &str でもよい
pub fn print_report<K: AsRef<str> + Ord>(
    total: u64,
    by_status: &std::collections::BTreeMap<u16, u64>,
    by_path: impl IntoIterator<Item = (K, Stat)>,
) {
    println!("lines {total}");
    for (s, n) in by_status {
        println!("status {s} {n}");
    }
    let mut paths: Vec<_> = by_path.into_iter().collect();
    println!("paths {}", paths.len());
    paths.sort_by(|a, b| b.1.count.cmp(&a.1.count).then(a.0.cmp(&b.0)));
    for (p, mut st) in paths.into_iter().take(10) {
        st.latencies_ms.sort_unstable();
        let l = &st.latencies_ms;
        println!(
            "path {} {} p50={}ms p95={}ms p99={}ms",
            p.as_ref(),
            st.count,
            percentile(l, 0.50),
            percentile(l, 0.95),
            percentile(l, 0.99)
        );
    }
}
