package transaction

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/hella-labs/etherscan-tui-go/internal/abi"
	"github.com/hella-labs/etherscan-tui-go/internal/etherscan"
	"github.com/hella-labs/etherscan-tui-go/internal/tui/context"
	"github.com/hella-labs/etherscan-tui-go/internal/tui/theme"
)

func TestFormatGasFees(t *testing.T) {
	ctx := &context.ProgramContext{Theme: theme.DefaultTheme()}
	m := New(ctx, nil)

	tests := []struct {
		name     string
		tx       *etherscan.Transaction
		expected string
	}{
		{
			name: "All Fees Present",
			tx: &etherscan.Transaction{
				BaseFeePerGas:        "10",
				MaxFeePerGas:         "20",
				MaxPriorityFeePerGas: "2",
			},
			expected: "⛽ Base: 10 Gwei | Max: 20 Gwei | Max Priority: 2 Gwei",
		},
		{
			name: "Only Base Fee",
			tx: &etherscan.Transaction{
				BaseFeePerGas: "10",
			},
			expected: "⛽ Base: 10 Gwei | Max: n/a Gwei | Max Priority: n/a Gwei",
		},
		{
			name: "All Fees Empty",
			tx: &etherscan.Transaction{
				BaseFeePerGas:        "",
				MaxFeePerGas:         "",
				MaxPriorityFeePerGas: "",
			},
			expected: "n/a",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := m.formatGasFees(tt.tx)
			if result != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, result)
			}
		})
	}
}

func TestFormatStatus(t *testing.T) {
	ctx := &context.ProgramContext{Theme: theme.DefaultTheme()}
	m := New(ctx, nil)

	tests := []struct {
		name     string
		status   string
		expected string
	}{
		{"Success", "success", "✔ success"},
		{"Success Upper", "SUCCESS", "✔ success"},
		{"Failed", "failed", "✘ failed"},
		{"Pending", "pending", "⧖ Pending"},
		{"Dropped", "dropped", "↓ dropped"},
		{"Replaced", "replaced", "↺ replaced"},
		{"Unknown", "unknown", "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := m.formatStatus(tt.status)
			if result != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, result)
			}
		})
	}
}

func TestGetStatusStyle(t *testing.T) {
	ctx := &context.ProgramContext{Theme: theme.DefaultTheme()}
	m := New(ctx, nil)

	tests := []struct {
		name   string
		status string
	}{
		{"Success", "success"},
		{"Failed", "failed"},
		{"Pending", "pending"},
		{"Dropped", "dropped"},
		{"Replaced", "replaced"},
		{"Unknown", "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			style := m.getStatusStyle(tt.status)
			if style.GetForeground() == nil && tt.status != "unknown" {
				t.Errorf("style for %s has no foreground color", tt.status)
			}
		})
	}
}

func TestRenderTransaction(t *testing.T) {
	ctx := &context.ProgramContext{Theme: theme.DefaultTheme(), ScreenWidth: 100}
	tx := &etherscan.Transaction{
		Status:                "success",
		Hash:                  "0x123",
		Type:                  "2 (EIP-1559)",
		Timestamp:             "2024-02-20T20:12:48Z",
		BlockNumber:           "11",
		TransactionIndex:      "5",
		BlockTransactionCount: "100",
		Value:                 "0 ETH",
		Gas:                   "21000",
		GasUsed:               "21000",
		GasPrice:              "10 Gwei (0.00000001 ETH)",
		TransactionFee:        "0.00021 ETH",
		Confirmations:         "100",
		MaxFeePerGas:          "20",
		BaseFeePerGas:         "10",
		ToAccountType:         "EOA",
		Input:                 "0x" + strings.Repeat("6080604052348015", 40), // long input to trigger scrolling
	}
	m := New(ctx, tx)

	result := m.View()

	expectedSubstrings := []string{
		"Transaction Details",
		"✔ success",
		"0x123",
		"2 (EIP-1559)",
		"11",
		"(100 confirmations)",
		"21000",
		"(100.00%)",
		"EOA",
		"5/100",
		"11",
		"Input Data (Raw Hex)",
		"Scrollable:",
		"0000:",
		"60 80 60 40 52 34 80 15",
	}

	for _, sub := range expectedSubstrings {
		if !strings.Contains(result, sub) {
			t.Errorf("rendered output missing expected substring: %q", sub)
		}
	}
}

