// 文字を割る: 自前（span を並べるだけ）と GSAP の SplitText（day80 ステップ4）
import { gsap } from 'gsap';
import { SplitText } from 'gsap/SplitText';

const mode = document.documentElement.dataset.split;
const targets = [document.getElementById('title'), document.getElementById('sub')];
if (mode === 'naive') {
  for (const el of targets) {
    el.innerHTML = [...el.textContent].map((c, i) => `<span class="char" style="--i:${i}">${c}</span>`).join('');
  }
} else if (mode === 'gsap-sr') {
  // 直し方: 割った文字は全部隠し、読ませる用の文字を見えない形で1つ置く（段落でも効く）
  gsap.registerPlugin(SplitText);
  for (const el of targets) {
    const text = el.textContent;
    // aria: 'hidden' は el そのものを隠すので使わない。'none' で割り、割った文字だけを隠す
    const split = SplitText.create(el, { type: 'chars', aria: 'none' });
    for (const c of split.chars) c.setAttribute('aria-hidden', 'true');
    el.insertAdjacentHTML('beforeend', `<span class="sr-only">${text}</span>`);
    gsap.from(split.chars, { opacity: 0, y: '0.4em', duration: 0.8, stagger: 0.06 });
  }
} else if (mode === 'gsap') {
  gsap.registerPlugin(SplitText);
  for (const el of targets) {
    const split = SplitText.create(el, { type: 'chars' });
    gsap.from(split.chars, { opacity: 0, y: '0.4em', duration: 0.8, stagger: 0.06 });
  }
}
window.__ready = true;
