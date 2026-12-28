// Copyright (C) 2025 Arthur Souza
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program. If not, see <https://www.gnu.org/licenses/>.

// Command sshm reads ~/.ssh/config and shows an interactive menu of
// configured hosts; picking one runs "ssh <alias>".
package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-isatty"
	"github.com/muesli/termenv"

	"github.com/arthurwdev/lab4app-ssh-menu/internal/connect"
	"github.com/arthurwdev/lab4app-ssh-menu/internal/sshconfig"
	"github.com/arthurwdev/lab4app-ssh-menu/internal/sysinfo"
	"github.com/arthurwdev/lab4app-ssh-menu/internal/ui"
)

// version is set at build time via:
//
//	go build -ldflags "-X main.version=1.2.3"
var version = "dev"

func main() {
	os.Exit(run())
}

func run() int {
	configPath := flag.String("config", "", "path to the SSH config file (defaults to ~/.ssh/config)")
	flag.Parse()

	path := *configPath
	if path == "" {
		defaultPath, err := sshconfig.DefaultPath()
		if err != nil {
			fmt.Fprintln(os.Stderr, "sshm:", err)
			return 1
		}
		path = defaultPath
	}

	hosts, err := sshconfig.Load(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "sshm:", err)
		return 1
	}

	model := ui.New(hosts, version, sysinfo.Hostname(), sysinfo.Username())

	program := tea.NewProgram(model, tea.WithAltScreen())
	finalModel, err := program.Run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "sshm:", err)
		return 1
	}

	host, ok := finalModel.(ui.Model).Selected()
	if !ok {
		return 0
	}

	return connect.Connect(host, connect.Options{
		ANSI: enableANSI(),
	})
}

// enableANSI turns on escape-sequence support for stdout (needed on
// Windows consoles) and reports whether stdout is a terminal that can use
// it to rewrite the status line in place.
func enableANSI() bool {
	if !isatty.IsTerminal(os.Stdout.Fd()) && !isatty.IsCygwinTerminal(os.Stdout.Fd()) {
		return false
	}
	_, err := termenv.EnableVirtualTerminalProcessing(termenv.NewOutput(os.Stdout))
	return err == nil
}
