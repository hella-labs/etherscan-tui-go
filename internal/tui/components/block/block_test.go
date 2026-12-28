package block

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/hella-labs/etherscan-tui-go/internal/etherscan"
	"github.com/hella-labs/etherscan-tui-go/internal/tui/context"
	"github.com/hella-labs/etherscan-tui-go/internal/tui/theme"
)

func TestTruncate(t *testing.T) {
	tests := []struct {
		input  string
		maxLen int
		want   string
	}{
		{"short", 10, "short"},
		{"long text", 4, "lon…"},
		{"", 4, ""},
	}
	for _, tt := range tests {
		if got := truncate(tt.input, tt.maxLen); got != tt.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", tt.input, tt.maxLen, got, tt.want)
		}
	}
}

func TestBlock(t *testing.T) {
	ctx := &context.ProgramContext{
		Theme: theme.DefaultTheme(),
	}

	mockBlock := &etherscan.Block{
		Hash:          "0x123",
		Number:        "100",
		Timestamp:     "2023-01-01T00:00:00Z",
		BaseFeePerGas: "0x2540be400",
		FeeRecipient:  "0xabc",
		Status:        "Finalized",
		Transactions:  []string{"tx1", "tx2"},
		Slot:          "10",
		Epoch:         "1",
		BlockReward:   "0xde0b6b3a7640000",
		Size:          "1024",
		GasUsed:       "500000",
		GasLimit:      "1000000",
		ExtraData:     "0x1234",
		BurntFees:     "1 ETH",
		ParentHash:    "0xparent",
	}

	t.Run("New", func(t *testing.T) {
		m := New(ctx, mockBlock)
		if m.ctx != ctx {
			t.Error("context not set correctly")
		}
		if m.block != mockBlock {
			t.Error("block not set correctly")
		}
	})

	t.Run("Update", func(t *testing.T) {
		m := New(ctx, mockBlock)
		updated, cmd := m.Update(nil)
		if updated.cursor != m.cursor || updated.offset != m.offset {
			t.Error("expected no state change in Update")
		}
		if cmd != nil {
			t.Error("expected no command in Update")
		}
	})

	t.Run("UpdateProgramContext", func(t *testing.T) {
		m := New(ctx, mockBlock)
		newCtx := &context.ProgramContext{ScreenWidth: 50}
		m.UpdateProgramContext(newCtx)
		if m.ctx != newCtx {
			t.Error("context not updated correctly")
		}
	})

	t.Run("View - With Block", func(t *testing.T) {
		m := New(ctx, mockBlock)
		view := m.View()
		if !strings.Contains(view, "Block Details") {
			t.Error("view should contain 'Block Details'")
		}
		if !strings.Contains(view, "Block Header Hash") {
			t.Error("view should contain 'Block Header Hash'")
		}
		if !strings.Contains(view, "0x123") {
			t.Error("view should contain hash value")
		}
		if !strings.Contains(view, "100") {
			t.Error("view should contain block number")
		}
		if !strings.Contains(view, "Base Fee Per Gas") || !strings.Contains(view, "0.00000001 ETH") || !strings.Contains(view, "(10 Gwei)") {
			t.Error("view should contain base fee per gas and gwei")
		}
		if !strings.Contains(view, "2") { // Number of transactions
			t.Error("view should contain transaction count")
		}
		if !strings.Contains(view, "Slot 10, Epoch 1") {
			t.Error("view should contain slot and epoch")
		}
		if !strings.Contains(view, "Block Reward") {
			t.Error("view should contain 'Block Reward'")
		}
		if !strings.Contains(view, "♦ 1 ETH") {
			t.Error("view should contain block reward value")
		}
		if !strings.Contains(view, "1024 bytes") {
			t.Error("view should contain size")
		}
		if !strings.Contains(view, "Gas Limit") || !strings.Contains(view, "1000000") {
			t.Error("view should contain gas limit")
		}
		if !strings.Contains(view, "Gas Used") || !strings.Contains(view, "500000 (50.00%)") {
			t.Error("view should contain gas used and percentage")
		}
		if !strings.Contains(view, "Parent Hash") || !strings.Contains(view, "0xparent") {
			t.Error("view should contain parent hash")
		}
		if !strings.Contains(view, "Extra Data") || !strings.Contains(view, "0x1234") {
			t.Error("view should contain extra data")
		}
		if !strings.Contains(view, "Burnt Fees") || !strings.Contains(view, "1 ETH") {
			t.Error("view should contain burnt fees")
		}
		if !strings.Contains(view, "2023-01-01T00:00:00Z (") || !strings.Contains(view, "s ago)") {
			t.Error("view should contain timestamp with elapsed time")
		}
	})

	t.Run("View - Empty Burnt Fees", func(t *testing.T) {
		blockWithNoBurntFees := &etherscan.Block{
			Hash:      "0x123",
			Number:    "100",
			Timestamp: "2023-01-01T00:00:00Z",
		}
		m := New(ctx, blockWithNoBurntFees)
		view := m.View()
		if !strings.Contains(view, "Burnt Fees") || !strings.Contains(view, "0") {
			t.Error("view should contain burnt fees with value 0")
		}
	})

	t.Run("View - Nil Block", func(t *testing.T) {
		m := New(ctx, nil)
		view := m.View()
		if view != "" {
			t.Error("view should be empty for nil block")
		}
	})

	t.Run("View - Extra Data", func(t *testing.T) {
		blockWithExtraData := &etherscan.Block{
			Hash:      "0x123",
			Number:    "100",
			ExtraData: "0x48656c6c6f", // "Hello"
		}
		m := New(ctx, blockWithExtraData)
		view := m.View()
		if !strings.Contains(view, "Hello") || !strings.Contains(view, "0x48656c6c6f") {
			t.Error("view should contain decoded extra data and raw hex")
		}
	})
}

