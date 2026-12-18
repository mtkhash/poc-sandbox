// 同じ関数をネイティブ（arm64）で測る。WASM との差を見るため
use imgwasm::{blur_in_place, gray_in_place};
use std::time::Instant;

fn main() {
    for (w, h) in [(1000, 750), (4000, 3000)] {
        let mut s: u32 = 41;
        let src: Vec<u8> = (0..w * h * 4)
            .map(|i| {
                s ^= s << 13;
                s ^= s >> 17;
                s ^= s << 5;
                if i % 4 == 3 { 255 } else { (s & 0xff) as u8 }
            })
            .collect();
        for (name, f) in [
            ("gray", Box::new(|p: &mut [u8]| gray_in_place(p)) as Box<dyn Fn(&mut [u8])>),
            ("blur10", Box::new(move |p: &mut [u8]| blur_in_place(p, w, h, 10))),
        ] {
            let mut times = vec![];
            for _ in 0..5 {
                let mut px = src.clone();
                let t = Instant::now();
                f(&mut px);
                times.push(t.elapsed().as_secs_f64() * 1000.0);
            }
            times.sort_by(|a, b| a.partial_cmp(b).unwrap());
            println!("native {w}x{h} {name} {:.1}ms", times[2]);
        }
    }
}
