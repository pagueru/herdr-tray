package main

import (
	"github.com/tailscale/walk"
	. "github.com/tailscale/walk/declarative"
	"github.com/tailscale/win"
)

const (
	sessionsRowHeightPx    = 22
	sessionsHeaderHeightPx = 24
	sessionsMinHeightPx    = 120
	sessionsMaxHeightPx    = 600
)

// heightForRowCount calcula a altura da janela de sessões pelo número de
// linhas, com um mínimo (poucas linhas sempre visíveis) e um máximo
// (acima disso, rola a lista normalmente em vez de crescer sem limite).
func heightForRowCount(rows int) int {
	h := sessionsHeaderHeightPx + rows*sessionsRowHeightPx
	if h < sessionsMinHeightPx {
		return sessionsMinHeightPx
	}
	if h > sessionsMaxHeightPx {
		return sessionsMaxHeightPx
	}
	return h
}

// sessionTableModel adapta o SessionStore para a interface walk.TableModel
// (e walk.IDProvider, via ID() abaixo). rows é a cópia congelada do
// snapshot no momento do último refresh() -- só refresh() deve mudar rows,
// nunca o ticker de blink (esse só chama TableView.Invalidate(), sem tocar
// no model, para não desfazer a seleção do operador a cada 500ms).
type sessionTableModel struct {
	walk.TableModelBase
	store             *SessionStore
	rows              []Session
	onRowCountChanged func(int)
}

func newSessionTableModel(store *SessionStore) *sessionTableModel {
	return &sessionTableModel{store: store}
}

// refresh busca um snapshot novo do store. Só publica RowsReset quando o
// CONJUNTO de panes mudou (apareceu/sumiu um pane) -- um RowsReset dispara
// SetCurrentIndex (restaurar seleção via IDProvider), que seta
// LVIS_FOCUSED no item via LVM_SETITEMSTATE e pode ativar a MainWindow,
// roubando o foreground do systray e travando o TrackPopupMenu (ver
// ERR-20260905-003). Quando só o CONTEÚDO de panes já existentes muda
// (status, tempo), publica RowChanged por linha em vez de reset -- isso
// nunca mexe em foco/seleção, só repinta.
func (m *sessionTableModel) refresh() {
	next := m.store.Snapshot()
	if samePaneIDs(m.rows, next) {
		m.rows = next
		for i := range next {
			m.PublishRowChanged(i)
		}
		return
	}
	m.rows = next
	m.PublishRowsReset()
	if m.onRowCountChanged != nil {
		m.onRowCountChanged(len(next))
	}
}

// samePaneIDs compara duas snapshots pela mesma ordem de PaneID (Snapshot
// já ordena por PaneID) -- mesmo tamanho e mesmos ids na mesma posição
// significa "nenhum pane apareceu ou sumiu", independente do resto do
// conteúdo ter mudado.
func samePaneIDs(a, b []Session) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].PaneID != b[i].PaneID {
			return false
		}
	}
	return true
}

func (m *sessionTableModel) RowCount() int { return len(m.rows) }

// ID implementa walk.IDProvider: permite ao TableView restaurar a seleção
// depois de um RowsReset (restoringCurrentItemOnReset já vem true por
// padrão) casando pelo PaneID em vez do índice puro, que muda quando a
// lista é reordenada/filtrada entre dois refresh().
func (m *sessionTableModel) ID(index int) interface{} {
	if index < 0 || index >= len(m.rows) {
		return nil
	}
	return m.rows[index].PaneID
}

func (m *sessionTableModel) Value(row, col int) interface{} {
	if row < 0 || row >= len(m.rows) {
		return ""
	}
	r := m.rows[row]
	switch col {
	case 0:
		return r.PaneID
	case 1:
		return r.Agent
	case 2:
		return r.StatusLine()
	case 3:
		return r.Title
	}
	return ""
}

// blinkColorForRow decide se uma linha deve pintar de vermelho claro nesta
// fase do ticker de blink. blink=false significa "não pintar agora" -- tanto
// para sessão sem pendência quanto para a fase "apagada" do pisca-pisca.
func blinkColorForRow(r Session, phase bool) (walk.Color, bool) {
	if r.Status != "blocked" || r.Acked || !phase {
		return 0, false
	}
	return walk.RGB(255, 190, 190), true
}

