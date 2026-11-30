// Package transaction provides a component for displaying detailed information about an Ethereum transaction.
package transaction

import (
	"cmp"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/hella-labs/etherscan-tui-go/internal/abi"
	"github.com/hella-labs/etherscan-tui-go/internal/etherscan"
	"github.com/hella-labs/etherscan-tui-go/internal/tui/context"
)

// inputMode selects how the input data column is rendered.
type inputMode int

const (
	modeHex inputMode = iota
	modeDecoded
)

// decodeState tracks the lifecycle of decoding the input data.
type decodeState int

const (
	decodeIdle decodeState = iota
	decodeLoading
	decodeDone
)

// errContractCreation explains why the input of a contract creation cannot be decoded as a call.
var errContractCreation = errors.New("contract creation: input is deployment bytecode, not a function call")

// DecodeRequestMsg asks the parent to fetch the contract ABI and decode the transaction input.
// The parent answers with DecodedMsg.
type DecodeRequestMsg struct {
	Hash  etherscan.Hash
	To    etherscan.Address
	Input string
}

// DecodedMsg carries the result of decoding a transaction's input data.
type DecodedMsg struct {
	Hash etherscan.Hash
	Call *abi.Call
	Err  error
}

// KeyMap defines the key bindings of the transaction component.
type KeyMap struct {
	Decode key.Binding
}

// DefaultKeyMap returns the default transaction key bindings.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Decode: key.NewBinding(key.WithKeys("v", "V"), key.WithHelp("v", "decode input")),
	}
}

// Model represents the transaction details component state.
type Model struct {
	ctx      *context.ProgramContext
	tx       *etherscan.Transaction
	viewport viewport.Model
	keys     KeyMap

	mode      inputMode
	decode    decodeState
	call      *abi.Call // set when decoding succeeded
	decodeErr error     // set when decoding failed
}

// New creates a new transaction component with the given context and transaction data.
func New(ctx *context.ProgramContext, tx *etherscan.Transaction) Model {
	m := Model{
		ctx:  ctx,
		tx:   tx,
		keys: DefaultKeyMap(),
	}

	if m.HasInputData() {
		m.viewport = viewport.New(0, 0)
		m.refreshContent()
	}

	return m
}

// HasInputData reports whether the transaction carries calldata that can be viewed and decoded.
func (m Model) HasInputData() bool {
	return m.tx != nil && m.tx.Input != "" && m.tx.Input != "0x"
}

// Update handles the decode toggle, decode results and viewport scrolling.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if key.Matches(msg, m.keys.Decode) && m.HasInputData() {
			return m.toggleDecode()
		}
	case DecodedMsg:
		if m.tx == nil || msg.Hash != m.tx.Hash {
			return m, nil // stale result for a different transaction
		}
		m.decode = decodeDone
		m.call, m.decodeErr = msg.Call, msg.Err
		m.refreshContent()
		return m, nil
	}

	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)
	return m, cmd
}

// toggleDecode switches between raw hex and decoded input, requesting decoding the first time.
func (m Model) toggleDecode() (Model, tea.Cmd) {
	var cmd tea.Cmd
	if m.mode == modeDecoded {
		m.mode = modeHex
	} else {
		m.mode = modeDecoded
		if m.decode == decodeIdle {
			if m.tx.To == "" {
				m.decode, m.decodeErr = decodeDone, errContractCreation
			} else {
				m.decode = decodeLoading
				req := DecodeRequestMsg{Hash: m.tx.Hash, To: m.tx.To, Input: m.tx.Input}
				cmd = func() tea.Msg { return req }
			}
		}
	}
	m.refreshContent()
	m.viewport.GotoTop()
	return m, cmd
}

// refreshContent re-renders the viewport content for the current mode and width.
func (m *Model) refreshContent() {
	if !m.HasInputData() {
		return
	}
	if m.mode == modeHex {
		m.viewport.SetContent(m.renderInputHex(m.tx.Input))
		return
	}
	_, inputWidth := m.calculateWidths()
	m.viewport.SetContent(m.renderDecoded(inputWidth))
}

// UpdateProgramContext updates the transaction component's reference to the global program context.
func (m *Model) UpdateProgramContext(ctx *context.ProgramContext) {
	m.ctx = ctx
	m.refreshContent() // decoded content wraps to the column width
}

