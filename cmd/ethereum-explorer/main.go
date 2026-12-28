// Package main is the entry point for the ethereum-explorer application.
package main

import (
	"errors"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hella-labs/etherscan-tui-go/internal/config"
	"github.com/hella-labs/etherscan-tui-go/internal/etherscan"
	"github.com/hella-labs/etherscan-tui-go/internal/model"
)

func configuredAPIKey() (string, error) {
	config.LoadEnv()
	apiKey := config.APIKey()
	if apiKey == "" {
		return "", errors.New("ETHERSCAN_API_KEY environment variable is not set")
	}
	return apiKey, nil
}

func main() {
	apiKey, err := configuredAPIKey()
	if err != nil {
		fmt.Println("Error: ETHERSCAN_API_KEY environment variable is not set.")
		fmt.Println("Please create a .env file with your Etherscan API key.")
		os.Exit(1)
	}
	client := etherscan.NewClient(apiKey)
	m := model.New(client)
	p := tea.NewProgram(m, tea.WithAltScreen())

	if _, err := p.Run(); err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
}