// newSessionsWindow cria a janela oculta (Visible: false) com a TableView.
// Devolve tv também: o ticker de blink em ui.go chama tv.Invalidate() para
// repintar sem reconstruir as linhas (PublishRowsReset teria efeito
// colateral de mexer na seleção a cada 500ms mesmo com ID()).
func newSessionsWindow(model *sessionTableModel, blinkPhase *bool, theme *Theme, onSelected func(paneID string)) (*walk.MainWindow, *walk.TableView, error) {
	var mw *walk.MainWindow
	var tv *walk.TableView

	bg := SolidColorBrush{Color: theme.WindowBg}

	err := MainWindow{
		AssignTo:   &mw,
		Title:      "Herdr - Sessões",
		Size:       Size{Width: 480, Height: 320},
		Layout:     VBox{},
		Visible:    false,
		Background: bg,
		Children: []Widget{
			TableView{
				AssignTo:   &tv,
				Model:      model,
				Background: bg,
				Columns: []TableViewColumn{
					{Title: "Pane", Width: 76},
					{Title: "Agent", Width: 58},
					{Title: "Status", Width: 154},
					{Title: "Título", Width: 176},
				},
				StyleCell: func(style *walk.CellStyle) {
					row := style.Row()
					if row < 0 || row >= len(model.rows) {
						return
					}
					th := *theme
					s := model.rows[row]
					if color, blink := blinkColorForRow(s, *blinkPhase); blink {
						style.BackgroundColor = color
					} else if row%2 == 1 {
						style.BackgroundColor = th.RowAltBg
					} else {
						style.BackgroundColor = th.RowBg
					}
					if style.Col() == 2 {
						style.TextColor = statusColor(th, s.Status)
					} else {
						style.TextColor = th.Text
					}
				},
				OnCurrentIndexChanged: func() {
					idx := tv.CurrentIndex()
					if idx < 0 || idx >= len(model.rows) {
						return
					}
					onSelected(model.rows[idx].PaneID)
				},
			},
		},
	}.Create()
	if err != nil {
		return nil, nil, err
	}

	// walk.NewMainWindowWithCfg cria ToolBar e StatusBar nativos por padrão,
	// mesmo sem nenhum item configurado -- a ToolBar vazia ainda ocupa uma
	// faixa cinza entre o título da janela e o Layout (VBox com a
	// TableView), que o operador via como "cabeçalho cortado". Nenhuma das
	// duas serve para esta janela utilitária.
	mw.ToolBar().SetVisible(false)
	mw.StatusBar().SetVisible(false)

	// SetExitOnClose(false) é obrigatório mesmo cancelando Closing abaixo:
	// o WM_CLOSE do MainWindow (mainwindow.go) chama App().Exit()
	// incondicionalmente após os handlers de Closing rodarem, ignorando
	// *canceled -- só esse método desliga isso. Sem ele, apertar o "X"
	// mata o app inteiro (tray incluso) mesmo com a janela "só escondendo".
	mw.SetExitOnClose(false)

	// Nunca destruir de verdade: fechar o tray inteiro mata a thread via
	// WM_QUIT (thread-wide), então o "X" da janela só esconde.
	mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		*canceled = true
		mw.Hide()
	})

	return mw, tv, nil
}

// applyTheme troca a cor de fundo da janela/tabela em runtime e força
// repintura -- chamado ao trocar de tema pelo menu "Tema".
func applyTheme(mw *walk.MainWindow, tv *walk.TableView, th Theme) {
	brush, err := walk.NewSolidColorBrush(th.WindowBg)
	if err != nil {
		return
	}
	mw.SetBackground(brush)
	tv.SetBackground(brush)
	tv.Invalidate()
}

// setWindowPosFn é indireção para teste (ver TestSetTopmostNeverActivates):
// SetWindowPos real exige HWND de janela viva, não testável sem GUI.
var setWindowPosFn = win.SetWindowPos

// setTopmost liga/desliga o always-on-top da janela. SWP_NOACTIVATE é
// obrigatório: sem ela, SetWindowPos ativa a janela (rouba foreground) toda
// vez que aplica topmost, o que quebra a precondição documentada do
// TrackPopupMenu (a janela do systray precisa ser a foreground window) e
// trava o menu de contexto do tray -- ver ERR-20260905-003.
func setTopmost(mw *walk.MainWindow, topmost bool) {
	setTopmostHWND(mw.Handle(), topmost)
}

func setTopmostHWND(hwnd win.HWND, topmost bool) {
	pos := win.HWND_NOTOPMOST
	if topmost {
		pos = win.HWND_TOPMOST
	}
	setWindowPosFn(hwnd, pos, 0, 0, 0, 0, win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_NOACTIVATE)
}