// View renders the transaction details and input data as a string.
func (m Model) View() string {
	if m.tx == nil {
		return ""
	}

	detailsWidth, inputWidth := m.calculateWidths()

	if inputWidth == 0 {
		// Vertical layout for small screens
		details := m.renderDetails(detailsWidth)
		input := m.renderInputData(detailsWidth)
		if input == "" {
			return details
		}
		return details + "\n\n" + input
	}

	details := m.renderDetails(detailsWidth)
	input := m.renderInputData(inputWidth)

	if input == "" {
		return details
	}

	detailsStyle := lipgloss.NewStyle().Width(detailsWidth).PaddingRight(2)
	inputStyle := lipgloss.NewStyle().Width(inputWidth)

	return lipgloss.JoinHorizontal(lipgloss.Top,
		detailsStyle.Render(details),
		inputStyle.Render(input),
	)
}

func (m Model) calculateWidths() (int, int) {
	if m.ctx.ScreenWidth > 0 && m.ctx.ScreenWidth < 80 {
		return m.ctx.ScreenWidth, 0 // Vertical layout signal: return full width and 0 for input
	}

	// 60% Transaction Details, 40% Input Data
	detailsWidth := int(float64(m.ctx.ScreenWidth) * 0.6)
	if detailsWidth == 0 {
		detailsWidth = 60 // fallback
	}
	inputWidth := m.ctx.ScreenWidth - detailsWidth

	return detailsWidth, inputWidth - 2
}

func (m Model) renderDetails(width int) string {
	var b strings.Builder
	b.WriteString(m.ctx.Theme.Title.Render("Transaction Details") + "\n")

	sepWidth := max(20, width-2)
	b.WriteString(m.ctx.Theme.Purple.Render(strings.Repeat("─", sepWidth)) + "\n\n")

	labelStyle := m.ctx.Theme.Label.Copy().Width(min(18, width-10))

	items := []struct {
		label string
		value string
		style lipgloss.Style
	}{
		{"Status", m.formatStatus(m.tx.Status), m.getStatusStyle(m.tx.Status)},
		{"Hash", string(m.tx.Hash), m.ctx.Theme.Value},
		{"Type", m.tx.Type, m.ctx.Theme.Value},
		{"Timestamp", m.tx.Timestamp, m.ctx.Theme.Value},
		{"Block Number", m.tx.BlockNumber, m.ctx.Theme.Value},
		{"From", string(m.tx.From), m.ctx.Theme.Value},
		{"To", string(m.tx.To), m.ctx.Theme.Value},
		{"Value", m.tx.Value, m.ctx.Theme.Value},
		{"Gas Limit", m.tx.Gas, m.ctx.Theme.Value},
		{"Gas Usage", m.tx.GasUsed, m.ctx.Theme.Value},
		{"Gas Price", m.tx.GasPrice, m.ctx.Theme.Value},
		{"Transaction Fee", m.tx.TransactionFee, m.ctx.Theme.Value},
		{"Savings", m.tx.Savings, m.ctx.Theme.Savings},
		{"Burnt Fees", m.tx.BurntFees, m.ctx.Theme.Value},
		{"Gas Fees", m.formatGasFees(m.tx), m.ctx.Theme.Value},
		{"Nonce", m.tx.Nonce, m.ctx.Theme.Value},
		{"Tx Index", m.tx.TransactionIndex, m.ctx.Theme.Value},
	}

	for _, item := range items {
		if item.value == "" {
			item.value = "n/a"
		}

		var renderedValue string
		switch {
		case item.label == "Status":
			statusBox := item.style.Render(item.value)
			b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, labelStyle.Render(item.label+":"), " ", statusBox) + "\n")
			continue
		case item.label == "Gas Price" && strings.Contains(item.value, "("):
			parts := strings.Split(item.value, " (")
			gwei := parts[0]
			eth := "(" + parts[1]
			renderedValue = item.style.Render(gwei) + " " + m.ctx.Theme.LightGray.Render(eth)
		case item.label == "Block Number" && m.tx.Confirmations != "":
			renderedValue = m.renderBlockNumber(m.tx, item.value, item.style)
		case item.label == "Timestamp" && item.value != "n/a":
			renderedValue = m.renderTimestamp(item.value, item.style)
		case item.label == "Gas Usage" && item.value != "n/a" && m.tx.Gas != "" && m.tx.Gas != "n/a":
			renderedValue = m.renderGasUsage(m.tx, item.value, item.style)
		case item.label == "To" && m.tx.ToAccountType != "":
			renderedValue = item.style.Render(item.value) + " " + m.ctx.Theme.DarkGray.Render(fmt.Sprintf("(%s)", m.tx.ToAccountType))
		case item.label == "Tx Index":
			val := item.value
			if m.tx.BlockTransactionCount != "" {
				val = fmt.Sprintf("%s/%s", item.value, m.tx.BlockTransactionCount)
			}
			renderedValue = item.style.Render(val) + " " + m.ctx.Theme.DarkGray.Render(fmt.Sprintf("(of block: %s)", m.tx.BlockNumber))
		default:
			renderedValue = item.style.Render(item.value)
		}

		b.WriteString(labelStyle.Render(item.label+":") + " " + renderedValue + "\n")
	}

	return b.String()
}

