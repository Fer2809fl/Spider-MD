package general

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
)

type CommandHandler func(*whatsmeow.Client, *events.Message, time.Time) bool

var commandHandlers = map[string]CommandHandler{}

func Register(name string, description string, handler CommandHandler) {
	RegisterWithCategory(name, description, categoryFor(name), handler)
}

func RegisterWithCategory(name string, description string, category string, handler CommandHandler) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" || handler == nil {
		return
	}
	commandHandlers[name] = handler
	registerCommandInfo(name, description, category)
}

func Unregister(name string) {
	name = strings.ToLower(strings.TrimSpace(name))
	delete(commandHandlers, name)
	commandInfoMu.Lock()
	delete(commandInfo, name)
	commandInfoMu.Unlock()
}

func init() {
	Register("ping", "Muestra la latencia y el estado del bot.", handlePing)
	Register("menu", "Muestra automáticamente todos los comandos disponibles.", handleMenu)
}

func Handle(client *whatsmeow.Client, evt *events.Message, receivedAt time.Time) bool {
	if evt == nil || evt.Message == nil || evt.Info.IsFromMe {
		return false
	}

	body := strings.TrimSpace(evt.Message.GetConversation())
	if body == "" && evt.Message.GetExtendedTextMessage() != nil {
		body = strings.TrimSpace(evt.Message.GetExtendedTextMessage().GetText())
	}

	if evt.Info.IsGroup {
		p, err := policyGet(evt.Info.Chat.String())
		if err != nil { return true }
		name, _, _ := groupParse(body, p)
		handler := commandHandlers[name]
		if handler == nil { return false }
		return handler(client,evt,receivedAt)
	}
	command := strings.ToLower(body)
	if len(command) > 0 {
		switch command[0] {
		case '!', '#', '.', '/':
			command = strings.TrimSpace(command[1:])
		}
	}
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return false
	}
	handler := commandHandlers[fields[0]]
	if handler == nil {
		return false
	}
	return handler(client, evt, receivedAt)
}

func handlePing(client *whatsmeow.Client, evt *events.Message, receivedAt time.Time) bool {
	messageAge := time.Duration(0)
	if !evt.Info.Timestamp.IsZero() {
		messageAge = time.Since(evt.Info.Timestamp)
		if messageAge < 0 {
			messageAge = 0
		}
	}

	processing := time.Since(receivedAt)
	reply := fmt.Sprintf(
		"╭─「 SPIDER-MD / PING 」\n"+
			"│ MESSAGE AGE : %s\n"+
			"│ PROCESS     : %s\n"+
			"│ STATUS      : ONLINE\n"+
			"╰────────────────────",
		formatLatency(messageAge),
		formatLatency(processing),
	)
	return sendReply(client, evt, reply)
}

func categoryFor(name string) string {
	switch strings.ToLower(name) {
	case "balance", "bal", "wallet", "dinero", "banco", "bank", "deposit", "depositar", "withdraw", "retirar", "pay", "transferir", "pt", "historial", "history", "movimientos", "transacciones", "prestamo", "préstamo", "loan", "prestamos":
		return "Economía / Finanzas"
	case "daily", "work", "trabajar", "beg", "mendigar", "crime", "slut", "rob", "robar", "hunt", "cazar", "mine", "minar", "pescar", "fish", "dig", "excavar", "talar", "explorar", "allw", "workall":
		return "Economía / Trabajos"
	case "slots", "coinflip", "dice":
		return "Economía / Juegos"
	case "shop", "tienda", "buy", "comprar", "sell", "vender", "inv", "mochila", "use", "usar":
		return "Economía / Tienda e inventario"
	case "perfil", "setbio", "setcumple", "setedad", "setfoto", "titulos", "coleccion", "achievements", "logros", "missions", "misiones", "streak", "unlocks", "unlock", "masmorra", "top", "baltop":
		return "Economía / Perfil y progreso"
	default:
		return "General"
	}
}

func handleMenu(client *whatsmeow.Client, evt *events.Message, receivedAt time.Time) bool {
	commands := listCommandInfo()
	sort.Slice(commands, func(i, j int) bool {
		if commands[i].Category == commands[j].Category {
			return commands[i].Name < commands[j].Name
		}
		return commands[i].Category < commands[j].Category
	})

	var builder strings.Builder
	fmt.Fprintf(&builder, "╭━━━〔 🕷️ SPIDER-MD 〕━━━╮\n")
	builder.WriteString("┃       COMMAND CENTER       ┃\n")
	fmt.Fprintf(&builder, "┃  %d comandos disponibles  ┃\n", len(commands))
	builder.WriteString("╰━━━━━━━━━━━━━━━━━━━━━━━━━━╯\n")
	builder.WriteString("  ✦ Prefijos: !  #  .  /\n")
	builder.WriteString("  ✦ Escribe el comando con cualquier prefijo.\n")

	lastCategory := ""
	for _, command := range commands {
		if command.Category != lastCategory {
			lastCategory = command.Category
			builder.WriteString("\n┏━━〔 " + strings.ToUpper(lastCategory) + " 〕\n")
		}
		fmt.Fprintf(&builder, "┃  ✧ !%s\n┃     %s\n", command.Name, command.Description)
	}
	builder.WriteString("\n╰━━━━━━━━━━━━━━━━━━━━━━━━━━╯\n")
	builder.WriteString("       POWERED BY SPIDER-MD")
	return sendReply(client, evt, builder.String())
}

func sendReply(client *whatsmeow.Client, evt *events.Message, reply string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	message := &waProto.Message{
		ExtendedTextMessage: &waProto.ExtendedTextMessage{
			Text: &reply,
			ContextInfo: &waProto.ContextInfo{
				StanzaID:    &evt.Info.ID,
				Participant: stringPointer(evt.Info.Sender.String()),
				RemoteJID:   stringPointer(evt.Info.Chat.String()),
			},
		},
	}
	if _, err := client.SendMessage(ctx, evt.Info.Chat, message); err != nil {
		fmt.Printf("[ SPIDER-MD ] No se pudo responder: %v\n", err)
		return false
	}
	return true
}

func stringPointer(value string) *string {
	return &value
}

func formatLatency(d time.Duration) string {
	if d < time.Millisecond {
		return fmt.Sprintf("%d µs", d.Microseconds())
	}
	return fmt.Sprintf("%.2f ms", float64(d.Microseconds())/1000)
}
