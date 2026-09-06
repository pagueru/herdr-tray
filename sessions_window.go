package main

import (
	"time"

	"github.com/tailscale/walk"
	. "github.com/tailscale/walk/declarative"
	"github.com/tailscale/win"
)

// sessionTableModel adapta o SessionStore para a interface walk.TableModel
// (e walk.IDProvider, via ID() abaixo). rows é a cópia congelada do
// snapshot no momento do último refresh() -- só refresh() deve mudar rows,
// nunca o ticker de blink (esse só chama TableView.Invalidate(), sem tocar
// no model, para não desfazer a seleção do operador a cada 500ms).
type sessionTableModel struct {
	walk.TableModelBase
	store *SessionStore
	rows  []Session
}

func newSessionTableModel(store *SessionStore) *sessionTableModel {
	return &sessionTableModel{store: store}
}

// refresh busca um snapshot novo do store e publica RowsReset -- só deve ser
// chamado quando os DADOS mudaram de verdade (via SessionClient.onChange ou
// ao abrir a janela).
func (m *sessionTableModel) refresh() {
	m.rows = m.store.Snapshot()
	m.PublishRowsReset()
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
		return r.Status
	case 2:
		return r.Title
	case 3:
		return r.Since().Round(time.Second).String()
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
func newSessionsWindow(model *sessionTableModel, blinkPhase *bool, onSelected func(paneID string)) (*walk.MainWindow, *walk.TableView, error) {
	var mw *walk.MainWindow
	var tv *walk.TableView

	err := MainWindow{
		AssignTo: &mw,
		Title:    "Herdr - Sessões",
		Size:     Size{Width: 480, Height: 320},
		Layout:   VBox{},
		Visible:  false,
		Children: []Widget{
			TableView{
				AssignTo: &tv,
				Model:    model,
				Columns: []TableViewColumn{
					{Title: "Pane"},
					{Title: "Status"},
					{Title: "Título"},
					{Title: "Tempo"},
				},
				StyleCell: func(style *walk.CellStyle) {
					row := style.Row()
					if row < 0 || row >= len(model.rows) {
						return
					}
					if color, blink := blinkColorForRow(model.rows[row], *blinkPhase); blink {
						style.BackgroundColor = color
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

	// Nunca destruir de verdade: fechar o tray inteiro mata a thread via
	// WM_QUIT (thread-wide), então o "X" da janela só esconde.
	mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		*canceled = true
		mw.Hide()
	})

	return mw, tv, nil
}

// setTopmost liga/desliga o always-on-top da janela.
func setTopmost(mw *walk.MainWindow, topmost bool) {
	pos := win.HWND_NOTOPMOST
	if topmost {
		pos = win.HWND_TOPMOST
	}
	win.SetWindowPos(mw.Handle(), pos, 0, 0, 0, 0, win.SWP_NOMOVE|win.SWP_NOSIZE)
}
