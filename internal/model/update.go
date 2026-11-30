package model

import (
	"context"
	"strings"
	"time"

	"github.com/charmbracelet/bubbletea"

	"github.com/hella-labs/etherscan-tui-go/internal/etherscan"
	"github.com/hella-labs/etherscan-tui-go/internal/tui/components/block"
	"github.com/hella-labs/etherscan-tui-go/internal/tui/components/transaction"
)

// Update handles incoming bubbletea messages.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.ctx.ScreenWidth = msg.Width
		m.ctx.ScreenHeight = msg.Height
		m.header.UpdateProgramContext(m.ctx)
		m.input.UpdateProgramContext(m.ctx)
		m.transaction.UpdateProgramContext(m.ctx)
		m.block.UpdateProgramContext(m.ctx)
		m.footer.UpdateProgramContext(m.ctx)
		m.errorView.UpdateProgramContext(m.ctx)
		m.loader.UpdateProgramContext(m.ctx)
		return m, nil

	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyCtrlC:
			return m, tea.Quit
		case tea.KeyEsc:
			if m.state == inputState {
				return m, tea.Quit
			}
			m.state = inputState
			m.input.SetValue("")
			m.footer.SetHelp("(tab) switch network • (l) latest hash • (enter) search • (ctrl+c) quit")
			return m, m.input.Focus()
		case tea.KeyTab:
			if m.state == inputState {
				chainID := m.client.ChainID()
				if chainID == 1 {
					chainID = 11155111
				} else {
					chainID = 1
				}
				m.client.SetChainID(chainID)
				m.header.SetChainID(chainID)
				m.header.SetLatestBlock("", "") // Reset while fetching
				return m, tea.Batch(fetchLatestBlockCmd(context.Background(), m.client), m.header.Tick())
			}
		case tea.KeyEnter, tea.KeyBackspace:
			if m.state == inputState && msg.Type == tea.KeyEnter {
				hash := strings.TrimSpace(m.input.Value())
				if hash == "" {
					return m, nil
				}
				m.state = loadingState
				m.loader.SetText(hash)
				return m, tea.Batch(detectAndFetchCmd(context.Background(), hash, m.client), m.loader.SetPercent(0), tickCmd())
			}
			if m.state == resultState && m.blockData != nil && msg.Type == tea.KeyEnter {
				// Enter opens the selected transaction; handled by the block component below.
				break
			}
			if m.state == resultState || m.state == errorState {
				m.state = inputState
				m.input.SetValue("")
				m.footer.SetHelp("(tab) switch network • (l) latest hash • (enter) search • (ctrl+c) quit")
				return m, m.input.Focus()
			}
		case tea.KeyRunes:
			if (strings.Contains(string(msg.Runes), "L") || strings.Contains(string(msg.Runes), "l")) && m.state == inputState {
				latestHash := m.header.LatestTxHash()
				if latestHash != "" {
					m.input.SetValue(latestHash)
					m.state = loadingState
					m.loader.SetText(latestHash)
					return m, tea.Batch(fetchTransactionCmd(context.Background(), etherscan.Hash(latestHash), m.client), m.loader.SetPercent(0), tickCmd())
				}
			}
			if (strings.Contains(string(msg.Runes), "R") || strings.Contains(string(msg.Runes), "r")) && m.state == resultState && m.tx != nil {
				hash := m.tx.Hash
				m.state = loadingState
				m.loader.SetText(string(hash))
				return m, tea.Batch(fetchTransactionCmd(context.Background(), hash, m.client), m.loader.SetPercent(0), tickCmd())
			}
			if (strings.Contains(string(msg.Runes), "N") || strings.Contains(string(msg.Runes), "n")) && m.state == resultState && m.tx != nil {
				m.state = loadingState
				m.loader.SetText("next transaction")
				return m, tea.Batch(fetchNextTransactionCmd(context.Background(), m.tx, m.client), m.loader.SetPercent(0), tickCmd())
			}
			if (strings.Contains(string(msg.Runes), "P") || strings.Contains(string(msg.Runes), "p")) && m.state == resultState && m.tx != nil {
				m.state = loadingState
				m.loader.SetText("previous transaction")
				return m, tea.Batch(fetchPreviousTransactionCmd(context.Background(), m.tx, m.client), m.loader.SetPercent(0), tickCmd())
			}
		}
	case txMsg:
		m.tx = msg.tx
		m.blockData = nil // Reset block data
		m.state = resultState
		m.transaction = transaction.New(m.ctx, m.tx)
		help := txHelp
		if m.transaction.HasInputData() {
			help = txDecodeHelp + help
		}
		m.footer.SetHelp(help)
		return m, m.loader.SetPercent(1.0)
	case blockMsg:
		m.blockData = msg.block
		m.tx = nil // Reset transaction data
		m.state = resultState
		m.block = block.New(m.ctx, m.blockData)
		m.footer.SetHelp(blockHelp)
		return m, m.loader.SetPercent(1.0)
	case transaction.DecodeRequestMsg:
		return m, decodeInputCmd(context.Background(), m.client, msg)
	case block.SelectTxMsg:
		m.state = loadingState
		m.loader.SetText(string(msg.Hash))
		return m, tea.Batch(fetchTransactionCmd(context.Background(), msg.Hash, m.client), m.loader.SetPercent(0), tickCmd())
	case latestBlockMsg:
		m.header.SetLatestBlock(msg.blockNumber, msg.lastTxHash)
		return m, nil
	case errMsg:
		m.err = msg
		m.errorView.SetError(msg)
		m.state = errorState
		m.footer.SetHelp("press backspace/enter/esc to try again • ctrl+c to quit")
		return m, nil
	case tickMsg:
		if m.state != loadingState {
			return m, nil
		}
		if m.loader.Percent() >= 0.9 {
			return m, nil
		}
		return m, tea.Batch(tickCmd(), m.loader.IncrPercent(0.1))
	}

	m.loader, cmd = m.loader.Update(msg)
	cmds = append(cmds, cmd)

	m.header, cmd = m.header.Update(msg)
	cmds = append(cmds, cmd)

	m.input, cmd = m.input.Update(msg)
	cmds = append(cmds, cmd)

	// Only the visible transaction view receives key presses, so typing in the input does not toggle it.
	if m.state == resultState && m.tx != nil {
		m.transaction, cmd = m.transaction.Update(msg)
		cmds = append(cmds, cmd)
	}

	// Only the visible block view receives key presses, so typing in the input does not move its cursor.
	if m.state == resultState && m.blockData != nil {
		m.block, cmd = m.block.Update(msg)
		cmds = append(cmds, cmd)
	}

	m.footer, cmd = m.footer.Update(msg)
	cmds = append(cmds, cmd)

	m.errorView, cmd = m.errorView.Update(msg)
	cmds = append(cmds, cmd)

	return m, tea.Batch(cmds...)
}

// txHelp is the footer help shown on the transaction view.
const txHelp = "(r) refresh • (p) prev tx • (n) next tx • (backspace/enter/esc) search again • (ctrl+c) quit"

// txDecodeHelp is prepended to txHelp when the transaction has input data to decode.
const txDecodeHelp = "(v) decode input • "

// blockHelp is the footer help shown on the block view.
const blockHelp = "(↑/↓ j/k) select tx • (enter) open tx • (backspace/esc) search again • (ctrl+c) quit"

type tickMsg time.Time

func tickCmd() tea.Cmd {
	return tea.Tick(time.Millisecond*100, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}
