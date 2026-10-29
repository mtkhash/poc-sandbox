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

/// naive と同じ形で出す。K は String でも &str でもよい。
/// 書けない時（`| head` が先に閉じた時など）は panic せず Err を返す（ステップ4）
pub fn print_report<K: AsRef<str> + Ord>(
    out: &mut impl std::io::Write,
    total: u64,
    by_status: &std::collections::BTreeMap<u16, u64>,
    by_path: impl IntoIterator<Item = (K, Stat)>,
) -> std::io::Result<()> {
    writeln!(out, "lines {total}")?;
    for (s, n) in by_status {
        writeln!(out, "status {s} {n}")?;
    }
    let mut paths: Vec<_> = by_path.into_iter().collect();
    writeln!(out, "paths {}", paths.len())?;
    paths.sort_by(|a, b| b.1.count.cmp(&a.1.count).then(a.0.cmp(&b.0)));
    for (p, mut st) in paths.into_iter().take(10) {
        st.latencies_ms.sort_unstable();
        let l = &st.latencies_ms;
        writeln!(
            out,
            "path {} {} p50={}ms p95={}ms p99={}ms",
            p.as_ref(),
            st.count,
            percentile(l, 0.50),
            percentile(l, 0.95),
            percentile(l, 0.99)
        )?;
    }
    Ok(())
}

/// 行の形がどう違ったか（ステップ4）
#[derive(Debug, PartialEq)]
pub enum ParseError {
    NoRequest,          // "GET /path HTTP/1.1" の両側の " がない
    NoPath,             // リクエストに空白で区切ったパスがない
    BadStatus(String),  // 状態コードが数でない
    BadLatency(String), // 末尾の応答時間が数でない
}

impl std::fmt::Display for ParseError {
    fn fmt(&self, f: &mut std::fmt::Formatter) -> std::fmt::Result {
        match self {
            ParseError::NoRequest => write!(f, "リクエストを囲む \" がない"),
            ParseError::NoPath => write!(f, "リクエストにパスがない"),
            ParseError::BadStatus(s) => write!(f, "状態コードが数でない: {s:?}"),
            ParseError::BadLatency(s) => write!(f, "応答時間が数でない: {s:?}"),
        }
    }
}

impl std::error::Error for ParseError {}

/// 1行（バイト列）から（パス, 状態コード, 応答時間 ms）を借りて取り出す（ステップ3の bytes.rs から移した）
pub fn parse_bytes(line: &[u8]) -> Result<(&[u8], u16, u32), ParseError> {
    use memchr::{memchr, memrchr};
    let lossy = |b: &[u8]| String::from_utf8_lossy(b).into_owned();

    let q1 = memchr(b'"', line).ok_or(ParseError::NoRequest)?;
    let rest = &line[q1 + 1..];
    let q2 = memchr(b'"', rest).ok_or(ParseError::NoRequest)?;
    let req = &rest[..q2];
    let sp = memchr(b' ', req).ok_or(ParseError::NoPath)?;
    let path = &req[sp + 1..];
    let path = &path[..memchr(b' ', path).ok_or(ParseError::NoPath)?];

    let mid = rest[q2 + 1..].trim_ascii_start();
    let status_b = &mid[..memchr(b' ', mid).unwrap_or(mid.len())];
    let status = std::str::from_utf8(status_b)
        .ok()
        .and_then(|s| s.parse().ok())
        .ok_or_else(|| ParseError::BadStatus(lossy(status_b)))?;

    let last = line[memrchr(b' ', line).map_or(0, |i| i + 1)..].trim_ascii_end();
    let secs: f64 = std::str::from_utf8(last)
        .ok()
        .and_then(|s| s.parse().ok())
        .ok_or_else(|| ParseError::BadLatency(lossy(last)))?;
    Ok((path, status, (secs * 1000.0).round() as u32))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn ok() {
        let l =
            br#"1.2.3.4 - - [29/Oct/2026:00:00:00 +0900] "GET /a HTTP/1.1" 200 5 "-" "curl" 0.021"#;
        assert_eq!(parse_bytes(l), Ok((&b"/a"[..], 200, 21)));
    }

    #[test]
    fn broken() {
        assert_eq!(
            parse_bytes(b"1.2.3.4 - - [x] \"GET /api/tim"),
            Err(ParseError::NoRequest)
        );
        let l = br#"x "GET /a HTTP/1.1" OK 5 "-" "curl" 0.1"#;
        assert_eq!(parse_bytes(l), Err(ParseError::BadStatus("OK".into())));
        let l = br#"x "GET /a HTTP/1.1" 200 5 "-" "curl" -"#;
        assert_eq!(parse_bytes(l), Err(ParseError::BadLatency("-".into())));
    }
}
