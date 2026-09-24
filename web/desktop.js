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

    const COLS = window.__DSK_COLS;
    const { esc, since } = COLS.helpers;

    // Uma linha = as celulas das colunas ativas, na ordem do modelo. O
    // template do grid sai da MESMA lista (applyTemplate), entao header e
    // linha nunca saem de sincronia.
    const DESKTOP = (a) => {
      const bucket = bucketOf(a);
      const ctx = { color: TRIAGE_COLOR[bucket] };
      const cells = COLS.active().map((d) => d.cell(a, ctx)).join('');
      const title = COLS.helpers.titleOf(a);
      return `<div class="agent dsk${a.focused ? ' focused' : ''}" role="button" tabindex="0"
        aria-label="${esc(title)}, ${esc(a.status || '')}"
        data-pane-id="${esc(a.pane_id)}" data-agent-name="${esc(title)}" data-bucket="${bucket}"
        onclick="openTerminal('${esc(a.pane_id)}')"
        onkeydown="if(event.key==='Enter'||event.key===' '){event.preventDefault();openTerminal('${esc(a.pane_id)}')}">${cells}</div>`;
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

    // Arraste da alca: ajusta a largura ao vivo escrevendo a custom property,
    // e persiste so no mouseup. Escrever no localStorage a cada mousemove
    // seria dezenas de writes por arraste, e re-renderizar a lista a cada
    // pixel derrubaria a selecao -- por isso durante o arraste so o template
    // muda, e o render vem uma vez no fim.
    const bindGrips = (head) => {
      head.querySelectorAll('[data-grip]').forEach((grip) => {
        grip.addEventListener('mousedown', (ev) => {
          ev.preventDefault();
          ev.stopPropagation(); // nao deixa o drag da janela pegar o evento
          const key = grip.dataset.grip;
          const cell = grip.closest('.dsk-th');
          const startX = ev.clientX;
          const startW = cell.getBoundingClientRect().width;

          const onMove = (e) => {
            const w = Math.max(24, startW + (e.clientX - startX));
            COLS.setWidth(key, w);
            applyTemplate();
            // Só o header precisa refletir na hora: as linhas seguem o mesmo
            // grid pela custom property.
            const label = cell.querySelector('.dsk-th-label');
            if (label) label.title = `${Math.round(w)}px`;
          };
          const onUp = () => {
            document.removeEventListener('mousemove', onMove);
            document.removeEventListener('mouseup', onUp);
            document.body.classList.remove('dsk-resizing');
            rebuild();
          };
          document.body.classList.add('dsk-resizing');
          document.addEventListener('mousemove', onMove);
          document.addEventListener('mouseup', onUp);
        });

        // Duplo clique na alca devolve a largura default da coluna.
        grip.addEventListener('dblclick', (ev) => {
          ev.preventDefault();
          ev.stopPropagation();
          const key = grip.dataset.grip;
          const def = COLS.DEFS.find((d) => d.key === key);
          if (def && def.width !== null) {
            COLS.setWidth(key, def.width);
            rebuild();
          }
        });
      });
    };

    // Menu de colunas: liga/desliga as nao estruturais e reseta larguras.
    // Clique direito no cabecalho, que e onde se procura por isso.
    const bindHeadMenu = () => {
      const head = document.getElementById('dsk-head');
      if (!head || head.dataset.menuBound) return;
      head.dataset.menuBound = '1';
      head.addEventListener('contextmenu', (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        showColMenu(ev.clientX, ev.clientY);
      });
    };

    const closeColMenu = () => {
      const old = document.getElementById('dsk-colmenu');
      if (old) old.remove();
    };

    const showColMenu = (x, y) => {
      closeColMenu();
      const menu = document.createElement('div');
      menu.id = 'dsk-colmenu';
      menu.style.left = `${x}px`;
      menu.style.top = `${y}px`;
      const rows = COLS.ordered()
        .filter((d) => !d.fixed)
        .map((d) => {
          const on = COLS.isVisible(d);
          return `<button type="button" data-toggle="${d.key}" role="menuitemcheckbox" aria-checked="${on}">` +
            `<span class="dsk-check">${on ? '✓' : ''}</span>${esc(d.label || d.key)}</button>`;
        }).join('');
      menu.innerHTML = rows +
        '<div class="dsk-colmenu-sep"></div>' +
        '<button type="button" data-reset="1">Restaurar padrão</button>';
      document.body.appendChild(menu);

      menu.addEventListener('click', (ev) => {
        const btn = ev.target.closest('button');
        if (!btn) return;
        if (btn.dataset.reset) {
          COLS.reset();
        } else if (btn.dataset.toggle) {
          const key = btn.dataset.toggle;
          const def = COLS.DEFS.find((d) => d.key === key);
          COLS.setVisible(key, !COLS.isVisible(def));
        }
        closeColMenu();
        rebuild();
      });

      // Fecha no primeiro clique fora. `once` evita acumular listener a cada
      // abertura do menu.
      setTimeout(() => {
        document.addEventListener('mousedown', (e) => {
          if (!e.target.closest('#dsk-colmenu')) closeColMenu();
        }, { once: true });
      }, 0);
    };

    // O template vive numa custom property: header e linhas leem a mesma, e
    // trocar largura de coluna passa a ser uma escrita, sem re-render.
    const applyTemplate = () => {
      document.documentElement.style.setProperty('--dsk-cols', COLS.template());
    };

    // O cabecalho fica FORA de #agents: o upstream reescreve o innerHTML de
    // #agents a cada render, e um header dentro dele seria apagado.
    const buildHead = () => {
      const list = document.getElementById('agents');
      if (!list || !list.parentNode) return null;
      let head = document.getElementById('dsk-head');
      if (!head) {
        head = document.createElement('div');
        head.id = 'dsk-head';
        list.parentNode.insertBefore(head, list);
      }
      head.innerHTML = COLS.active().map((d) => (
        `<div class="dsk-th" data-col="${d.key}">` +
        `<span class="dsk-th-label">${esc(d.label)}</span>` +
        (d.width === null ? '' : `<span class="dsk-grip" data-grip="${d.key}" title="Arraste para redimensionar"></span>`) +
        '</div>'
      )).join('');
      bindGrips(head);
      bindHeadMenu();
      return head;
    };

    let on = true;
    const apply = (v) => {
      on = v;
      window.agentCard = on ? SAFE : ORIGINAL;
      layoutStyle.disabled = !on;
      applyTemplate();
      const head = on ? buildHead() : document.getElementById('dsk-head');
      // No modo mobile o header nao faz sentido: as linhas voltam a ser
      // cards. Esconder em vez de remover mantem a alternancia barata.
      if (head) head.hidden = !on;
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

    // rebuild() e o ponto unico de "o modelo de colunas mudou": remonta
    // template, header e linhas. Chamado pelo arraste, pelo menu de colunas e
    // pelo reset.
    const rebuild = () => {
      applyTemplate();
      if (on) buildHead();
      render();
    };

    window.__dsk = {
      apply,
      toggle: () => apply(!on),
      rebuild,
      cols: COLS,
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

  // ---- Carry do cronometro (`done` -> `idle`) -------------------------------
  //
  // O modelo de colunas guarda o instante do `done` e devolve ele enquanto o
  // status for `idle` (ver o bloco do cronometro em `columns.js`). Aqui so
  // alimentamos o modelo com o snapshot INTEIRO: registrar dentro da celula
  // amarraria a ancora as colunas visiveis (com Tempo e Hora ocultas, nenhum
  // pane seria registrado), e registrar dentro do installLayout amarraria a
  // instalacao ao modo de layout, quando o carry so precisa de `render` e do
  // snapshot -- este e o unico bloco do override que vale nos dois modos.
  //
  // O wrap e do `render` do autor: toda chegada de snapshot passa por ele
  // (`agents = msg.agents...` e depois `render()`, em state/diff), inclusive o
  // early return por selecao de texto, porque o track roda ANTES do original.
  // Guardar a original e cair nela mantem a regra do override (ADR-014): um
  // render redesenhado pelo upstream nao pode virar tela vazia.
  const installCarry = () => {
    if (window.__dskCarry) return;
    window.__dskCarry = true;

    const COLS = window.__DSK_COLS;
    const origRender = window.render;
    window.render = function () {
      try {
        COLS.track(agents);
      } catch (e) {
        // Cronometro e cosmetico: nunca pode derrubar o render da lista.
        if (typeof window.winLog === 'function') window.winLog('carry: ' + e.message);
      }
      return origRender.apply(this, arguments);
    };

    // Um snapshot que chegou antes do wrap (o WS nao espera o override subir)
    // nao pode ficar sem ancora.
    try {
      COLS.track(agents);
    } catch (e) {
      // idem
    }

    // Tokens dos panes (coluna Cache) vem do bind Go, nao do relay. O Go
    // mantem o cache em goroutine; aqui so se le a cada 5s. Re-render SO
    // quando o mapa muda: o valor muda por turno ou ao esfriar, e o esfriar
    // acontece com a sessao ociosa, quando o relay nao manda snapshot nenhum.
    let lastTokens = '';
    const pollTokens = async () => {
      if (typeof window.herdrPaneTokens !== 'function' || document.hidden) return;
      try {
        const map = (await window.herdrPaneTokens()) || {};
        const json = JSON.stringify(map);
        if (json === lastTokens) return;
        lastTokens = json;
        COLS.setTokens(map);
        window.render();
      } catch (e) {
        // Coluna Cache e cosmetica: falha do bind deixa a celula vazia.
        if (typeof window.winLog === 'function') window.winLog('tokens: ' + e.message);
      }
    };
    setInterval(pollTokens, 5000);
    pollTokens();
  };

  // `agents` e `let` de state.js: binding de ESCOPO de script, nao propriedade
  // de window -- acesso por identificador nu dentro de try/catch. `typeof` so
  // nao basta: antes de state.js rodar o acesso lanca ReferenceError (TDZ).
  const carryReady = () => {
    if (typeof window.render !== 'function') return false;
    try {
      return Array.isArray(agents);
    } catch (e) {
      return false;
    }
  };

  // ---- Desligar Web Push no desktop -----------------------------------------
  //
  // O toast que soa nao vem de codigo de audio explicito -- nao ha
  // <audio>/Audio() em lugar nenhum do repo. Sai do service worker
  // (sw.js, evento `push`, sem `silent:true`), disparado toda vez que a
  // inscricao de push foi ligada alguma vez no perfil (persistente entre
  // aberturas, %LOCALAPPDATA%\herdr-tray\webview). Push existe pro caso
  // mobile (ADR-009/010); a janela desktop ja tem WebSocket ao vivo pro
  // relay, entao aqui so produz ruido. unsubscribe() e o que silencia de
  // fato -- ninguem mais entrega push pra essa inscricao depois disso.
  //
  // `ws`/`pushSubscription`/`updatePushUI` sao bindings lexicos de
  // state.js/push.js (script classico), NAO propriedades de window --
  // mesma armadilha que TRIAGE_COLOR ja documenta logo abaixo. Acesso
  // sempre por identificador nu dentro de try/catch, nunca qualificado em window.
  const disableDesktopPush = async () => {
    try {
      if (!('serviceWorker' in navigator)) return;
      const reg = await navigator.serviceWorker.getRegistration();
      const sub = reg && (await reg.pushManager.getSubscription());
      if (!sub) return;
      // O unsubscribe local e o que de fato silencia; a mensagem pro relay
      // e so higiene best-effort (o relay ja derruba endpoint morto na
      // falha de entrega), e o socket provavelmente nem esta aberto ainda
      // nesse ponto do boot.
      await sub.unsubscribe();
      try {
        if (typeof ws !== 'undefined' && ws && ws.readyState === 1) {
          ws.send(JSON.stringify({ type: 'push_unsubscribe', subscription: sub.toJSON() }));
        }
      } catch (e) {
        // best-effort, ver comentário acima
      }
    } catch (e) {
      if (typeof window.winLog === 'function') window.winLog('disableDesktopPush: ' + e.message);
    }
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
  waitFor(carryReady, installCarry, 'carry');

  // Sem precondicao de DOM: getRegistration() funciona desde o primeiro
  // tick, nao depende de push.js ter rodado.
  disableDesktopPush();
  // UI honesta em Settings: sem isso, "Enabled" fica com endpoint ja morto
  // ate o operador clicar em algo. Cosmetico -- so depois que push.js
  // definir updatePushUI.
  waitFor(
    () => typeof updatePushUI === 'function',
    () => {
      try {
        pushSubscription = null;
        updatePushUI();
      } catch (e) {
        // cosmetico, nao pode derrubar o resto do override
      }
    },
    'push-ui',
  );
})();
