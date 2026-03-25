package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const railStateName = "rail.json"

type RailState struct {
	PID              int    `json:"pid"`
	ProcessStartTime int64  `json:"process_start_time"`
	WindowID         int    `json:"window_id"`
	UpdatedAt        string `json:"updated_at"`
}

func RailStatePath(paths Paths) string {
	return filepath.Join(paths.RootDir, railStateName)
}

func ReadRailState(paths Paths) (RailState, error) {
	data, err := os.ReadFile(RailStatePath(paths))
	if err != nil {
		return RailState{}, err
	}

	var state RailState
	if err := json.Unmarshal(data, &state); err != nil {
		return RailState{}, fmt.Errorf("decode rail state: %w", err)
	}
	return state, nil
}

func WriteRailState(paths Paths, state RailState) error {
	if err := EnsurePaths(paths); err != nil {
		return err
	}

	if state.UpdatedAt == "" {
		state.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}

	data, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("encode rail state: %w", err)
	}

	if err := os.WriteFile(RailStatePath(paths), data, 0o600); err != nil {
		return fmt.Errorf("write rail state: %w", err)
	}
	return nil
}

func ClearRailState(paths Paths, pid int) error {
	path := RailStatePath(paths)
	state, err := ReadRailState(paths)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}

	if pid != 0 && state.PID != pid {
		return nil
	}

	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove rail state: %w", err)
	}
	return nil
}