func (m Model) renderInputData(width int) string {
	if m.tx.Input == "" {
		return ""
	}

	var b strings.Builder
	title, hint := "Input Data (Raw Hex)", "(v) view decoded"
	if m.mode == modeDecoded {
		title, hint = "Input Data (Decoded)", "(v) view raw hex"
	}
	if m.HasInputData() {
		// Keep the hint on the title line so the separator aligns with the details column.
		title = lipgloss.JoinHorizontal(lipgloss.Top, m.ctx.Theme.Title.Render(title), "  ", m.ctx.Theme.DarkGray.Render(hint))
	} else {
		title = m.ctx.Theme.Title.Render(title)
	}
	b.WriteString(title + "\n")

	sepWidth := max(20, width)
	b.WriteString(m.ctx.Theme.Purple.Render(strings.Repeat("─", sepWidth)) + "\n\n")

	if m.tx.Input == "0x" {
		b.WriteString(m.ctx.Theme.Value.Render("0x") + "\n")
		return b.String()
	}

	// For non-empty input, use the viewport
	// Calculate height based on screen height or some reasonable limit
	height := 10 // default
	if m.ctx.ScreenHeight > 20 {
		height = m.ctx.ScreenHeight - 15 // Leave space for header/footer and details
	}
	if height < 5 {
		height = 5
	}

	m.viewport.Width = width
	m.viewport.Height = height

	// Indicators for scrolling
	var indicators string
	if m.viewport.AtTop() && m.viewport.AtBottom() {
		// All content fits, no indicators needed
		_ = 0
	} else {
		if !m.viewport.AtTop() {
			indicators += " ↑"
		}
		if !m.viewport.AtBottom() {
			indicators += " ↓"
		}
		b.WriteString(m.ctx.Theme.DarkGray.Render("Scrollable:"+indicators) + "\n")
	}

	b.WriteString(m.viewport.View())

	return b.String()
}

// decodedColumnGap is the spacing between columns of the decoded parameter table.
const decodedColumnGap = "  "

// renderDecoded renders the decoded function call, or the MethodID and raw 32-byte words
// with the reason decoding was not possible.
func (m Model) renderDecoded(width int) string {
	width = max(20, width)
	theme := m.ctx.Theme
	labelStyle := theme.Label.Width(len("Function: "))
	valueWidth := width - len("Function: ")

	field := func(label, value string) string {
		return lipgloss.JoinHorizontal(lipgloss.Top,
			labelStyle.Render(label+":"),
			theme.Value.Width(valueWidth).Render(value),
		)
	}

	switch {
	case m.decode == decodeLoading:
		return theme.LightGray.Render("Decoding input data…")
	case m.call != nil:
		return lipgloss.JoinVertical(lipgloss.Left,
			field("Function", m.call.Signature),
			"",
			field("MethodID", m.call.MethodID),
			"",
			m.renderParams(m.call.Params, width),
		)
	}

	reason := theme.LightGray.Width(width).Render("Could not decode: " + m.decodeErr.Error())
	raw, err := abi.Split(m.tx.Input)
	if errors.Is(m.decodeErr, errContractCreation) || err != nil {
		return reason
	}

	rows := []string{field("Function", "unknown"), reason, "", field("MethodID", raw.MethodID)}
	indexWidth := len(fmt.Sprintf("[%d]: ", len(raw.Words)-1))
	for i, w := range raw.Words {
		rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top,
			theme.DarkGray.Width(indexWidth).Render(fmt.Sprintf("[%d]:", i)),
			theme.Value.Width(max(10, width-indexWidth)).Render(w),
		))
	}
	return lipgloss.JoinVertical(lipgloss.Left, rows...)
}

// renderParams renders decoded parameters as a "# / Name / Type / Data" table, wrapping long data.
func (m Model) renderParams(params []abi.Param, width int) string {
	theme := m.ctx.Theme
	if len(params) == 0 {
		return theme.LightGray.Render("No parameters")
	}

	idxW := max(len("#"), len(strconv.Itoa(len(params)-1)))
	nameW, typeW := len("Name"), len("Type")
	for _, p := range params {
		nameW = max(nameW, len(p.Name))
		typeW = max(typeW, len(p.Type))
	}
	// Cap name and type so the data column keeps most of the width.
	nameW, typeW = min(nameW, width/4), min(typeW, width/4)
	dataW := max(10, width-idxW-nameW-typeW-3*len(decodedColumnGap))

	row := func(header bool, idx, name, typ, data string) string {
		idxStyle, nameStyle, typeStyle, dataStyle := theme.DarkGray, theme.Value, theme.LightGray, theme.Value
		if header {
			idxStyle, nameStyle, typeStyle, dataStyle = theme.Label, theme.Label, theme.Label, theme.Label
		}
		return lipgloss.JoinHorizontal(lipgloss.Top,
			idxStyle.Width(idxW).Render(idx), decodedColumnGap,
			nameStyle.Width(nameW).Render(name), decodedColumnGap,
			typeStyle.Width(typeW).Render(typ), decodedColumnGap,
			dataStyle.Width(dataW).Render(data),
		)
	}

	rows := []string{row(true, "#", "Name", "Type", "Data")}
	for i, p := range params {
		rows = append(rows, row(false, strconv.Itoa(i), p.Name, p.Type, p.Value))
	}
	return lipgloss.JoinVertical(lipgloss.Left, rows...)
}

