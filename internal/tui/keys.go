package tui

import "github.com/charmbracelet/bubbles/key"

type keyMap struct {
	Up          key.Binding
	Down        key.Binding
	Open        key.Binding
	Peek        key.Binding
	Pin         key.Binding
	Archive     key.Binding
	Status      key.Binding
	Notes       key.Binding
	Search      key.Binding
	Collapse    key.Binding
	Quit        key.Binding
	CloseDialog key.Binding
}

func defaultKeyMap() keyMap {
	return keyMap{
		Up:          key.NewBinding(key.WithKeys("k", "up")),
		Down:        key.NewBinding(key.WithKeys("j", "down")),
		Open:        key.NewBinding(key.WithKeys("enter")),
		Peek:        key.NewBinding(key.WithKeys("p")),
		Pin:         key.NewBinding(key.WithKeys(" ")),
		Archive:     key.NewBinding(key.WithKeys("a")),
		Status:      key.NewBinding(key.WithKeys("s")),
		Notes:       key.NewBinding(key.WithKeys("n")),
		Search:      key.NewBinding(key.WithKeys("/")),
		Collapse:    key.NewBinding(key.WithKeys("tab", "h", "l")),
		Quit:        key.NewBinding(key.WithKeys("q", "ctrl+c")),
		CloseDialog: key.NewBinding(key.WithKeys("esc")),
	}
}
