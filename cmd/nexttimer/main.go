package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/desirevolution/next-timer/internal/client"
	"github.com/desirevolution/next-timer/internal/config"
	"io"
	"os"
	"strings"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "nexttimer:", client.ErrorText(err))
		os.Exit(1)
	}
}

func run(args []string) error {
	// Parse options first so language and help are available even if the
	// configuration is invalid. The standard parser stops before user input.
	flags := flag.NewFlagSet("nexttimer", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	lang := flags.String("lang", client.SystemLanguage(), "de / en")
	url := flags.String("url", "", "NextTimer server URL")
	detach := flags.Bool("detach", false, "")
	keepRunning := flags.Bool("keep-running", false, "")
	local := flags.Bool("local", false, "")
	parseErr := flags.Parse(commandArgs(args))
	_ = client.SetLanguage(client.SystemLanguage())
	if err := client.SetLanguage(*lang); err != nil {
		return err
	}
	if errors.Is(parseErr, flag.ErrHelp) {
		return client.Run([]string{"help"})
	}
	if parseErr != nil {
		return parseErr
	}
	if commands := flags.Args(); len(commands) == 1 && (commands[0] == "help" || commands[0] == "--help" || commands[0] == "-h") {
		return client.Run([]string{"help"})
	}
	c, _, err := config.Read()
	if err != nil {
		return err
	}
	explicitURL := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "url" {
			explicitURL = true
		}
	})
	if !explicitURL {
		*url, err = config.ClientURL(c.URL)
		if err != nil {
			return err
		}
	}
	client.SetServerURL(*url)
	commands := flags.Args()
	if len(commands) > 0 && commands[0] == "config" {
		switch {
		case len(commands) == 2 && commands[1] == "path":
			path, err := config.ClientConfigPath()
			if err != nil {
				return err
			}
			fmt.Println(path)
			return nil
		case len(commands) == 2 && commands[1] == "url":
			fmt.Println(*url)
			return nil
		case len(commands) == 2 && commands[1] == "check":
			fmt.Println(client.Text("Konfiguration gültig", "Configuration valid"))
			return nil
		case len(commands) == 2 && commands[1] == "show":
			b, err := json.MarshalIndent(c, "", "  ")
			if err != nil {
				return err
			}
			fmt.Println(string(b))
			return nil
		case len(commands) == 2 && commands[1] == "init":
			path, err := config.Init()
			if err != nil {
				return err
			}
			fmt.Println(path)
			return nil
		case len(commands) == 3 && (commands[1] == "set-url" || commands[1] == "set"):
			path, err := config.SetClientURL(commands[2])
			if err != nil {
				return err
			}
			fmt.Printf(client.Text("Server-URL gespeichert: %s (%s)\n", "Server URL saved: %s (%s)\n"), strings.TrimRight(commands[2], "/"), path)
			return nil
		default:
			return errors.New(client.Text("Syntax: nexttimer config path|url|show|check|init|set-url <http://HOST:PORT>", "Usage: nexttimer config path|url|show|check|init|set-url <http://HOST:PORT>"))
		}
	}
	return client.RunWithClientOptions(commands, client.Options{Detach: *detach, Local: *local, KeepRunning: *keepRunning})
}

// The standard flag parser treats -2m as an option until the first command.
// Insert its end-of-options marker only at a signed numeric command, while
// leaving unknown options, URL values and already-separated arguments intact.
func commandArgs(args []string) []string {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			return args
		case arg == "--url" || arg == "-url" || arg == "--lang" || arg == "-lang":
			i++
		case len(arg) > 1 && arg[0] == '-' && ((arg[1] >= '0' && arg[1] <= '9') || arg[1] == '.'):
			out := append([]string{}, args[:i]...)
			return append(append(out, "--"), args[i:]...)
		case !strings.HasPrefix(arg, "-") || arg == "-":
			return args
		}
	}
	return args
}
