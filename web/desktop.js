// Override da web UI do herdr-remote para uso em desktop, injetado pelo
// herdr-tray via WebView2 Init(). Nao ha fork do repositorio de terceiro:
// este script redefine funcoes globais de render que a pagina expoe em
// window (todas sao function declarations em script classico) e injeta duas
// folhas de estilo. `window.__DSK_CSS` e `window.__DSK_CHROME_CSS` sao
// definidas pelo Go logo antes deste arquivo (ver override.go).
//
// Duas instalacoes independentes, de proposito:
//
//   installChrome() -- barra de titulo propria: controles de janela e drag.
//     Depende so do <header> existir. Quando termina, avisa o Go via
//     winChromeReady(), e SO ENTAO o Go remove a barra de titulo nativa. Se
//     este script nunca rodar, a barra nativa fica: degradacao segura, em vez
//     de uma janela sem barra e sem botao de fechar.
//
//   installLayout() -- linha de tabela no lugar dos cards. Depende das
//     funcoes de render da pagina, e e o que o toggle desktop/mobile liga e
//     desliga.
(() => {
  const KEY = 'herdr_dsk_mode';
  // O header da pagina e `<div class="header">`, nao um elemento <header>:
  // errar isso faz o installChrome nunca rodar (chromeReady false pra sempre)
  // e o botao de toggle desaparecer. A versao anterior acertava por acidente,
  // via fallback em document.body.firstElementChild.
  const HEADER = '.header';
  const headerEl = () => document.querySelector(HEADER);
  const INTERACTIVE = 'button, a, input, select, [role="button"], .session-picker';

  // Init() roda ANTES de qualquer script do documento -- e o contrato do
  // AddScriptToExecuteOnDocumentCreated -- entao nem o DOM nem as funcoes da
  // pagina existem aqui. Sem esta espera o override falha em silencio.
  const waitFor = (test, onReady, label, timeoutMs = 10000) => {
    const t0 = Date.now();
    const tick = () => {
      if (test()) return onReady();
      if (Date.now() - t0 > timeoutMs) {
        console.warn(`[dsk] ${label}: pre-condicao nao apareceu; parte desligada`);
        return;
      }
      setTimeout(tick, 30);
    };
    tick();
  };

  const style = (id, css) => {
    const el = document.createElement('style');
    el.id = id;
    el.textContent = css || '';
    document.head.appendChild(el);
    return el;
  };

  // ---- Barra de titulo propria ---------------------------------------------

  const installChrome = () => {
    if (window.__dskChrome) return;
    window.__dskChrome = true;

    style('dsk-chrome', window.__DSK_CHROME_CSS);

    const header = headerEl();

    // Glifos do Segoe Fluent Icons/MDL2, os mesmos que o Windows usa:
    // minimizar, maximizar, restaurar, fechar.
    const GLYPH = { min: '', max: '', restore: '', close: '' };

    const ctl = document.createElement('div');
    ctl.id = 'dsk-winctl';
    const mk = (action, glyph, label) => {
      const b = document.createElement('button');
      b.type = 'button';
      b.dataset.win = action;
      b.textContent = glyph;
      b.title = label;
      b.setAttribute('aria-label', label);
      b.addEventListener('click', (ev) => {
        ev.stopPropagation();
        const fn = window[action === 'min' ? 'winMinimize'
          : action === 'max' ? 'winToggleMaximize' : 'winClose'];
        if (typeof fn === 'function') fn().catch(console.warn);
      });
      return b;
    };
    ctl.append(
      mk('min', GLYPH.min, 'Minimizar'),
      mk('max', GLYPH.max, 'Maximizar'),
      mk('close', GLYPH.close, 'Fechar'),
    );
    header.appendChild(ctl);

    // O drag declarativo (app-region no CSS) nao e confiavel no WebView2 no
    // Windows -- o mesmo motivo pelo qual o agent-inbox precisou do fallback
    // de startDragging() no mousedown. Entao vamos direto pelo caminho que
    // funciona: mousedown no header chama o Go, que solta a captura do mouse
    // e finge um clique na caption, deixando o Windows tocar o loop de
    // arraste dele (com snap de borda).
    header.addEventListener('mousedown', (ev) => {
      if (ev.button !== 0) return;
      // Qualquer coisa interativa dentro do header nao arrasta: senao o
      // clique na engrenagem, no toggle ou nos controles move a janela.
      if (ev.target.closest(INTERACTIVE)) return;
      if (typeof window.winDrag === 'function') window.winDrag().catch(console.warn);
      else if (typeof window.winLog === 'function') window.winLog('winDrag AUSENTE');
    });

    // Duplo clique na barra maximiza/restaura, como na barra nativa que saiu.
    header.addEventListener('dblclick', (ev) => {
      if (ev.target.closest(INTERACTIVE)) return;
      if (typeof window.winToggleMaximize === 'function') {
        window.winToggleMaximize().catch(console.warn);
      }
    });

    // Troca o glifo de maximizar/restaurar conforme o estado real da janela.
    const syncMaxGlyph = () => {
      if (typeof window.winIsMaximized !== 'function') return;
      window.winIsMaximized().then((max) => {
        const b = ctl.querySelector('button[data-win="max"]');
        if (!b) return;
        const glyph = max ? GLYPH.restore : GLYPH.max;
        if (b.textContent === glyph) return; // evita reescrever o no a cada resize
        b.textContent = glyph;
        b.title = max ? 'Restaurar' : 'Maximizar';
        b.setAttribute('aria-label', b.title);
      }).catch(() => {});
    };
    addEventListener('resize', syncMaxGlyph);
    syncMaxGlyph();

    // So agora o Go tira a barra nativa: a partir daqui existe como mover e
    // como fechar a janela.
    if (typeof window.winChromeReady === 'function') {
      window.winChromeReady().catch(console.warn);
    }
  };

  // ---- Layout de tabela ----------------------------------------------------

  const installLayout = () => {
    if (window.__dsk) return;

    // Guardada ANTES de sobrescrever: e o que o toggle restaura e o que o
    // fallback usa quando o override estoura.
    const ORIGINAL = window.agentCard;

    const layoutStyle = style('dsk-override', window.__DSK_CSS);

    const esc = (s) => String(s ?? '').replace(/[&<>"]/g, (c) => (
      { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]
    ));

    // last_active_at vem em segundos ou milissegundos dependendo da versao do
    // relay; o corte em 1e12 cobre os dois sem precisar saber qual.
    const millis = (ts) => (ts > 1e12 ? ts : ts * 1000);

    const hhmm = (ts) => {
      if (!ts) return '';
      const d = new Date(millis(ts));
      return isNaN(d) ? '' : d.toTimeString().slice(0, 5);
    };

    // Quanto tempo a sessao esta NESTE status: `last_active_at` e o momento
    // da ultima mudanca de status (nao de atividade qualquer), entao a
    // diferenca ate agora e exatamente isso.
    //
    // Formato compacto e de largura estavel, porque a coluna e estreita e o
    // valor muda a cada segundo: <1min vira "agora", depois "12m", "3h05",
    // "2d". Nada de "ha 3 minutos e 12 segundos".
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
        <span class="c c-since" data-since="${a.last_active_at || ''}">${since(a.last_active_at)}</span>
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
      layoutStyle.disabled = !on;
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
    const header = headerEl();
    const winctl = document.getElementById('dsk-winctl');
    if (header) {
      const btn = document.createElement('button');
      btn.id = 'dskBtn';
      btn.type = 'button';
      btn.title = 'Alterna entre o layout de desktop e o original (Ctrl+Shift+D)';
      btn.onclick = () => window.__dsk.toggle();
      // Antes dos controles de janela: eles ficam sempre na quina.
      if (winctl) header.insertBefore(btn, winctl);
      else header.appendChild(btn);
    }
    addEventListener('keydown', (e) => {
      if (e.ctrlKey && e.shiftKey && e.key.toLowerCase() === 'd') {
        e.preventDefault();
        window.__dsk.toggle();
      }
    });

    // A duracao envelhece sozinha: sem isto, "3m" fica congelado ate o relay
    // mandar a proxima mudanca de status, que pode nao vir por horas.
    //
    // Atualiza o textContent dos nos, NAO chama render(): re-renderizar a
    // lista a cada 15s reescreveria o DOM inteiro por cima da selecao e da
    // secao Recent aberta/fechada, e o upstream tem guarda para isso
    // justamente porque incomoda (selectionInside em spaces.js).
    const tickSince = () => {
      document.querySelectorAll('#agents .c-since[data-since]').forEach((el) => {
        const ts = Number(el.dataset.since);
        if (!ts) return;
        const next = since(ts);
        if (el.textContent !== next) el.textContent = next;
      });
    };
    setInterval(tickSince, 15000);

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
  const layoutReady = () => {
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

  const chromeReady = () => headerEl() !== null && !!document.head;

  waitFor(chromeReady, installChrome, 'chrome');
  waitFor(layoutReady, installLayout, 'layout');
})();
