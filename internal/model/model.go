// Package model implements the main Bubble Tea application model and message handling.
package model

import (
	goctx "context"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hella-labs/etherscan-tui-go/internal/abi"
	"github.com/hella-labs/etherscan-tui-go/internal/etherscan"
	"github.com/hella-labs/etherscan-tui-go/internal/tui/components/block"
	"github.com/hella-labs/etherscan-tui-go/internal/tui/components/errorview"
	"github.com/hella-labs/etherscan-tui-go/internal/tui/components/footer"
	"github.com/hella-labs/etherscan-tui-go/internal/tui/components/header"
	"github.com/hella-labs/etherscan-tui-go/internal/tui/components/input"
	"github.com/hella-labs/etherscan-tui-go/internal/tui/components/loader"
	"github.com/hella-labs/etherscan-tui-go/internal/tui/components/transaction"
	"github.com/hella-labs/etherscan-tui-go/internal/tui/context"
	"github.com/hella-labs/etherscan-tui-go/internal/tui/theme"
)

type sessionState int

const (
	inputState sessionState = iota
	loadingState
	resultState
	errorState
)

// Model is the main application model.
type Model struct {
	state       sessionState
	ctx         *context.ProgramContext
	header      header.Model
	input       input.Model
	transaction transaction.Model
	block       block.Model
	footer      footer.Model
	errorView   errorview.Model
	loader      loader.Model
	client      *etherscan.Client
	tx          *etherscan.Transaction
	blockData   *etherscan.Block
	err         error
}

type txMsg struct{ tx *etherscan.Transaction }
type blockMsg struct{ block *etherscan.Block }
type latestBlockMsg struct {
	blockNumber string
	lastTxHash  string
}
type errMsg error

// New creates a new Model with the given Etherscan client.
func New(client *etherscan.Client) Model {
	pCtx := &context.ProgramContext{
		Theme: theme.DefaultTheme(),
	}

	return Model{
		state:       inputState,
		ctx:         pCtx,
		header:      header.New(pCtx, client.ChainID()),
		input:       input.New(pCtx),
		transaction: transaction.New(pCtx, nil),
		block:       block.New(pCtx, nil),
		footer:      footer.New(pCtx, "(tab) switch network • (l) latest hash • (enter) search • (ctrl+c) quit"),
		errorView:   errorview.New(pCtx, nil),
		loader:      loader.New(pCtx),
		client:      client,
	}
}

// Init initializes the Model.
func (m Model) Init() tea.Cmd {
	return tea.Batch(
		m.input.Focus(),
		fetchLatestBlockCmd(goctx.Background(), m.client),
		m.header.Tick(),
	)
}

func detectAndFetchCmd(ctx goctx.Context, hash string, client *etherscan.Client) tea.Cmd {
	return func() tea.Msg {
		hash = strings.TrimSpace(hash)
		if isBlockNumber(hash) {
			details, err := client.FetchBlockDetails(ctx, hash)
			if err == nil {
				return blockMsg{block: &etherscan.Block{
					Hash:          details.Hash,
					Number:        hash,
					Timestamp:     details.Timestamp,
					BaseFeePerGas: details.BaseFeePerGas,
					Transactions:  details.Transactions,
					FeeRecipient:  details.Miner,
					Status:        details.Status,
					Slot:          details.Slot,
					Epoch:         details.Epoch,
					BlockReward:   details.BlockReward,
					Size:          details.Size,
					GasUsed:       details.GasUsed,
					GasLimit:      details.GasLimit,
					ExtraData:     details.ExtraData,
					ParentHash:    details.ParentHash,
				}}
			}
		}

		// try fetch transaction
		tx, err := client.FetchTransaction(ctx, etherscan.Hash(hash))
		if err != nil {
			return errMsg(err)
		}
		return txMsg{tx: tx}
	}
}

func isBlockNumber(s string) bool {
	if _, err := strconv.Atoi(s); err == nil {
		return true
	}
	if strings.HasPrefix(s, "0x") {
		// A transaction hash is exactly 66 characters long (0x + 64 hex characters).
		// A block number in hex will be much shorter.
		return len(s) <= 20
	}
	return false
}

func fetchTransactionCmd(ctx goctx.Context, hash etherscan.Hash, client *etherscan.Client) tea.Cmd {
	return func() tea.Msg {
		tx, err := client.FetchTransaction(ctx, hash)
		if err != nil {
			return errMsg(err)
		}
		return txMsg{tx: tx}
	}
}

func fetchNextTransactionCmd(ctx goctx.Context, currentTx *etherscan.Transaction, client *etherscan.Client) tea.Cmd {
	return func() tea.Msg {
		hash, err := client.FetchNextTransactionHash(ctx, currentTx)
		if err != nil {
			return errMsg(err)
		}
		tx, err := client.FetchTransaction(ctx, etherscan.Hash(hash))
		if err != nil {
			return errMsg(err)
		}
		return txMsg{tx: tx}
	}
}

func fetchPreviousTransactionCmd(ctx goctx.Context, currentTx *etherscan.Transaction, client *etherscan.Client) tea.Cmd {
	return func() tea.Msg {
		hash, err := client.FetchPreviousTransactionHash(ctx, currentTx)
		if err != nil {
			return errMsg(err)
		}
		tx, err := client.FetchTransaction(ctx, etherscan.Hash(hash))
		if err != nil {
			return errMsg(err)
		}
		return txMsg{tx: tx}
	}
}

func fetchLatestBlockCmd(ctx goctx.Context, client *etherscan.Client) tea.Cmd {
	return func() tea.Msg {
		blockNum, err := client.FetchLatestBlockNumber(ctx)
		if err != nil {
			return errMsg(err)
		}
		details, err := client.FetchBlockDetails(ctx, blockNum)
		if err != nil {
			return latestBlockMsg{blockNumber: blockNum}
		}
		var txHash string
		if len(details.Transactions) > 0 {
			txHash = details.Transactions[len(details.Transactions)-1]
		}
		return latestBlockMsg{blockNumber: blockNum, lastTxHash: txHash}
	}
}

// decodeInputCmd fetches the ABI of the called contract and decodes the transaction input with it.
func decodeInputCmd(ctx goctx.Context, client *etherscan.Client, req transaction.DecodeRequestMsg) tea.Cmd {
	return func() tea.Msg {
		call, err := decodeInput(ctx, client, req.To, req.Input)
		return transaction.DecodedMsg{Hash: req.Hash, Call: call, Err: err}
	}
}

func decodeInput(ctx goctx.Context, client *etherscan.Client, to etherscan.Address, input string) (*abi.Call, error) {
	abis, err := client.FetchContractABIs(ctx, to)
	if err != nil {
		return nil, err
	}
	var methods []abi.Method
	for _, a := range abis {
		parsed, err := abi.ParseABI(a)
		if err != nil {
			return nil, err
		}
		methods = append(methods, parsed...)
	}
	return abi.Decode(methods, input)
}