func (m Model) renderInputHex(hexInput string) string {
	var b strings.Builder
	// Remove 0x prefix for formatting
	input := strings.TrimPrefix(hexInput, "0x")

	// Format as a grid: 16 bytes (32 chars) per row
	// Example: 0000: 60 80 60 40 52 34 80 15 61 00 10 57 60 00 80 fd
	for i := 0; i < len(input); i += 32 {
		end := i + 32
		if end > len(input) {
			end = len(input)
		}
		row := input[i:end]

		// Offset
		b.WriteString(m.ctx.Theme.DarkGray.Render(fmt.Sprintf("%04x: ", i/2)))

		// Hex bytes
		for j := 0; j < len(row); j += 2 {
			byteEnd := j + 2
			if byteEnd > len(row) {
				byteEnd = len(row)
			}
			b.WriteString(m.ctx.Theme.Value.Render(row[j:byteEnd]) + " ")
		}

		// Pad short rows
		if len(row) < 32 {
			padding := (32 - len(row)) / 2
			b.WriteString(strings.Repeat("   ", padding))
		}

		b.WriteString("\n")
	}
	return b.String()
}

func (m Model) formatGasFees(tx *etherscan.Transaction) string {
	if tx.MaxFeePerGas == "" && tx.MaxPriorityFeePerGas == "" && tx.BaseFeePerGas == "" {
		return "n/a"
	}

	base := cmp.Or(tx.BaseFeePerGas, "n/a")
	maxFee := cmp.Or(tx.MaxFeePerGas, "n/a")
	priority := cmp.Or(tx.MaxPriorityFeePerGas, "n/a")

	return fmt.Sprintf("⛽ Base: %s Gwei | Max: %s Gwei | Max Priority: %s Gwei", base, maxFee, priority)
}

func (m Model) formatStatus(status string) string {
	switch strings.ToLower(status) {
	case "success":
		return "✔ success"
	case "failed":
		return "✘ failed"
	case "pending":
		return "⧖ Pending"
	case "dropped":
		return "↓ dropped"
	case "replaced":
		return "↺ replaced"
	default:
		return status
	}
}

func (m Model) getStatusStyle(status string) lipgloss.Style {
	switch strings.ToLower(status) {
	case "success":
		return m.ctx.Theme.Success
	case "failed":
		return m.ctx.Theme.Failed
	case "pending":
		return m.ctx.Theme.Pending
	case "dropped", "replaced":
		return m.ctx.Theme.Dropped
	default:
		return m.ctx.Theme.Value
	}
}

func (m Model) renderGasUsage(tx *etherscan.Transaction, value string, style lipgloss.Style) string {
	var gasUsed, gasLimit float64
	if _, err := fmt.Sscan(value, &gasUsed); err == nil {
		if _, err := fmt.Sscan(tx.Gas, &gasLimit); err == nil && gasLimit > 0 {
			percentage := (gasUsed / gasLimit) * 100
			return style.Render(value) + " " + m.ctx.Theme.DarkGray.Render(fmt.Sprintf("(%.2f%%)", percentage))
		}
	}
	return style.Render(value)
}

func (m Model) renderBlockNumber(tx *etherscan.Transaction, value string, style lipgloss.Style) string {
	var confText string
	if _, err := fmt.Sscan(tx.Confirmations, new(int)); err == nil {
		confText = fmt.Sprintf(" (%s confirmations)", tx.Confirmations)
	} else {
		confText = fmt.Sprintf(" (%s)", tx.Confirmations)
	}
	return style.Render(value) + " " + m.ctx.Theme.DarkGray.Render(confText)
}

func (m Model) renderTimestamp(value string, style lipgloss.Style) string {
	t, err := time.Parse(time.RFC3339, value)
	if err == nil {
		agoStr := " (" + etherscan.FormatAge(time.Since(t)) + ")"
		return style.Render(value) + " " + m.ctx.Theme.DarkGray.Render(agoStr)
	}
	return style.Render(value)
}
