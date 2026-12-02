package general

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
)

// Handle procesa el comando ping y responde en el chat donde fue recibido.
func Handle(client *whatsmeow.Client, evt *events.Message, receivedAt time.Time) bool {
	if evt == nil || evt.Message == nil || evt.Info.IsFromMe {
		return false
	}

	body := strings.TrimSpace(evt.Message.GetConversation())
	if body == "" && evt.Message.GetExtendedTextMessage() != nil {
		body = strings.TrimSpace(evt.Message.GetExtendedTextMessage().GetText())
	}

	command := strings.ToLower(body)
	if len(command) > 0 {
		switch command[0] {
		case '!', '#', '.', '/':
			command = strings.TrimSpace(command[1:])
		}
	}
	if command != "ping" {
		return false
	}

	// Edad del mensaje según el timestamp proporcionado por WhatsApp.
	messageAge := time.Duration(0)
	if !evt.Info.Timestamp.IsZero() {
		messageAge = time.Since(evt.Info.Timestamp)
		if messageAge < 0 {
			messageAge = 0
		}
	}

	// Tiempo de procesamiento desde que este handler recibió el evento.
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
		fmt.Printf("[ SPIDER-MD / PING ] No se pudo responder: %v\n", err)
	}
	return true
}

func stringPointer(value string) *string {\n\treturn &value\n}\n\nfunc formatLatency(d time.Duration) string {
	if d < time.Millisecond {
		return fmt.Sprintf("%d µs", d.Microseconds())
	}
	return fmt.Sprintf("%.2f ms", float64(d.Microseconds())/1000)
}
