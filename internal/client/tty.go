package client

import (
	"github.com/charmbracelet/x/term"
	"os"
)

func isTerminal() bool { return term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd()) }
