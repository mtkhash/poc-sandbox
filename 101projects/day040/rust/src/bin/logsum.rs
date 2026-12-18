// ステップ4: エラーを Result で返す CLI。壊れた行は飛ばして数え、--strict なら最初の1行で止める。
// 終了コード: 0=成功、1=ファイルを開けない・読めない、2=使い方の誤り、3=--strict で壊れた行
use logsum::{ParseError, Stat, parse_bytes, print_report};
use std::collections::{BTreeMap, HashMap};
use std::fs::File;
use std::io::{self, BufRead, BufReader};
use std::process::ExitCode;

#[derive(Debug)]
enum AppError {
    Usage,
    Open { path: String, source: io::Error },
    Read(io::Error),
    Write(io::Error),
    BadLine { line_no: u64, source: ParseError },
}

impl std::fmt::Display for AppError {
    fn fmt(&self, f: &mut std::fmt::Formatter) -> std::fmt::Result {
        match self {
            AppError::Usage => write!(f, "使い方: logsum [--strict] <ログのファイル>"),
            AppError::Open { path, source } => write!(f, "{path} を開けない: {source}"),
            AppError::Read(e) => write!(f, "読み込みに失敗: {e}"),
            AppError::Write(e) => write!(f, "書き出しに失敗: {e}"),
            AppError::BadLine { line_no, source } => write!(f, "{line_no} 行目: {source}"),
        }
    }
}

// これがあるので、io::Error を返す式に ? を付けると AppError::Read に変わって上へ返る
impl From<io::Error> for AppError {
    fn from(e: io::Error) -> Self {
        AppError::Read(e)
    }
}

impl AppError {
    fn exit_code(&self) -> u8 {
        match self {
            AppError::Open { .. } | AppError::Read(_) | AppError::Write(_) => 1,
            AppError::Usage => 2,
            AppError::BadLine { .. } => 3,
        }
    }
}

fn run() -> Result<(), AppError> {
    let mut strict = false;
    let mut file = None;
    for a in std::env::args().skip(1) {
        match a.as_str() {
            "--strict" => strict = true,
            _ if file.is_none() => file = Some(a),
            _ => return Err(AppError::Usage),
        }
    }
    let path = file.ok_or(AppError::Usage)?;
    let f = File::open(&path).map_err(|source| AppError::Open { path, source })?;
    let mut reader = BufReader::with_capacity(1 << 20, f);

    let mut total = 0u64;
    let mut bad = 0u64;
    let mut by_status: BTreeMap<u16, u64> = BTreeMap::new();
    let mut by_path: HashMap<Box<[u8]>, Stat> = HashMap::new();
    let mut line = Vec::new();
    let mut line_no = 0u64;

    while reader.read_until(b'\n', &mut line)? > 0 {
        line_no += 1;
        let (path, status, ms) = match parse_bytes(&line) {
            Ok(v) => v,
            Err(source) if strict => return Err(AppError::BadLine { line_no, source }),
            Err(e) => {
                bad += 1;
                if bad <= 3 {
                    eprintln!("飛ばした: {line_no} 行目: {e}");
                }
                line.clear();
                continue;
            }
        };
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
    if bad > 0 {
        eprintln!("飛ばした行: {bad} / {line_no}");
    }

    let by_path = by_path
        .into_iter()
        .map(|(k, v)| (String::from_utf8_lossy(&k).into_owned(), v));
    match print_report(&mut io::stdout().lock(), total, &by_status, by_path) {
        // `| head` のように読み手が先に閉じた時は、もう出す先がないだけなので成功で終える
        Err(e) if e.kind() == io::ErrorKind::BrokenPipe => Ok(()),
        r => r.map_err(AppError::Write),
    }
}

fn main() -> ExitCode {
    match run() {
        Ok(()) => ExitCode::SUCCESS,
        Err(e) => {
            eprintln!("logsum: {e}");
            ExitCode::from(e.exit_code())
        }
    }
}
