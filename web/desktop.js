// Override da web UI do herdr-remote para uso em desktop, injetado pelo
// herdr-tray via WebView2 Init(). Nao ha fork do repositorio de terceiro:
// este script redefine funcoes globais de render que a pagina expoe em
// window (todas sao function declarations em script classico) e injeta uma
// folha de estilo propria. `window.__DSK_CSS` e definido pelo Go logo antes
// deste arquivo (ver override.go).
(() => {
  const KEY = 'herdr_dsk_mode';

  // Init() roda ANTES de qualquer script do documento -- e o contrato do
  // AddScriptToExecuteOnDocumentCreated -- entao as funcoes da pagina ainda
  // nao existem aqui. Sem esta espera o override falha em silencio.
  const waitFor = (test, onReady, timeoutMs = 10000) => {
    const t0 = Date.now();
    const tick = () => {
      if (test()) return onReady();
      if (Date.now() - t0 > timeoutMs) {
        console.warn('[dsk] funcoes da pagina nao apareceram; override desligado');
        return;
      }
      setTimeout(tick, 30);
    };
    tick();
  };

  const install = () => {
    if (window.__dsk) return;

    // Guardada ANTES de sobrescrever: e o que o toggle restaura e o que o
    // fallback usa quando o override estoura.
    const ORIGINAL = window.agentCard;

    const style = document.createElement('style');
    style.id = 'dsk-override';
    style.textContent = window.__DSK_CSS || '';
    document.head.appendChild(style);

    const esc = (s) => String(s ?? '').replace(/[&<>"]/g, (c) => (
      { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]
    ));

    // last_active_at vem em segundos ou milissegundos dependendo da versao do
    // relay; o corte em 1e12 cobre os dois sem precisar saber qual.
    const hhmm = (ts) => {
      if (!ts) return '';
      const d = new Date(ts > 1e12 ? ts : ts * 1000);
      return isNaN(d) ? '' : d.toTimeString().slice(0, 5);
    };

    const DESKTOP = (a) => {
      const bucket = bucketOf(a);
      const pane = `${a.workspace_label || a.workspace_id || ''}:${a.pane_id || ''}`
        .replace(/^:/, '');
      const title = a.title || a.label || a.project || a.pane_id || '';
      return `<div class="agent dsk${a.focused ? ' focused' : ''}" role="button" tabindex="0"
        aria-label="${esc(title)}, ${esc(a.status || '')}"
        data-pane-id="${esc(a.pane_id)}" data-agent-name="${esc(title)}" data-bucket="${bucket}"
        onclick="openTerminal('${esc(a.pane_id)}')"
        onkeydown="if(event.key==='Enter'||event.key===' '){event.preventDefault();openTerminal('${esc(a.pane_id)}')}">
        <span class="dot${a.status === 'working' ? ' pulse' : ''}" style="background:${TRIAGE_COLOR[bucket]}" aria-hidden="true"></span>
        <span class="c">${esc(pane)}</span>
        <span class="c">${esc(a.agent || '')}</span>
        <span class="c c-status" style="color:${TRIAGE_COLOR[bucket]}">${esc(a.status || '')}</span>
        <span class="c">${hhmm(a.last_active_at)}</span>
        <span class="c c-title">${esc(title)}</span>
        <span class="c" style="text-align:right" aria-hidden="true">&rsaquo;</span>
      </div>`;
    };

    // Se o upstream mudar um campo ou uma funcao, cai no card original em vez
    // de deixar a lista vazia. O toggle e, tambem, o plano B de um git pull.
    const SAFE = (a, scope) => {
      try {
        return DESKTOP(a, scope);
      } catch (e) {
        console.warn('[dsk] fallback para o card original:', e);
        return ORIGINAL(a, scope);
      }
    };

    let on = true;
    const apply = (v) => {
      on = v;
      window.agentCard = on ? SAFE : ORIGINAL;
      style.disabled = !on;
      try {
        localStorage.setItem(KEY, on ? '1' : '0');
      } catch (e) {
        // localStorage indisponivel nao e motivo pra derrubar a UI
      }
      const btn = document.getElementById('dskBtn');
      if (btn) {
        btn.textContent = on ? 'desktop' : 'mobile';
        btn.setAttribute('aria-pressed', String(on));
      }
      render();
    };

    window.__dsk = {
      apply,
      toggle: () => apply(!on),
      get mode() { return on ? 'desktop' : 'mobile'; },
    };

    // Dois acionadores de proposito: o botao e descobrivel, o atalho nao
    // depende do DOM do upstream e sobrevive a um redesign do autor.
    const header = document.querySelector('header') || document.body.firstElementChild;
    if (header) {
      const btn = document.createElement('button');
      btn.id = 'dskBtn';
      btn.type = 'button';
      btn.title = 'Alterna entre o layout de desktop e o original (Ctrl+Shift+D)';
      btn.onclick = () => window.__dsk.toggle();
      header.appendChild(btn);
    }
    addEventListener('keydown', (e) => {
      if (e.ctrlKey && e.shiftKey && e.key.toLowerCase() === 'd') {
        e.preventDefault();
        window.__dsk.toggle();
      }
    });

    let saved = null;
    try {
      saved = localStorage.getItem(KEY);
    } catch (e) {
      // idem
    }
    apply(saved !== '0');
  };

  // TRIAGE_COLOR e declarado com `const` no topo de web/js/triage.js, entao
  // vive no escopo de script e NAO e propriedade de window: testar
  // window.TRIAGE_COLOR daria false pra sempre e o override nunca instalaria.
  // O identificador sem qualificacao resolve pelo escopo de script quando
  // existe, e lanca ReferenceError quando ainda nao -- dai o try/catch.
  const pageReady = () => {
    if (typeof window.agentCard !== 'function') return false;
    if (typeof window.render !== 'function') return false;
    if (typeof window.bucketOf !== 'function') return false;
    if (!document.getElementById('agents')) return false;
    try {
      return typeof TRIAGE_COLOR === 'object' && TRIAGE_COLOR !== null;
    } catch (e) {
      return false;
    }
  };

  waitFor(pageReady, install);
})();