func TestRenderGasUsage(t *testing.T) {
	ctx := &context.ProgramContext{Theme: theme.DefaultTheme()}
	m := New(ctx, nil)

	tx := &etherscan.Transaction{Gas: "100000"}
	result := m.renderGasUsage(tx, "50000", lipgloss.NewStyle())
	if !strings.Contains(result, "(50.00%)") {
		t.Errorf("expected gas usage percentage '(50.00%%)', got %q", result)
	}

	tx.Gas = "0"
	result = m.renderGasUsage(tx, "50000", lipgloss.NewStyle())
	if strings.Contains(result, "%%") {
		t.Errorf("should not contain percentage when gas limit is 0, got %q", result)
	}
}

func TestRenderTimestamp(t *testing.T) {
	ctx := &context.ProgramContext{Theme: theme.DefaultTheme()}
	m := New(ctx, nil)
	style := lipgloss.NewStyle()

	valid := m.renderTimestamp("2024-02-20T20:12:48Z", style)
	if !strings.Contains(valid, "2024-02-20T20:12:48Z") {
		t.Errorf("valid timestamp should be rendered: %q", valid)
	}
	invalid := m.renderTimestamp("not-a-timestamp", style)
	if invalid != "not-a-timestamp" {
		t.Errorf("invalid timestamp = %q, want unchanged value", invalid)
	}
}

func TestRenderBlockNumber(t *testing.T) {
	ctx := &context.ProgramContext{Theme: theme.DefaultTheme()}
	m := New(ctx, nil)

	tx := &etherscan.Transaction{Confirmations: "10"}
	result := m.renderBlockNumber(tx, "100", lipgloss.NewStyle())
	if !strings.Contains(result, "(10 confirmations)") {
		t.Errorf("expected '(10 confirmations)', got %q", result)
	}

	tx.Confirmations = "Pending"
	result = m.renderBlockNumber(tx, "100", lipgloss.NewStyle())
	if !strings.Contains(result, "(Pending)") {
		t.Errorf("expected '(Pending)', got %q", result)
	}
}

func TestRenderTransactionEmptyInput(t *testing.T) {
	ctx := &context.ProgramContext{Theme: theme.DefaultTheme(), ScreenWidth: 100}
	tx := &etherscan.Transaction{
		Status: "success",
		Hash:   "0x7622cd85132825d32f0fc8a67498638ef4856d99575dca6e381cadea551b8ac1",
		Input:  "0x",
	}
	m := New(ctx, tx)

	result := m.View()

	expectedSubstrings := []string{
		"Transaction Details",
		"Input Data (Raw Hex)",
		"0x",
	}

	for _, sub := range expectedSubstrings {
		if !strings.Contains(result, sub) {
			t.Errorf("rendered output missing expected substring for empty input: %q", sub)
		}
	}
}

func TestRenderTransactionSmallScreen(t *testing.T) {
	ctx := &context.ProgramContext{Theme: theme.DefaultTheme(), ScreenWidth: 30}
	tx := &etherscan.Transaction{
		Status: "success",
		Input:  "0x" + strings.Repeat("6080604052348015", 40), // long input to trigger scrolling
	}
	m := New(ctx, tx)

	result := m.View()
	t.Logf("Small screen result:\n%s", result)

	expectedSubstrings := []string{
		"Transaction Details",
		"Input Data (Raw Hex)",
		"Scrollable:",
		"0000:",
		"60 80 60 40 52 34 80 15",
	}

	for _, sub := range expectedSubstrings {
		if !strings.Contains(result, sub) {
			t.Errorf("rendered output missing expected substring in small screen: %q", sub)
		}
	}
}

func TestUpdateProgramContext(t *testing.T) {
	ctx := &context.ProgramContext{Theme: theme.DefaultTheme(), ScreenWidth: 100}
	tx := &etherscan.Transaction{Input: "0x6080604052"}
	m := New(ctx, tx)

	next := &context.ProgramContext{Theme: theme.DefaultTheme(), ScreenWidth: 40}
	m.UpdateProgramContext(next)
	if m.ctx != next {
		t.Fatal("UpdateProgramContext did not update context")
	}
	if !strings.Contains(m.View(), "Transaction Details") {
		t.Error("transaction view should render after a context update")
	}
}

func TestCalculateWidths(t *testing.T) {
	ctx := &context.ProgramContext{Theme: theme.DefaultTheme()}
	m := Model{ctx: ctx}

	tests := []struct {
		name                 string
		screenWidth          int
		expectedDetailsWidth int
		expectedInputWidth   int
	}{
		{"Small screen", 70, 70, 0},
		{"Medium screen", 100, 60, 38}, // 100 * 0.6 = 60; 100 - 60 - 2 = 38
		{"Large screen", 200, 120, 78}, // 200 * 0.6 = 120; 200 - 120 - 2 = 78
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m.ctx.ScreenWidth = tt.screenWidth
			detailsWidth, inputWidth := m.calculateWidths()
			if detailsWidth != tt.expectedDetailsWidth {
				t.Errorf("expected details width %d, got %d", tt.expectedDetailsWidth, detailsWidth)
			}
			if inputWidth != tt.expectedInputWidth {
				t.Errorf("expected input width %d, got %d", tt.expectedInputWidth, inputWidth)
			}
		})
	}
}

