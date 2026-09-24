// Modelo de colunas da janela de sessoes.
//
// As colunas sao DADOS, nao markup: cada descritor carrega largura, rotulo e
// como renderizar a celula, e o `grid-template-columns` sai da mesma lista.
// Antes disso, mexer numa largura exigia editar o CSS e o template do
// agentCard em sincronia, e "ocultar" ou "adicionar" coluna nao existia.
//
// Este arquivo e injetado pelo Go antes do desktop.js (ver override.go) e
// expoe `window.__DSK_COLS`.
(() => {
  const KEY = 'herdr_dsk_cols';

  const esc = (s) => String(s ?? '').replace(/[&<>"]/g, (c) => (
    { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]
  ));

  const millis = (ts) => (ts > 1e12 ? ts : ts * 1000);

  const hhmm = (ts) => {
    if (!ts) return '';
    const d = new Date(millis(ts));
    return isNaN(d) ? '' : d.toTimeString().slice(0, 5);
  };

  // Quanto tempo a sessao esta NESTE status. Formato compacto e de largura
  // estavel, porque a coluna e estreita e o valor muda a cada tique.
  const since = (ts) => {
    if (!ts) return '';
    const secs = Math.floor((Date.now() - millis(ts)) / 1000);
    if (!isFinite(secs) || secs < 0) return '';
    if (secs < 60) return 'agora';
    const mins = Math.floor(secs / 60);
    if (mins < 60) return `${mins}m`;
    const hours = Math.floor(mins / 60);
    if (hours < 24) return `${hours}h${String(mins % 60).padStart(2, '0')}`;
    return `${Math.floor(hours / 24)}d`;
  };

  // ---- Cronometro: o `done` sobrevive ao `idle` -----------------------------
  //
  // `done -> idle` NAO e o agente voltando a trabalhar: e o operador finalmente
  // olhando. O Herdr so marca a tab como vista quando ela e focada, e so entao
  // rebaixa `done` para `idle`; o relay, porem, carimba `active_at` em QUALQUER
  // mudanca de status (`activity_note_statuses` em `herdr_relay.py`), entao a
  // coluna Tempo reiniciava no instante exato em que a sessao era aberta --
  // justamente quando o numero importa.
  //
  // Aqui fica so o que o relay nao guarda: por pane, o status que ancorou o
  // cronometro e o instante daquela ancoragem. Enquanto a ancora vier de um
  // `done` e o status atual for `idle`, a ancora continua valendo; QUALQUER
  // outra transicao (working, blocked, um `done` novo) e movimento de verdade e
  // reancora. O registro NAO muda de status ao carregar, senao a proxima
  // renderizacao veria `idle -> idle` e perderia a ancora.
  //
  // Persistido porque a janela e fechada e reaberta ao longo do dia: em memoria
  // o carry valeria so enquanto ela ficasse aberta, e o caso "fechei durante o
  // `done` e voltei depois" mostraria o valor cru do relay.
  const CARRY_KEY = 'herdr_dsk_carry';
  const CARRY_MAX_AGE_MS = 48 * 3600 * 1000;

  // Mesma chave do relay: (host, pane_id), e pelo mesmo motivo -- cada Herdr
  // numera os proprios panes, entao pane id sozinho nao e unico quando o relay
  // polla mais de um host (o campo `host` ja vem no snapshot e tem coluna
  // propria).
  const keyOf = (a) => `${(a && a.host) || ''}|${(a && a.pane_id) || ''}`;

  const loadCarry = () => {
    const out = new Map();
    let raw = null;
    try {
      raw = JSON.parse(localStorage.getItem(CARRY_KEY) || '{}');
    } catch (e) {
      return out; // storage corrompido nao pode derrubar o cronometro
    }
    if (!raw || typeof raw !== 'object') return out;
    const now = Date.now();
    for (const [id, v] of Object.entries(raw)) {
      const ts = Number(v && v.t);
      // Id de pane e renumerado pelo Herdr e reusado depois de um restart: sem
      // idade maxima, um pane novo herdaria a ancora de um pane morto.
      if (!id || !isFinite(ts) || now - ts > CARRY_MAX_AGE_MS) continue;
      out.set(id, { status: String((v && v.s) || ''), ts });
    }
    return out;
  };

  const carry = loadCarry();
  let carrySaved = null;

  const persistCarry = () => {
    const payload = {};
    for (const [id, v] of carry) payload[id] = { s: v.status, t: v.ts };
    const json = JSON.stringify(payload);
    if (json === carrySaved) return; // render roda a cada snapshot; disco, nao
    carrySaved = json;
    try {
      localStorage.setItem(CARRY_KEY, json);
    } catch (e) {
      // sem persistencia o carry continua valendo nesta janela
    }
  };

  // Ancoragem de UM pane: estado, nao exibicao.
  const notePane = (a) => {
    if (!a || !a.pane_id) return;
    const id = keyOf(a);
    const prev = carry.get(id);
    if (prev && prev.status === 'done' && a.status === 'idle') return; // carrega
    if (prev && prev.status === a.status && prev.ts === a.last_active_at) return;
    carry.set(id, { status: a.status, ts: a.last_active_at });
  };

  // O que a linha mostra. So LE o estado -- quem escreve e o `track`, a partir
  // do snapshot inteiro, para o carry nao depender de quais colunas estao
  // visiveis nem de o layout estar em desktop.
  const anchoredTs = (a) => {
    const prev = carry.get(keyOf(a));
    if (prev && prev.status === 'done' && a.status === 'idle') return prev.ts;
    return a ? a.last_active_at : undefined;
  };

  // Snapshot inteiro. Lista vazia e o boot, antes do primeiro snapshot: podar
  // ali apagaria o carry persistido justamente quando ele vai ser usado.
  const track = (list) => {
    if (!Array.isArray(list) || !list.length) return;
    const live = new Set();
    for (const a of list) {
      if (!a || !a.pane_id) continue;
      live.add(keyOf(a));
      notePane(a);
    }
    for (const id of Array.from(carry.keys())) {
      if (!live.has(id)) carry.delete(id);
    }
    persistCarry();
  };

  const paneName = (a) => `${a.workspace_label || a.workspace_id || ''}:${a.pane_id || ''}`
    .replace(/^:/, '');

  // ---- Tokens de metadado dos panes (coluna Cache) --------------------------
  //
  // O relay não repassa `tokens` do `herdr pane list`; o desktop.js os busca
  // pelo bind Go `herdrPaneTokens` e entrega aqui. Vale só para o host local:
  // a sigla de pane (`w4:p5C`) se repete entre hosts, e o bind lê o Herdr
  // desta máquina.
  let paneTokens = {};
  const setTokens = (map) => {
    paneTokens = map && typeof map === 'object' ? map : {};
  };
  const tokenOf = (a, name) => (
    a.host && a.host !== 'local' ? '' : (paneTokens[a.pane_id] || {})[name] || ''
  );

  const titleOf = (a) => a.title || a.label || a.project || a.pane_id || '';

  const basename = (p) => String(p || '').split(/[\\/]/).filter(Boolean).pop() || '';

  // Larguras calibradas pelo conteudo real em mono 12px (~7.2px/caractere),
  // nao por chute: `~:w6:p4` cabe em 52, `claude` em 46, `working` em 52,
  // `16:57` em 38, `3h05` em 40. As folgas anteriores (84/76/92/60/62)
  // custavam ~100px que pertencem ao titulo.
  //
  // `fixed: true` marca coluna estrutural, que nao entra na UI de configurar:
  // o dot e o chevron nao sao informacao, sao afordancia da linha.
  const DEFS = [
    {
      key: 'dot', label: '', width: 14, fixed: true,
      cell: (a, ctx) => `<span class="dot${a.status === 'working' ? ' pulse' : ''}" style="background:${ctx.color}" aria-hidden="true"></span>`,
    },
    {
      key: 'pane', label: 'Pane', width: 56,
      cell: (a) => `<span class="c">${esc(paneName(a))}</span>`,
    },
    {
      key: 'agent', label: 'Agent', width: 50,
      cell: (a) => `<span class="c">${esc(a.agent || '')}</span>`,
    },
    {
      key: 'status', label: 'Status', width: 58,
      cell: (a, ctx) => `<span class="c c-status" style="color:${ctx.color}">${esc(a.status || '')}</span>`,
    },
    {
      key: 'time', label: 'Hora', width: 42,
      cell: (a) => `<span class="c">${hhmm(anchoredTs(a))}</span>`,
    },
    {
      key: 'since', label: 'Tempo', width: 46,
      cell: (a) => {
        // O `data-since` e o que o ticker de 15s le (desktop.js): se ele
        // apontasse para o `last_active_at` cru, o texto daria um pulo de volta
        // no primeiro tique depois de a linha ser carregada.
        const ts = anchoredTs(a);
        return `<span class="c c-since" data-since="${ts || ''}">${since(ts)}</span>`;
      },
    },
    {
      // Token `cache` do pane (produtores: statusline do Claude, session-border
      // do pi). Agente sem produtor fica com a celula vazia (plano 2026-09-24,
      // D1). `CH100.0% 14:32` = 14 caracteres, ~100px na calibracao acima.
      key: 'cache', label: 'Cache', width: 100,
      cell: (a) => {
        const v = tokenOf(a, 'cache');
        // Faixa pelo glifo do produtor (ADR-022): ● quente, ◑ atenção, ◔ crítico, ○/frio expirado
        const band = /○|frio/.test(v) ? ' c-dim'
          : v.startsWith('◔') ? ' c-crit'
            : v.startsWith('◑') ? ' c-warn'
              : v.startsWith('●') ? ' c-hot' : '';
        return `<span class="c c-cache${band}">${esc(v)}</span>`;
      },
    },
    {
      key: 'title', label: 'Título', width: null, // null = 1fr, absorve a sobra
      cell: (a) => `<span class="c c-title">${esc(titleOf(a))}</span>`,
    },
    {
      key: 'chev', label: '', width: 18, fixed: true,
      cell: () => '<span class="c c-chev" aria-hidden="true">&rsaquo;</span>',
    },
    // Colunas disponiveis e DESLIGADAS por default: os campos ja vem do
    // relay, so nao eram usados. Ligar e mudar `visible`.
    {
      key: 'project', label: 'Projeto', width: 110, visible: false,
      cell: (a) => `<span class="c">${esc(a.project || '')}</span>`,
    },
    {
      key: 'cwd', label: 'cwd', width: 130, visible: false,
      cell: (a) => `<span class="c" title="${esc(a.cwd || '')}">${esc(basename(a.cwd))}</span>`,
    },
    {
      key: 'host', label: 'Host', width: 90, visible: false,
      cell: (a) => `<span class="c">${esc(a.host || '')}</span>`,
    },
    {
      key: 'tab', label: 'Tab', width: 46, visible: false,
      cell: (a) => `<span class="c">${esc(a.tab_id || '')}</span>`,
    },
  ];

  // Estado salvo: só largura, visibilidade e ordem. O render nunca vem do
  // localStorage -- seria código de fora do binário decidindo o que a janela
  // desenha.
  const loadPrefs = () => {
    try {
      return JSON.parse(localStorage.getItem(KEY) || '{}') || {};
    } catch (e) {
      return {};
    }
  };

  const savePrefs = (prefs) => {
    try {
      localStorage.setItem(KEY, JSON.stringify(prefs));
    } catch (e) {
      // sem persistência não é motivo pra derrubar a UI
    }
  };

  let prefs = loadPrefs();

  const defOf = (key) => DEFS.find((d) => d.key === key);

  const isVisible = (d) => {
    const p = prefs[d.key];
    if (p && typeof p.visible === 'boolean') return p.visible;
    return d.visible !== false;
  };

  const widthOf = (d) => {
    const p = prefs[d.key];
    if (p && typeof p.width === 'number') return p.width;
    return d.width;
  };

  // Ordem: a salva primeiro (para reordenar depois), o resto na ordem de
  // DEFS. Chave salva que não existe mais é ignorada -- o modelo do binário
  // manda, não o localStorage.
  const ordered = () => {
    const saved = Array.isArray(prefs.__order) ? prefs.__order : [];
    const seen = new Set();
    const out = [];
    for (const key of saved) {
      const d = defOf(key);
      if (d && !seen.has(key)) { out.push(d); seen.add(key); }
    }
    for (const d of DEFS) {
      if (!seen.has(d.key)) { out.push(d); seen.add(d.key); }
    }
    return out;
  };

  const active = () => ordered().filter(isVisible);

  // `grid-template-columns` derivado da mesma lista que gera as células: é o
  // que garante header e linhas alinhados sem repetir número em dois lugares.
  const template = () => active()
    .map((d) => {
      const w = widthOf(d);
      return w === null ? 'minmax(0, 1fr)' : `${w}px`;
    })
    .join(' ');

  window.__DSK_COLS = {
    DEFS,
    active,
    ordered,
    template,
    isVisible,
    widthOf,
    track,
    setTokens,
    helpers: { esc, hhmm, since, paneName, titleOf, anchoredTs },
    setWidth(key, px) {
      const d = defOf(key);
      if (!d || d.width === null) return; // a coluna elástica não tem largura própria
      prefs[key] = { ...(prefs[key] || {}), width: Math.max(24, Math.round(px)) };
      savePrefs(prefs);
    },
    setVisible(key, on) {
      const d = defOf(key);
      if (!d || d.fixed) return;
      prefs[key] = { ...(prefs[key] || {}), visible: !!on };
      savePrefs(prefs);
    },
    setOrder(keys) {
      prefs.__order = keys.slice();
      savePrefs(prefs);
    },
    reset() {
      prefs = {};
      savePrefs(prefs);
    },
  };
})();
