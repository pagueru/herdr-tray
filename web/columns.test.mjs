// Testes do modelo de colunas (web/columns.js), rodados em node.
//
// Por que não em Go: a lógica de coluna é JavaScript que roda dentro do
// WebView2, e testá-la pelo Go exigiria abrir janela — o que só se verifica na
// tela e atrapalha quem está usando a máquina. `columns.js` não toca DOM
// nenhum (só `window` e `localStorage`), então um stub de 10 linhas basta.
//
// Rodar: node web/columns.test.mjs

import { readFileSync } from 'node:fs';
import { strict as assert } from 'node:assert';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const here = dirname(fileURLToPath(import.meta.url));
const source = readFileSync(join(here, 'columns.js'), 'utf8');

/** Carrega columns.js num ambiente limpo e devolve o window.__DSK_COLS dele. */
function load(stored = null) {
  const store = new Map();
  if (stored) store.set('herdr_dsk_cols', JSON.stringify(stored));
  const localStorage = {
    getItem: (k) => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => store.set(k, String(v)),
    removeItem: (k) => store.delete(k),
  };
  const window = {};
  // eslint-disable-next-line no-new-func
  new Function('window', 'localStorage', source)(window, localStorage);
  return { cols: window.__DSK_COLS, store };
}

const tests = [];
const test = (name, fn) => tests.push([name, fn]);

test('template default tem uma faixa por coluna visivel, com a elastica em 1fr', () => {
  const { cols } = load();
  const parts = cols.template().split(' ');
  const visiveis = cols.active();
  // `minmax(0, 1fr)` tem um espaço dentro, então conto por coluna, não por token.
  assert.equal(cols.template().match(/px/g).length, visiveis.length - 1);
  assert.ok(cols.template().includes('minmax(0, 1fr)'), 'coluna de título deve ser elástica');
  assert.ok(parts.length > 0);
});

test('colunas extras vem desligadas e nao entram no template', () => {
  const { cols } = load();
  const chaves = cols.active().map((d) => d.key);
  assert.ok(!chaves.includes('project'), 'projeto deveria começar oculto');
  assert.ok(!chaves.includes('cwd'));
  assert.ok(!chaves.includes('host'));
  assert.ok(chaves.includes('title'), 'título é visível por default');
});

test('setVisible liga coluna extra e ela aparece no fim da ordem', () => {
  const { cols } = load();
  const antes = cols.active().length;
  cols.setVisible('project', true);
  const depois = cols.active().map((d) => d.key);
  assert.equal(depois.length, antes + 1);
  assert.ok(depois.includes('project'));
});

test('setVisible nao desliga coluna estrutural', () => {
  const { cols } = load();
  cols.setVisible('dot', false);
  cols.setVisible('chev', false);
  const chaves = cols.active().map((d) => d.key);
  assert.ok(chaves.includes('dot'), 'o dot é afordância da linha, não informação');
  assert.ok(chaves.includes('chev'));
});

test('setWidth muda a largura e respeita o minimo de 24px', () => {
  const { cols } = load();
  cols.setWidth('pane', 200);
  assert.ok(cols.template().includes('200px'));
  cols.setWidth('pane', 2);
  assert.ok(cols.template().includes('24px'), 'largura abaixo do mínimo deve virar 24px');
});

test('setWidth ignora a coluna elastica', () => {
  const { cols } = load();
  cols.setWidth('title', 300);
  assert.ok(cols.template().includes('minmax(0, 1fr)'), 'título deve seguir elástico');
  assert.ok(!cols.template().includes('300px'));
});

test('preferencias persistem no localStorage e voltam na proxima carga', () => {
  const { cols, store } = load();
  cols.setWidth('agent', 123);
  cols.setVisible('host', true);
  const salvo = JSON.parse(store.get('herdr_dsk_cols'));
  assert.equal(salvo.agent.width, 123);
  assert.equal(salvo.host.visible, true);

  const { cols: recarregado } = load(salvo);
  assert.ok(recarregado.template().includes('123px'));
  assert.ok(recarregado.active().map((d) => d.key).includes('host'));
});

test('ordem salva vale, e chave desconhecida no storage e ignorada', () => {
  const { cols } = load({ __order: ['title', 'pane', 'coluna-que-nao-existe'] });
  const chaves = cols.ordered().map((d) => d.key);
  assert.equal(chaves[0], 'title');
  assert.equal(chaves[1], 'pane');
  assert.ok(!chaves.includes('coluna-que-nao-existe'), 'o modelo do binário manda, não o localStorage');
  // Nenhuma coluna se perde ao reordenar.
  assert.equal(new Set(chaves).size, chaves.length);
  assert.equal(chaves.length, cols.DEFS.length);
});

test('reset devolve larguras e visibilidade do default', () => {
  const { cols } = load();
  const original = cols.template();
  cols.setWidth('pane', 199);
  cols.setVisible('cwd', true);
  assert.notEqual(cols.template(), original);
  cols.reset();
  assert.equal(cols.template(), original);
});

test('storage corrompido nao derruba o modelo', () => {
  const store = new Map([['herdr_dsk_cols', '{isso nao e json']]);
  const localStorage = {
    getItem: (k) => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => store.set(k, String(v)),
    removeItem: (k) => store.delete(k),
  };
  const window = {};
  new Function('window', 'localStorage', source)(window, localStorage);
  assert.ok(window.__DSK_COLS.template().includes('minmax(0, 1fr)'));
});

test('helpers de tempo: since e compacto e de largura estavel', () => {
  const { cols } = load();
  const { since } = cols.helpers;
  const agora = Date.now();
  assert.equal(since(0), '');
  assert.equal(since((agora - 5000) / 1000), 'agora');
  assert.equal(since((agora - 12 * 60000) / 1000), '12m');
  assert.equal(since((agora - (3 * 3600000 + 5 * 60000)) / 1000), '3h05');
  assert.equal(since((agora - 50 * 3600000) / 1000), '2d');
  // Milissegundos também: o relay manda nos dois formatos.
  assert.equal(since(agora - 12 * 60000), '12m');
});

let falhas = 0;
for (const [name, fn] of tests) {
  try {
    fn();
    console.log(`  PASS  ${name}`);
  } catch (err) {
    falhas += 1;
    console.log(`  FAIL  ${name}`);
    console.log(`        ${err.message}`);
  }
}
console.log(`\n${tests.length - falhas}/${tests.length} passaram`);
process.exit(falhas ? 1 : 0);
