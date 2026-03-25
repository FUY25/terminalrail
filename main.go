package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"terminalrail/internal/tui"
	"terminalrail/internal/wrapper"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return tui.Run()
	}

	switch args[0] {
	case "_exec":
		return runExec(args[1:])
	case "help", "-h", "--help":
		printUsage()
		return nil
	}

	tool := strings.ToLower(args[0])
	if !supportedTool(tool) {
		printUsage()
		return fmt.Errorf("unknown command %q", args[0])
	}

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("resolve working directory: %w", err)
	}
	cwd, err = filepath.Abs(cwd)
	if err != nil {
		return fmt.Errorf("resolve absolute working directory: %w", err)
	}

	task := strings.TrimSpace(strings.Join(args[1:], " "))
	return wrapper.LaunchSession(tool, task, cwd)
}

func runExec(args []string) error {
	fs := flag.NewFlagSet("_exec", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	var opts wrapper.ExecOptions
	fs.StringVar(&opts.Tool, "tool", "", "wrapped tool binary")
	fs.StringVar(&opts.Task, "task", "", "task passed to the tool")
	fs.StringVar(&opts.Cwd, "cwd", "", "working directory for the tool")

	if err := fs.Parse(args); err != nil {
		return err
	}

	exitCode, err := wrapper.RunExec(context.Background(), opts)
	if err != nil {
		return err
	}
	if exitCode != 0 {
		os.Exit(exitCode)
	}
	return nil
}

func supportedTool(tool string) bool {
	switch tool {
	case "claude", "codex", "gemini":
		return true
	default:
		return false
	}
}

func printUsage() {
	fmt.Print(`TerminalRail

Usage:
  tr
  tr claude "task"
  tr codex "task"
  tr gemini "task"
`)
}
