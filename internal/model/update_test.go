package model

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hella-labs/etherscan-tui-go/internal/etherscan"
	"github.com/hella-labs/etherscan-tui-go/internal/tui/components/block"
	"github.com/hella-labs/etherscan-tui-go/internal/tui/components/transaction"
)

func TestUpdate_WindowSizeMsg(t *testing.T) {
	client := etherscan.NewClient("test-key")
	m := New(client)

	width, height := 100, 50
	msg := tea.WindowSizeMsg{Width: width, Height: height}

	m2, cmd := m.Update(msg)
	updatedModel := m2.(Model)

	if updatedModel.ctx.ScreenWidth != width {
		t.Errorf("expected ScreenWidth %d, got %d", width, updatedModel.ctx.ScreenWidth)
	}
	if updatedModel.ctx.ScreenHeight != height {
		t.Errorf("expected ScreenHeight %d, got %d", height, updatedModel.ctx.ScreenHeight)
	}
	if cmd != nil {
		t.Errorf("expected nil cmd for WindowSizeMsg, got %v", cmd)
	}
}

func TestUpdate_TickMsg(t *testing.T) {
	client := etherscan.NewClient("test-key")
	m := New(client)

	// tickMsg should only increment loader when in loadingState
	m.state = inputState
	m.loader.SetPercent(0.1)
	m2, _ := m.Update(tickMsg{})
	if m2.(Model).loader.Percent() != 0.1 {
		t.Errorf("expected loader percent to stay 0.1 in inputState, got %f", m2.(Model).loader.Percent())
	}

	m.state = loadingState
	m.loader.SetPercent(0.1)
	m3, cmd := m.Update(tickMsg{})
	if m3.(Model).loader.Percent() <= 0.1 {
		t.Errorf("expected loader percent to increment in loadingState, got %f", m3.(Model).loader.Percent())
	}
	if cmd == nil {
		t.Errorf("expected next tick cmd")
	}

	// Should stop incrementing at 0.9
	m.loader.SetPercent(0.9)
	m4, cmd2 := m.Update(tickMsg{})
	if m4.(Model).loader.Percent() != 0.9 {
		t.Errorf("expected loader percent to stay 0.9, got %f", m4.(Model).loader.Percent())
	}
	if cmd2 != nil {
		t.Errorf("expected nil cmd at 0.9 percent")
	}
}

func TestUpdate_ComponentDelegation(t *testing.T) {
	// This is tricky to test deeply without mocks, but we can check if messages
	// that should be handled by components result in state changes in those components.
	client := etherscan.NewClient("test-key")
	m := New(client)

	// Example: input component handles character messages
	m.state = inputState
	m2, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	if m2.(Model).input.Value() != "a" {
		t.Errorf("expected input value 'a', got %q", m2.(Model).input.Value())
	}
}

func TestUpdate_BlockTransactionSelection(t *testing.T) {
	client := etherscan.NewClient("test-key")
	m := New(client)
	m2, _ := m.Update(blockMsg{block: &etherscan.Block{Hash: "0xblock", Number: "1", Transactions: []string{"0xa", "0xb"}}})

	// Keys that operate on a transaction must not panic on the block view.
	for _, r := range "rnp" {
		m2, _ = m2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if m2.(Model).state != resultState {
		t.Fatalf("expected to stay in resultState, got %v", m2.(Model).state)
	}

	m2, _ = m2.Update(tea.KeyMsg{Type: tea.KeyDown})
	m2, cmd := m2.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m2.(Model).state != resultState {
		t.Fatalf("enter on block view should not return to input, got %v", m2.(Model).state)
	}
	if cmd == nil {
		t.Fatal("expected a command from enter")
	}

	selected, ok := findMsg[block.SelectTxMsg](cmd)
	if !ok || selected.Hash != "0xb" {
		t.Fatalf("expected SelectTxMsg for 0xb, got %v", selected)
	}

	m3, _ := m2.Update(selected)
	if m3.(Model).state != loadingState {
		t.Errorf("expected loadingState after selecting a transaction, got %v", m3.(Model).state)
	}

	m4, _ := m2.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	if m4.(Model).state != inputState {
		t.Errorf("backspace on block view should return to input, got %v", m4.(Model).state)
	}
}

func TestUpdate_DecodeInputRequest(t *testing.T) {
	client := etherscan.NewClient("test-key")
	m := New(client)
	m2, _ := m.Update(txMsg{tx: &etherscan.Transaction{Hash: "0xabc", To: "0xtoken", Input: "0xa9059cbb"}})
	if !strings.Contains(m2.(Model).footer.Help(), "(v) decode input") {
		t.Error("footer should advertise the decode key when the tx has input data")
	}

	m2, cmd := m2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("v")})
	if cmd == nil {
		t.Fatal("expected decode request command")
	}
	req, ok := findMsg[transaction.DecodeRequestMsg](cmd)
	if !ok {
		t.Fatal("expected DecodeRequestMsg")
	}
	if _, cmd = m2.Update(req); cmd == nil {
		t.Error("root model should answer a decode request with a fetch command")
	}

	// Typing v in the search box must not reach the hidden transaction component.
	m3, _ := m2.Update(tea.KeyMsg{Type: tea.KeyEsc})
	_, cmd = m3.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("v")})
	if _, isReq := findMsg[transaction.DecodeRequestMsg](cmd); isReq {
		t.Error("decode request issued from the input screen")
	}
}

// findMsg runs cmd, descending into batches, and returns the first message of type T.
// Every command in a batch is executed, so tick commands block for their duration.
func findMsg[T any](cmd tea.Cmd) (T, bool) {
	var zero T
	if cmd == nil {
		return zero, false
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			if found, ok := findMsg[T](c); ok {
				return found, true
			}
		}
	case T:
		return msg, true
	}
	return zero, false
}
