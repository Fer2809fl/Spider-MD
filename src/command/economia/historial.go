package economia

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
)

const (
	HistorialCommandName = "historial"
	HistorialDescription = "Muestra el resumen diario de ingresos, gastos, préstamos y movimientos."
	HistorialUsage = ".historial"
)

var HistorialAliases = []string{"historial", "history", "movimientos", "transacciones"}

func HandleHistorial(c *whatsmeow.Client, ev *events.Message, at time.Time) bool {
	if engine == nil || ev == nil || ev.Message == nil || ev.Info.IsFromMe {
		return false
	}
	jid := ev.Info.Sender.ToNonAD().String()
	return engine.historyCard(c, ev, jid, at)
}

func historialItem(kind, note, from, to, jid string, amount int64) (string, bool, bool) {
	label := strings.ToUpper(strings.ReplaceAll(kind, "_", " "))
	incoming, outgoing := to == jid && from != jid, from == jid && to != jid

	switch {
	case kind == "earn:allw":
		label = "ALLW"
	case strings.HasPrefix(kind, "earn:"):
		label = strings.ToUpper(strings.TrimPrefix(kind, "earn:"))
	case strings.HasPrefix(kind, "earn_loss:"):
		label = strings.ToUpper(strings.TrimPrefix(kind, "earn_loss:")) + " · PÉRDIDA"
	case strings.HasPrefix(kind, "game:"):
		label = "JUEGO " + strings.ToUpper(strings.TrimPrefix(kind, "game:"))
	case kind == "loan_received":
		label, incoming = "PRÉSTAMO RECIBIDO", true
	case kind == "loan_given":
		if from == jid {
			label, outgoing = "PRÉSTAMO ENVIADO", true
		} else {
			label, incoming = "PRÉSTAMO RECIBIDO", true
		}
	case kind == "loan_payment":
		label, outgoing = "PRÉSTAMO PAGADO", true
	case kind == "transfer":
		if incoming {
			label = "TRANSFERENCIA RECIBIDA"
		} else {
			label = "TRANSFERENCIA ENVIADA"
		}
	case kind == "deposit":
		label = "DEPÓSITO AL BANCO"
	case kind == "withdraw":
		label = "RETIRO DEL BANCO"
	case kind == "buy":
		label = "COMPRA"
	case kind == "sell":
		label = "VENTA"
	}
	if note != "" && !strings.EqualFold(note, label) {
		label += " · " + strings.TrimSpace(note)
	}
	prefix := "↔️"
	if incoming {
		prefix = "🟢"
	} else if outgoing {
		prefix = "🔴"
	}
	return fmt.Sprintf("%s %s\n   Cantidad: %s", prefix, label, money(amount)), incoming, outgoing
}

func (e *Engine) historyCard(c *whatsmeow.Client, ev *events.Message, jid string, at time.Time) bool {
	now := at.In(time.Local)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	end := start.AddDate(0, 0, 1)
	rows, err := e.db.Query(`SELECT from_jid,to_jid,amount,kind,note,created_at FROM economy_ledger WHERE (from_jid=? OR to_jid=?) AND created_at>=? AND created_at<? ORDER BY created_at ASC,id ASC`, jid, jid, start.Unix(), end.Unix())
	if err != nil {
		return reply(c, ev, "「❌」 No se pudo consultar tu historial.")
	}
	defer rows.Close()

	var details strings.Builder
	var income, expense int64
	var count int32
	details.WriteString("SPIDER-MD · DETALLE DE MOVIMIENTOS\n")
	for rows.Next() {
		var from, to, kind, note string
		var amount, created int64
		if err := rows.Scan(&from, &to, &amount, &kind, &note, &created); err != nil {
			return reply(c, ev, "「❌」 No se pudo leer una transacción del historial.")
		}
		count++
		item, incoming, outgoing := historialItem(kind, note, from, to, jid, amount)
		hour := time.Unix(created, 0).In(time.Local).Format("15:04")
		fmt.Fprintf(&details, "\n\n━━━━━━━━━━━━━━━━\n%s\nHora: %s", item, hour)
		if incoming {
			income += amount
		}
		if outgoing {
			expense += amount
		}
	}
	if err := rows.Err(); err != nil {
		return reply(c, ev, "「❌」 No se pudo leer todo tu historial.")
	}
	if count == 0 {
		details.WriteString("\n\nNo hay movimientos registrados hoy.")
	}

	u, err := e.user(jid)
	if err != nil {
		return reply(c, ev, "「❌」 No se pudo cargar tu saldo.")
	}
	total := u.Wallet + u.Bank
	net := income - expense
	fmt.Fprintf(&details, "\n\n━━━━━━━━━━━━━━━━\nRESUMEN DEL DÍA\nIngresos: %s\nGastos: %s\nBalance: %s\n\nWALLET: %s\nBANCO: %s\nTOTAL DISPONIBLE: %s\n\nSPIDER-MD · HISTORIAL OFICIAL",
		money(income), money(expense), money(net), money(u.Wallet), money(u.Bank), money(total))

	orderID := fmt.Sprintf("SPIDER-%s-%s-%d", now.Format("20060102"), strings.TrimPrefix(jidNumber(jid), "+"), now.Unix())
	title := "SPIDER-MD · Historial diario"
	seller := ""
	if c.Store != nil && c.Store.ID != nil {
		seller = c.Store.ID.ToNonAD().String()
	}
	status := waProto.OrderMessage_ACCEPTED
	surface := waProto.OrderMessage_CATALOG
	itemCount := count
	amount1000 := income * 1000
	currency := "JPY"
	version := int32(1)
	message := details.String()
	card := &waProto.Message{
		OrderMessage: &waProto.OrderMessage{
			OrderID:           &orderID,
			ItemCount:         &itemCount,
			Status:            &status,
			Surface:           &surface,
			Message:           &message,
			OrderTitle:        &title,
			SellerJID:         &seller,
			TotalAmount1000:   &amount1000,
			TotalCurrencyCode: &currency,
			MessageVersion:    &version,
			ContextInfo: &waProto.ContextInfo{
				StanzaID:    &ev.Info.ID,
				Participant: strptr(ev.Info.Sender.String()),
				RemoteJID:   strptr(ev.Info.Chat.String()),
			},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := c.SendMessage(ctx, ev.Info.Chat, card); err != nil {
		fmt.Printf("[ SPIDER-MD / HISTORIAL ] No se pudo enviar la tarjeta de pedido: %v\n", err)
		return reply(c, ev, "「❌」 WhatsApp no aceptó la tarjeta de historial.\n\n"+details.String())
	}
	return true
}
