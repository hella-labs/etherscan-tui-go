// Package block provides a component for displaying detailed information about an Ethereum block...
package block

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/hella-labs/etherscan-tui-go/internal/etherscan"
	"github.com/hella-labs/etherscan-tui-go/internal/tui/context"
)

// Model represents the block details component state.
type Model struct {
	ctx    *context.ProgramContext
	block  *etherscan.Block
	keys   KeyMap
	cursor int // index of the selected transaction
	offset int // index of the first visible transaction
}

// KeyMap defines the key bindings for navigating the transaction list.
type KeyMap struct {
	Up     key.Binding
	Down   key.Binding
	PgUp   key.Binding
	PgDown key.Binding
	Home   key.Binding
	End    key.Binding
	Select key.Binding
}

// DefaultKeyMap returns the default transaction list key bindings.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Up:     key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
		Down:   key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
		PgUp:   key.NewBinding(key.WithKeys("pgup"), key.WithHelp("pgup", "page up")),
		PgDown: key.NewBinding(key.WithKeys("pgdown"), key.WithHelp("pgdn", "page down")),
		Home:   key.NewBinding(key.WithKeys("home", "g"), key.WithHelp("g", "first")),
		End:    key.NewBinding(key.WithKeys("end", "G"), key.WithHelp("G", "last")),
		Select: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open tx")),
	}
}

// SelectTxMsg is emitted when the user opens a transaction from the block's transaction list.
type SelectTxMsg struct {
	Hash etherscan.Hash
}

// New creates a new block component with the given context and block data.
func New(ctx *context.ProgramContext, block *etherscan.Block) Model {
	return Model{
		ctx:   ctx,
		block: block,
		keys:  DefaultKeyMap(),
	}
}

// Selected returns the index of the currently selected transaction.
func (m Model) Selected() int {
	return m.cursor
}

// Update handles navigation of the transaction list and emits SelectTxMsg on selection.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok || m.block == nil || len(m.block.Transactions) == 0 {
		return m, nil
	}

	last := len(m.block.Transactions) - 1
	page := m.listHeight()

	switch {
	case key.Matches(keyMsg, m.keys.Up):
		m.cursor--
	case key.Matches(keyMsg, m.keys.Down):
		m.cursor++
	case key.Matches(keyMsg, m.keys.PgUp):
		m.cursor -= page
	case key.Matches(keyMsg, m.keys.PgDown):
		m.cursor += page
	case key.Matches(keyMsg, m.keys.Home):
		m.cursor = 0
	case key.Matches(keyMsg, m.keys.End):
		m.cursor = last
	case key.Matches(keyMsg, m.keys.Select):
		hash := etherscan.Hash(m.block.Transactions[m.cursor])
		return m, func() tea.Msg { return SelectTxMsg{Hash: hash} }
	default:
		return m, nil
	}

	m.cursor = max(0, min(m.cursor, last))
	// Keep the cursor inside the visible window.
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+page {
		m.offset = m.cursor - page + 1
	}
	return m, nil
}

// UpdateProgramContext updates the block component's reference to the global program context.
func (m *Model) UpdateProgramContext(ctx *context.ProgramContext) {
	m.ctx = ctx
}

const (
	// minHorizontalWidth is the screen width below which columns stack vertically.
	minHorizontalWidth = 120
	// fallbackWidth is used before the terminal size is known.
	fallbackWidth = 80
	// columnGap is the spacing between the two columns.
	columnGap = 2
	// reservedHeight is the vertical space reserved for header, footer and titles.
	reservedHeight = 15
	// defaultListHeight is the number of transactions shown when the height is unknown or small.
	defaultListHeight = 10
)

// View renders the block details and its transactions as a 50/50 two-column layout.
func (m Model) View() string {
	if m.block == nil {
		return ""
	}

	width := m.calculateWidth()
	if width < minHorizontalWidth {
		return lipgloss.JoinVertical(lipgloss.Left,
			m.renderDetails(width),
			m.renderTransactions(width),
		)
	}

	leftWidth := width / 2
	rightWidth := width - leftWidth - columnGap

	leftStyle := lipgloss.NewStyle().Width(leftWidth).PaddingRight(columnGap)
	rightStyle := lipgloss.NewStyle().Width(rightWidth)

	return lipgloss.JoinHorizontal(lipgloss.Top,
		leftStyle.Render(m.renderDetails(leftWidth-columnGap)),
		rightStyle.Render(m.renderTransactions(rightWidth)),
	)
}

func (m Model) calculateWidth() int {
	if m.ctx.ScreenWidth == 0 {
		return fallbackWidth
	}
	return m.ctx.ScreenWidth
}

func (m Model) listHeight() int {
	return max(defaultListHeight, m.ctx.ScreenHeight-reservedHeight)
}

