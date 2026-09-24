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

/** Carrega columns.js num ambiente limpo e devolve o window.__DSK_COLS dele.
 *
 * `store` permite reaproveitar o mesmo localStorage entre duas cargas -- e o
 * que simula fechar e reabrir a janela sem perder o que ficou persistido.
 */
function load(stored = null, store = null) {
  const ls = store || new Map();
  if (stored) ls.set('herdr_dsk_cols', JSON.stringify(stored));
  const localStorage = {
    getItem: (k) => (ls.has(k) ? ls.get(k) : null),
    setItem: (k, v) => ls.set(k, String(v)),
    removeItem: (k) => ls.delete(k),
  };
  const window = {};
  // eslint-disable-next-line no-new-func
  new Function('window', 'localStorage', source)(window, localStorage);
  return { cols: window.__DSK_COLS, store: ls };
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

// ---- Cronometro: o `done` sobrevive ao `idle` ------------------------------
//
// O relay carimba `active_at` em qualquer mudanca de status, entao abrir a
// sessao (`done -> idle`) reiniciava o Tempo. O modelo guarda a ancora do
// `done` e devolve ela enquanto o status for `idle`.
// Ancoras em tempo real (3h atras), nao num instante fixo: o carry tem guarda
// de idade, e uma constante de outro ano seria podada com razao.
const T0 = Date.now() - 3 * 3600 * 1000;
const MIN = 60_000;

const ag = (status, ts, id = 'w1:p1', host = 'local') => ({
  pane_id: id,
  host,
  status,
  last_active_at: ts,
});

test('done -> idle mantem o cronometro do done', () => {
  const { cols } = load();
  cols.track([ag('done', T0)]);
  assert.equal(cols.helpers.anchoredTs(ag('done', T0)), T0);
  const idle = ag('idle', T0 + 5 * MIN);
  cols.track([idle]);
  assert.equal(cols.helpers.anchoredTs(idle), T0, 'idle nao pode reancorar');
  // Snapshot repetido sem novidade: a ancora tem de sobreviver a repeticao.
  cols.track([idle]);
  assert.equal(cols.helpers.anchoredTs(idle), T0);
});

test('working reancora: o cronometro volta a contar do zero', () => {
  const { cols } = load();
  cols.track([ag('done', T0)]);
  cols.track([ag('idle', T0 + MIN)]);
  const working = ag('working', T0 + 10 * MIN);
  cols.track([working]);
  assert.equal(cols.helpers.anchoredTs(working), T0 + 10 * MIN);
});

test('idle -> done ancoram num done novo', () => {
  const { cols } = load();
  cols.track([ag('done', T0)]);
  cols.track([ag('idle', T0 + MIN)]);
  const done2 = ag('done', T0 + 30 * MIN);
  cols.track([done2]);
  assert.equal(cols.helpers.anchoredTs(done2), T0 + 30 * MIN);
});

test('blocked nao carrega: e transicao de verdade', () => {
  const { cols } = load();
  cols.track([ag('done', T0)]);
  const blocked = ag('blocked', T0 + 2 * MIN);
  cols.track([blocked]);
  assert.equal(cols.helpers.anchoredTs(blocked), T0 + 2 * MIN);
});

test('carry sobrevive a fechar e reabrir a janela', () => {
  const store = new Map();
  const a = load(null, store);
  a.cols.track([ag('done', T0)]);
  a.cols.track([ag('idle', T0 + 5 * MIN)]);
  assert.ok(store.get('herdr_dsk_carry'), 'carry deve ter sido persistido');
  // Instancia nova sobre o mesmo storage: e o que acontece ao reabrir.
  const b = load(null, store);
  const idle = ag('idle', T0 + 90 * MIN);
  b.cols.track([idle]);
  assert.equal(b.cols.helpers.anchoredTs(idle), T0);
});

test('snapshot vazio nao apaga o carry persistido (boot da janela)', () => {
  const store = new Map();
  const a = load(null, store);
  a.cols.track([ag('done', T0)]);
  const b = load(null, store);
  b.cols.track([]); // render antes do primeiro snapshot
  const idle = ag('idle', T0 + MIN);
  b.cols.track([idle]);
  assert.equal(b.cols.helpers.anchoredTs(idle), T0);
});

test('pane fora do snapshot e podado', () => {
  const store = new Map();
  const { cols } = load(null, store);
  cols.track([ag('done', T0, 'p1'), ag('done', T0, 'p2')]);
  cols.track([ag('idle', T0 + MIN, 'p2')]);
  const chaves = Object.keys(JSON.parse(store.get('herdr_dsk_carry')));
  assert.ok(!chaves.some((k) => k.endsWith('|p1')), 'pane ausente do snapshot nao pode ficar no storage');
  assert.ok(chaves.some((k) => k.endsWith('|p2')));
});

test('a mesma sigla de pane em dois hosts nao compartilha ancora', () => {
  const { cols } = load();
  cols.track([ag('done', T0, 'w1:p1', 'local'), ag('done', T0 + MIN, 'w1:p1', 'remoto')]);
  const local = ag('idle', T0 + 5 * MIN, 'w1:p1', 'local');
  cols.track([local, ag('idle', T0 + 5 * MIN, 'w1:p1', 'remoto')]);
  assert.equal(cols.helpers.anchoredTs(local), T0, 'host local mantem a ancora dele');
  const remoto = ag('idle', T0 + 5 * MIN, 'w1:p1', 'remoto');
  assert.equal(cols.helpers.anchoredTs(remoto), T0 + MIN, 'remoto mantem a ancora dele');
});

test('ancora velha demais nao carrega (id de pane reusado)', () => {
  const velho = T0 - 72 * 3600 * 1000;
  const store = new Map([['herdr_dsk_carry', JSON.stringify({ 'w1:p1': { s: 'done', t: velho } })]]);
  const { cols } = load(null, store);
  const idle = ag('idle', T0);
  cols.track([idle]);
  assert.equal(cols.helpers.anchoredTs(idle), T0);
});

test('carry corrompido no storage nao derruba o modelo', () => {
  const store = new Map([['herdr_dsk_carry', '{isso nao e json']]);
  const { cols } = load(null, store);
  const idle = ag('idle', T0);
  cols.track([idle]);
  assert.equal(cols.helpers.anchoredTs(idle), T0);
  assert.ok(store.get('herdr_dsk_carry').startsWith('{'));
});

test('colunas Hora e Tempo usam o instante do done', () => {
  const { cols } = load();
  cols.track([ag('done', T0)]);
  const idle = ag('idle', T0 + 12 * MIN);
  cols.track([idle]);
  const cell = (key) => cols.DEFS.find((d) => d.key === key).cell(idle, { color: 'var(--muted)' });
  assert.ok(cell('since').includes(cols.helpers.since(T0)), 'Tempo deve contar do done');
  assert.ok(cell('since').includes(`data-since="${T0}"`), 'o ticker le o data-since da celula');
  assert.ok(cell('time').includes(cols.helpers.hhmm(T0)), 'Hora deve ser a do done');
});

test('coluna Cache: visivel por default, vazia sem token, valor do pane local', () => {
  const { cols } = load();
  const def = cols.DEFS.find((d) => d.key === 'cache');
  assert.ok(def, 'coluna cache existe');
  assert.ok(cols.active().includes(def), 'cache visivel por default');
  const local = ag('idle', T0, 'w4:p5C');
  const ctx = { color: 'var(--muted)' };
  assert.ok(!/CH/.test(def.cell(local, ctx)), 'sem token a celula fica vazia');
  cols.setTokens({ 'w4:p5C': { cache: 'CH87.3% 14:32', smart_rename_display: 'x' } });
  assert.ok(def.cell(local, ctx).includes('CH87.3% 14:32'), 'valor do token aparece');
  assert.ok(!def.cell(local, ctx).includes('c-dim'), 'quente nao e dim');
});

test('coluna Cache: frio vira dim, host remoto nao usa token local, valor escapado', () => {
  const { cols } = load();
  const def = cols.DEFS.find((d) => d.key === 'cache');
  const ctx = { color: 'var(--muted)' };
  cols.setTokens({ 'w4:p5C': { cache: 'CH50.0% frio' }, 'w4:p6A': { cache: '<b>' } });
  assert.ok(def.cell(ag('idle', T0, 'w4:p5C'), ctx).includes('c-dim'), 'frio e dim');
  assert.ok(!/CH/.test(def.cell(ag('idle', T0, 'w4:p5C', 'hermes'), ctx)), 'pane remoto com mesma sigla fica vazio');
  assert.ok(def.cell(ag('idle', T0, 'w4:p6A'), ctx).includes('&lt;b&gt;'), 'valor e escapado');
  cols.setTokens(null);
  assert.ok(!/CH/.test(def.cell(ag('idle', T0, 'w4:p5C'), ctx)), 'setTokens invalido limpa');
});

test('coluna Cache: classe pela faixa do glifo, pi sem faixa', () => {
  const { cols } = load();
  const def = cols.DEFS.find((d) => d.key === 'cache');
  const ctx = { color: 'var(--muted)' };
  const casos = {
    'w1:p1': ['● CH98.0% 14:32', 'c-hot'],
    'w1:p2': ['◑ CH98.0% 14:32', 'c-warn'],
    'w1:p3': ['◔ CH98.0% 14:32', 'c-crit'],
    'w1:p4': ['○ CH98.0% frio', 'c-dim'],
    'w1:p5': ['CH50.0% frio', 'c-dim'],
  };
  const map = {};
  for (const [id, [v]] of Object.entries(casos)) map[id] = { cache: v };
  map['w1:p6'] = { cache: 'CH66.0%' };
  cols.setTokens(map);
  for (const [id, [, cls]] of Object.entries(casos)) {
    assert.ok(def.cell(ag('idle', T0, id), ctx).includes(cls), `${id} deveria ter ${cls}`);
  }
  assert.ok(!/c-(hot|warn|crit|dim)/.test(def.cell(ag('idle', T0, 'w1:p6'), ctx)), 'pi sem faixa');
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
