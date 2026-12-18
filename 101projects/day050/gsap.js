// day50 ステップ3: css.html の5つの演出を ScrollTrigger で作る。範囲は CSS の animation-range に合わせ、
// scrub: true でスクロールに即時に追従させる。ease: 'none' は CSS の linear と同じ
gsap.registerPlugin(ScrollTrigger);

const mm = gsap.matchMedia();
mm.add('(prefers-reduced-motion: no-preference)', () => {
  const scrub = true;

  // 読んだ量のバー（CSS の scroll(root)）: ページの先頭から終わりまで
  gsap.to('.progress', { scaleX: 1, ease: 'none', scrollTrigger: { start: 0, end: 'max', scrub } });

  // ヒーロー（exit 0%〜100%）: ヒーローの上端が画面の上端に来てから、下端が画面の上端を過ぎるまで
  gsap.to('.hero h1, .hero p', { opacity: 0, y: '-30vh', ease: 'none',
    scrollTrigger: { trigger: '.hero', start: 'top top', end: 'bottom top', scrub } });

  // 理念の各行とカード（entry 0%〜100%）: 要素の上端が画面の下端に来てから、下端が画面の下端に来るまで
  for (const el of document.querySelectorAll('.story p, .teas li')) {
    gsap.from(el, { opacity: 0, y: 40, ease: 'none',
      scrollTrigger: { trigger: el, start: 'top bottom', end: 'bottom bottom', scrub } });
  }

  // 産地（cover 0%〜100%）: 画面の下端に入ってから、上端から出きるまで
  const cover = { trigger: '.layers', start: 'top bottom', end: 'bottom top', scrub };
  gsap.fromTo('.layers .far', { yPercent: -30 }, { yPercent: 30, ease: 'none', scrollTrigger: cover });
  gsap.fromTo('.layers .mid', { yPercent: -12 }, { yPercent: 12, ease: 'none', scrollTrigger: cover });
});
