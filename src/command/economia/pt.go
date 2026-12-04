package economia

import (
 "context"
 "fmt"
 "time"
 "go.mau.fi/whatsmeow"
 waProto "go.mau.fi/whatsmeow/proto/waE2E"
 "go.mau.fi/whatsmeow/types/events"
)

const PtDescription = "Muestra una vista previa de pedido de demostración sin valor real."
var PtAliases = []string{"pt"}

func HandlePt(c *whatsmeow.Client, ev *events.Message, at time.Time) bool {
 return handleCommand(c, ev, at, "pt")
}

func (e *Engine) paymentPreview(c *whatsmeow.Client, ev *events.Message) bool {
 ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
 defer cancel()
 currency := "USD"
 amount := uint64(3340)
 requestFrom := "0@s.whatsapp.net"
 note := "SPIDER-MD · DEMOSTRACIÓN DE JUEGO · SIN VALOR REAL"
 msg := &waProto.Message{
  RequestPaymentMessage: &waProto.RequestPaymentMessage{
   CurrencyCodeIso4217: &currency,
   Amount1000: &amount,
   RequestFrom: &requestFrom,
   NoteMessage: &waProto.Message{Conversation: &note},
  },
 }
 if _, err := c.SendMessage(ctx, ev.Info.Chat, msg); err != nil {
  fmt.Printf("[ SPIDER-MD / PT ] No se pudo enviar la vista previa: %v\n", err)
  return false
 }
 return true
}
