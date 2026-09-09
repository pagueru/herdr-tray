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

  const paneName = (a) => `${a.workspace_label || a.workspace_id || ''}:${a.pane_id || ''}`
    .replace(/^:/, '');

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
      cell: (a) => `<span class="c">${hhmm(a.last_active_at)}</span>`,
    },
    {
      key: 'since', label: 'Tempo', width: 46,
      cell: (a) => `<span class="c c-since" data-since="${a.last_active_at || ''}">${since(a.last_active_at)}</span>`,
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
    helpers: { esc, hhmm, since, paneName, titleOf },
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
