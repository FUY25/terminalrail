package app

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	dirName  = ".terminalrail"
	peekName = "peek"
	dbName   = "state.db"
)

type Paths struct {
	RootDir string
	DBPath  string
	PeekDir string
}

func ResolvePaths() (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, fmt.Errorf("resolve home directory: %w", err)
	}

	root := filepath.Join(home, dirName)
	return Paths{
		RootDir: root,
		DBPath:  filepath.Join(root, dbName),
		PeekDir: filepath.Join(root, peekName),
	}, nil
}

func EnsurePaths(paths Paths) error {
	if err := os.MkdirAll(paths.RootDir, 0o700); err != nil {
		return fmt.Errorf("create root directory: %w", err)
	}
	if err := os.Chmod(paths.RootDir, 0o700); err != nil {
		return fmt.Errorf("chmod root directory: %w", err)
	}
	if err := os.MkdirAll(paths.PeekDir, 0o700); err != nil {
		return fmt.Errorf("create peek directory: %w", err)
	}
	if err := os.Chmod(paths.PeekDir, 0o700); err != nil {
		return fmt.Errorf("chmod peek directory: %w", err)
	}
	return nil
}

func PeekSocketPath(paths Paths, sessionID string) string {
	return filepath.Join(paths.PeekDir, sessionID+".sock")
}

func ExecutablePath() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("locate current executable: %w", err)
	}

	path, err = filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve absolute executable path: %w", err)
	}

	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return path, nil
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return resolved, nil
	}
	return resolved, nil
}
