package general

import "sync"

type CommandInfo struct {
	Name        string
	Description string
	Category    string
}

var (
	commandInfoMu sync.RWMutex
	commandInfo   = map[string]CommandInfo{}
)

func registerCommandInfo(name, description, category string) {
	commandInfoMu.Lock()
	commandInfo[name] = CommandInfo{Name: name, Description: description, Category: category}
	commandInfoMu.Unlock()
}

func listCommandInfo() []CommandInfo {
	commandInfoMu.RLock()
	defer commandInfoMu.RUnlock()
	commands := make([]CommandInfo, 0, len(commandInfo))
	for _, command := range commandInfo {
		commands = append(commands, command)
	}
	return commands
}
