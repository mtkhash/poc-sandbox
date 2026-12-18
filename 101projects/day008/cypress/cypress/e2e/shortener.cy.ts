// Playwright版（day008/e2e/tests/shortener.spec.ts）と同じシナリオをCypressで書いたもの。
// Cypressのコマンド（cy.xxx）はその場で実行されず、キューに積まれて順番に実行される。
// そのため async/await は使わず、値が必要な時は .then() で受け取る

function uniqueUrl(base = 'https://example.com/') {
  return `${base}?e2e=${crypto.randomUUID()}`
}

// 作成して、そのURLを含む行を返す。cy.contains は見つかるまで自動で再試行する（既定4秒）
// Cypressには getByRole がない（Testing Libraryのプラグインで足せる）ので、CSSセレクターと文言で探す
const input = () => cy.get('input[aria-label="短縮するURL"]')

function shorten(url: string) {
  input().type(url)
  cy.contains('button', '短縮する').click()
  return cy.contains('li', url)
}

it('URLを短縮すると一覧に出る', () => {
  const url = uniqueUrl()
  cy.visit('/')
  shorten(url).should('contain.text', '0 クリック')
  input().should('have.value', '')
})

it('削除は確認ダイアログでOKした時だけ消える', () => {
  const url = uniqueUrl()
  cy.visit('/')
  shorten(url)

  // Cypressは window.confirm を既定で「OK」にする（Playwrightは既定で「キャンセル」）。
  // cy.on('window:confirm', ...) のリスナーは上書きされず積み重なり、どれか1つでもfalseを返すとキャンセルになる
  // （最初はリスナーを2回付けて書き、1回目の「キャンセル」が2回目にも効いて失敗した）。
  // スタブで「1回目はキャンセル、2回目はOK」と呼び出し回数ごとに戻り値を決め、呼ばれ方も記録する
  const confirm = cy.stub().as('confirm')
  confirm.onFirstCall().returns(false)
  confirm.onSecondCall().returns(true)
  cy.on('window:confirm', confirm)

  // 値はコマンドの実行時にしか分からないので、エイリアス（@short）に保存して後で取り出す。
  // エイリアスは既定では値ではなく「探し方」を保存し、取り出すたびに探し直す（Cypress 12以降）。
  // 削除後に取り出すと、もうない行を探しに行って失敗した。static で「その時の値」を保存する
  cy.contains('li', url).find('a').invoke('text').as('short', { type: 'static' })

  cy.contains('li', url).contains('button', '削除').click()
  cy.contains('li', url).should('exist')

  cy.contains('li', url).contains('button', '削除').click()
  cy.contains('li', url).should('not.exist')

  cy.get<string>('@short').then((short) => {
    cy.get('@confirm').should('have.been.calledTwice')
    cy.get('@confirm').should('have.been.calledWith', `${short} を削除しますか？`)
  })
})

it('短縮URLはリダイレクトされ、クリック数が増える', () => {
  // Cypressは1つのタブしか扱えない（target="_blank" の新しいタブを開けない）。
  // リンクを押す代わりに、短縮URLへHTTPリクエストを直接送ってリダイレクトを確かめる
  const url = uniqueUrl()
  cy.visit('/')
  shorten(url)
    .find('a')
    .invoke('attr', 'href')
    .then((short) => {
      cy.request({ url: short!, followRedirect: false }).then((res) => {
        expect(res.status).to.equal(302)
        expect(res.redirectedToUrl).to.equal(url)
      })
    })
  cy.contains('button', '更新').click()
  cy.contains('li', url).should('contain.text', '1 クリック')
})