// renderTransactions lists the transaction hashes contained in the block as a scrollable,
// selectable list sized to the available height.
func (m Model) renderTransactions(width int) string {
	var b strings.Builder
	txs := m.block.Transactions
	b.WriteString(m.ctx.Theme.Title.Render(fmt.Sprintf("Transactions (%d)", len(txs))) + "\n")

	sepWidth := max(20, width-2)
	b.WriteString(m.ctx.Theme.Purple.Render(strings.Repeat("─", sepWidth)) + "\n\n")

	if len(txs) == 0 {
		b.WriteString(m.ctx.Theme.DarkGray.Render("No transactions in this block") + "\n")
		return b.String()
	}

	// Clamp the window in case the terminal grew or shrank since the last Update.
	page := m.listHeight()
	offset := max(0, min(m.offset, len(txs)-page))
	end := min(len(txs), offset+page)

	if offset > 0 {
		b.WriteString(m.ctx.Theme.LightGray.Render(fmt.Sprintf("↑ %d more", offset)) + "\n")
	}

	indexWidth := len(fmt.Sprintf("%d", len(txs)))
	hashWidth := max(10, width-indexWidth-4)

	for i := offset; i < end; i++ {
		index := fmt.Sprintf("%*d", indexWidth, i)
		hash := truncate(txs[i], hashWidth)
		if i == m.cursor {
			b.WriteString(m.ctx.Theme.Active.Render("› "+index+" "+hash) + "\n")
			continue
		}
		b.WriteString("  " + m.ctx.Theme.DarkGray.Render(index) + " " + m.ctx.Theme.Value.Render(hash) + "\n")
	}

	if remaining := len(txs) - end; remaining > 0 {
		b.WriteString(m.ctx.Theme.LightGray.Render(fmt.Sprintf("↓ %d more", remaining)) + "\n")
	}

	return b.String()
}

// truncate shortens s to at most width runes, replacing the tail with an ellipsis.
func truncate(s string, width int) string {
	r := []rune(s)
	if len(r) <= width {
		return s
	}
	return string(r[:width-1]) + "…"
}

func (m Model) renderDetails(width int) string {
	var b strings.Builder
	b.WriteString(m.ctx.Theme.Title.Render("Block Details") + "\n")

	sepWidth := max(20, width-2)
	b.WriteString(m.ctx.Theme.Purple.Render(strings.Repeat("─", sepWidth)) + "\n\n")

	labelStyle := m.ctx.Theme.Label.Copy().Width(min(18, width-10))

	var items []struct {
		label string
		value string
	}

	items = append(items, struct {
		label string
		value string
	}{"Block Header Hash", m.block.Hash})

	items = append(items, struct {
		label string
		value string
	}{"Parent Hash", m.block.ParentHash})

	items = append(items, struct {
		label string
		value string
	}{"Number", m.block.Number})

	timestampValue := m.block.Timestamp
	if t, err := time.Parse(time.RFC3339, m.block.Timestamp); err == nil {
		timestampValue = fmt.Sprintf("%s %s", m.block.Timestamp, m.ctx.Theme.DarkGray.Render("("+etherscan.FormatAge(time.Since(t))+")"))
	}
	items = append(items, struct {
		label string
		value string
	}{"Timestamp", timestampValue})

	items = append(items, struct {
		label string
		value string
	}{"Fee Recipient", m.block.FeeRecipient})

	items = append(items, struct {
		label string
		value string
	}{"Proposed On", fmt.Sprintf("Slot %s, Epoch %s", m.block.Slot, m.block.Epoch)})

	items = append(items, struct {
		label string
		value string
	}{"Block Reward", etherscan.FormatValue(m.block.BlockReward)})

	items = append(items, struct {
		label string
		value string
	}{"Size", m.block.Size + " bytes"})

	if m.block.Status != "" {
		items = append(items, struct {
			label string
			value string
		}{"Status", m.block.Status})
	}

	items = append(items, struct {
		label string
		value string
	}{"Transactions", fmt.Sprintf("%d", len(m.block.Transactions))})

	items = append(items, struct {
		label string
		value string
	}{"Gas Limit", m.block.GasLimit})

	baseFee := etherscan.FormatBaseFee(m.block.BaseFeePerGas)
	gwei := etherscan.FormatGwei(m.block.BaseFeePerGas)
	baseFeeValue := fmt.Sprintf("%s %s", baseFee, m.ctx.Theme.LightGray.Render("("+gwei+" Gwei)"))
	items = append(items, struct {
		label string
		value string
	}{"Base Fee Per Gas", baseFeeValue})

	value := m.block.BurntFees
	if value == "" {
		value = "0"
	}
	items = append(items, struct {
		label string
		value string
	}{"Burnt Fees", value})

	if m.block.GasUsed != "" && m.block.GasLimit != "" {
		var gasUsed, gasLimit float64
		fmt.Sscanf(m.block.GasUsed, "%f", &gasUsed)
		fmt.Sscanf(m.block.GasLimit, "%f", &gasLimit)
		if gasLimit > 0 {
			percentage := (gasUsed / gasLimit) * 100
			percentageValue := m.ctx.Theme.LightGray.Render(fmt.Sprintf("(%0.2f%%)", percentage))
			items = append(items, struct {
				label string
				value string
			}{"Gas Used", fmt.Sprintf("%s %s", m.block.GasUsed, percentageValue)})
		} else {
			items = append(items, struct {
				label string
				value string
			}{"Gas Used", m.block.GasUsed})
		}
	}

	extraData := m.block.ExtraData
	decoded, ok := decodeExtraData(extraData)
	var extraDataValue string
	if ok {
		extraDataValue = fmt.Sprintf("%s %s", decoded, m.ctx.Theme.LightGray.Render(fmt.Sprintf("(Hex: %s)", extraData)))
	} else {
		extraDataValue = extraData
	}
	items = append(items, struct {
		label string
		value string
	}{"Extra Data", extraDataValue})

	for _, item := range items {
		b.WriteString(labelStyle.Render(item.label+":") + " " + m.ctx.Theme.Value.Render(item.value) + "\n")
	}

	return b.String()
}