func TestDecodeInputToggle(t *testing.T) {
	ctx := &context.ProgramContext{Theme: theme.DefaultTheme(), ScreenWidth: 200, ScreenHeight: 50}
	input := "0xa9059cbb" +
		"000000000000000000000000dac17f958d2ee523a2206206994597c13d831ec7" +
		"00000000000000000000000000000000000000000000000000000000000003e8"
	tx := &etherscan.Transaction{Hash: "0xabc", To: "0xtoken", Input: input}
	vKey := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("v")}

	t.Run("First toggle requests decoding", func(t *testing.T) {
		m := New(ctx, tx)
		if !strings.Contains(m.View(), "Input Data (Raw Hex)") || !strings.Contains(m.View(), "(v) view decoded") {
			t.Fatal("hex view should be the default")
		}

		m, cmd := m.Update(vKey)
		if cmd == nil {
			t.Fatal("expected a decode request")
		}
		req, ok := cmd().(DecodeRequestMsg)
		if !ok || req.Hash != "0xabc" || req.To != "0xtoken" || req.Input != input {
			t.Fatalf("unexpected request: %#v", req)
		}
		view := m.View()
		if !strings.Contains(view, "Input Data (Decoded)") || !strings.Contains(view, "Decoding input data") {
			t.Error("decoded view should show loading state")
		}
	})

	t.Run("Decoded call renders signature, MethodID and params", func(t *testing.T) {
		m, _ := New(ctx, tx).Update(vKey)
		m, _ = m.Update(DecodedMsg{Hash: "0xabc", Call: &abi.Call{
			MethodID:  "0xa9059cbb",
			Name:      "transfer",
			Signature: "transfer(address to, uint256 amount)",
			Params: []abi.Param{
				{Name: "to", Type: "address", Value: "0xdac17f958d2ee523a2206206994597c13d831ec7"},
				{Name: "amount", Type: "uint256", Value: "1000"},
			},
		}})
		view := m.View()
		for _, want := range []string{
			"Function:", "transfer(address to, uint256 amount)",
			"MethodID:", "0xa9059cbb",
			"#", "Name", "Type", "Data",
			"to", "address", "0xdac17f958d2ee523a2206206994597c13d831ec7",
			"amount", "uint256", "1000",
		} {
			if !strings.Contains(view, want) {
				t.Errorf("decoded view missing %q", want)
			}
		}

		// Toggling back shows hex again without a new request.
		m, cmd := m.Update(vKey)
		if cmd != nil || !strings.Contains(m.View(), "0000:") {
			t.Error("second toggle should return to hex without a request")
		}
		if _, cmd = m.Update(vKey); cmd != nil {
			t.Error("decoded result should be reused without a new request")
		}
	})

	t.Run("Unverified contract falls back to raw words", func(t *testing.T) {
		m, _ := New(ctx, tx).Update(vKey)
		m, _ = m.Update(DecodedMsg{Hash: "0xabc", Err: etherscan.ErrContractNotVerified})
		view := m.View()
		for _, want := range []string{"unknown", "not verified", "MethodID:", "0xa9059cbb", "[0]:", "[1]:", "03e8"} {
			if !strings.Contains(view, want) {
				t.Errorf("fallback view missing %q", want)
			}
		}
	})

	t.Run("Stale result is ignored", func(t *testing.T) {
		m, _ := New(ctx, tx).Update(vKey)
		m, _ = m.Update(DecodedMsg{Hash: "0xother", Err: etherscan.ErrContractNotVerified})
		if !strings.Contains(m.View(), "Decoding input data") {
			t.Error("result for another transaction should be ignored")
		}
	})

	t.Run("Contract creation is not requested", func(t *testing.T) {
		m, cmd := New(ctx, &etherscan.Transaction{Hash: "0xdeploy", Input: "0x6080604052"}).Update(vKey)
		if cmd != nil {
			t.Error("contract creation should not request decoding")
		}
		if !strings.Contains(m.View(), "contract creation") {
			t.Error("view should explain contract creation input")
		}
	})

	t.Run("No input ignores key", func(t *testing.T) {
		m := New(ctx, &etherscan.Transaction{Hash: "0x1", To: "0x2", Input: "0x"})
		if m.HasInputData() {
			t.Error("0x input has no data")
		}
		if _, cmd := m.Update(vKey); cmd != nil {
			t.Error("expected no request without input data")
		}
	})
}
