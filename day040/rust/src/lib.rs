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