func TestBlockTransactionsColumn(t *testing.T) {
	txs := make([]string, 30)
	for i := range txs {
		txs[i] = fmt.Sprintf("0xtx%02d", i)
	}
	b := &etherscan.Block{Hash: "0xblockhash", Number: "100", Transactions: txs}

	t.Run("Horizontal 50/50", func(t *testing.T) {
		ctx := &context.ProgramContext{Theme: theme.DefaultTheme(), ScreenWidth: 160, ScreenHeight: 40}
		view := New(ctx, b).View()
		if !strings.Contains(view, "Transactions (30)") {
			t.Error("view should contain transactions title with count")
		}
		lines := strings.Split(view, "\n")
		var detailsLine, txLine string
		for _, l := range lines {
			if strings.Contains(l, "Block Details") {
				detailsLine = l
			}
			if strings.Contains(l, "0xtx00") {
				txLine = l
			}
		}
		if !strings.Contains(detailsLine, "Transactions (30)") {
			t.Error("transactions column should be beside block details")
		}
		if txLine == "" {
			t.Fatal("first transaction hash should be listed")
		}
		col := strings.Index(detailsLine, "Transactions (30)")
		if got := lipgloss.Width(detailsLine[:col]); got != 80 {
			t.Errorf("right column should start at 50%% width (80), got %d", got)
		}
		if !strings.Contains(view, "0xtx24") || strings.Contains(view, "0xtx25") {
			t.Error("list should be truncated to the available height")
		}
		if !strings.Contains(view, "↓ 5 more") {
			t.Error("view should show remaining transaction count")
		}
	})

	t.Run("Vertical on narrow screens", func(t *testing.T) {
		ctx := &context.ProgramContext{Theme: theme.DefaultTheme(), ScreenWidth: 100}
		view := New(ctx, b).View()
		if strings.Index(view, "Transactions (30)") < strings.Index(view, "Extra Data") {
			t.Error("transactions should be stacked below details on narrow screens")
		}
	})

	t.Run("Empty", func(t *testing.T) {
		ctx := &context.ProgramContext{Theme: theme.DefaultTheme(), ScreenWidth: 160}
		view := New(ctx, &etherscan.Block{Hash: "0x1"}).View()
		if !strings.Contains(view, "No transactions in this block") {
			t.Error("view should show empty state")
		}
	})
}

func keyPress(k string) tea.KeyMsg {
	switch k {
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "pgdown":
		return tea.KeyMsg{Type: tea.KeyPgDown}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	}
}

func TestBlockTransactionNavigation(t *testing.T) {
	txs := make([]string, 30)
	for i := range txs {
		txs[i] = fmt.Sprintf("0xtx%02d", i)
	}
	ctx := &context.ProgramContext{Theme: theme.DefaultTheme(), ScreenWidth: 160, ScreenHeight: 25} // page = 10
	b := &etherscan.Block{Hash: "0xblockhash", Number: "100", Transactions: txs}

	press := func(m Model, keys ...string) Model {
		for _, k := range keys {
			m, _ = m.Update(keyPress(k))
		}
		return m
	}

	t.Run("Cursor clamps at bounds", func(t *testing.T) {
		m := press(New(ctx, b), "up")
		if m.Selected() != 0 {
			t.Errorf("expected cursor 0, got %d", m.Selected())
		}
		m = press(m, "G", "down")
		if m.Selected() != 29 {
			t.Errorf("expected cursor 29, got %d", m.Selected())
		}
		m = press(m, "g")
		if m.Selected() != 0 {
			t.Errorf("expected cursor 0 after home, got %d", m.Selected())
		}
	})

	t.Run("j/k and paging", func(t *testing.T) {
		m := press(New(ctx, b), "j", "j", "k")
		if m.Selected() != 1 {
			t.Errorf("expected cursor 1, got %d", m.Selected())
		}
		m = press(m, "pgdown")
		if m.Selected() != 11 {
			t.Errorf("expected cursor 11 after page down, got %d", m.Selected())
		}
	})

	t.Run("Window scrolls with cursor", func(t *testing.T) {
		m := press(New(ctx, b), "pgdown", "pgdown") // cursor 20, window 11..20
		view := m.View()
		if strings.Contains(view, "0xtx10") || !strings.Contains(view, "0xtx11") || !strings.Contains(view, "0xtx20") || strings.Contains(view, "0xtx21") {
			t.Error("visible window should be transactions 11..20")
		}
		if !strings.Contains(view, "↑ 11 more") || !strings.Contains(view, "↓ 9 more") {
			t.Error("view should show scroll indicators above and below")
		}
		if !strings.Contains(view, "› 20 0xtx20") {
			t.Error("selected transaction should be marked")
		}
	})

	t.Run("Enter emits SelectTxMsg", func(t *testing.T) {
		m := press(New(ctx, b), "down", "down")
		_, cmd := m.Update(keyPress("enter"))
		if cmd == nil {
			t.Fatal("expected a command on enter")
		}
		msg, ok := cmd().(SelectTxMsg)
		if !ok || msg.Hash != "0xtx02" {
			t.Errorf("expected SelectTxMsg for 0xtx02, got %#v", msg)
		}
	})

	t.Run("Empty block ignores keys", func(t *testing.T) {
		m := New(ctx, &etherscan.Block{Hash: "0x1"})
		if _, cmd := m.Update(keyPress("enter")); cmd != nil {
			t.Error("expected no command for empty block")
		}
	})
}
