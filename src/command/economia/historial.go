package economia

import (
	"context"
	"database/sql"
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
	details.WriteString("MOVIMIENTOS DEL DÍA\n")
	for rows.Next() {
		var from, to, kind, note string
		var amount, created int64
		if err := rows.Scan(&from, &to, &amount, &kind, &note, &created); err != nil {
			continue
		}
		count++
		label := strings.ToUpper(strings.ReplaceAll(kind, "_", " "))
		hour := time.Unix(created, 0).In(time.Local).Format("15:04")
		switch {
		case from == jid && to == jid:
			fmt.Fprintf(&details, "\n↔️ %s · %s · %s", hour, label, money(amount))
		case to == jid:
			income += amount
			fmt.Fprintf(&details, "\n🟢 %s · +%s · %s", hour, money(amount), label)
		case from == jid:
			expense += amount
			fmt.Fprintf(&details, "\n🔴 %s · -%s · %s", hour, money(amount), label)
		}
		if strings.TrimSpace(note) != "" {
			fmt.Fprintf(&details, "\n   %s", strings.TrimSpace(note))
		}
	}
	if err := rows.Err(); err != nil {
		return reply(c, ev, "「❌」 No se pudo leer todo tu historial.")
	}
	if count == 0 {
		details.WriteString("\nTodavía no hay movimientos registrados hoy.")
	}

	u, err := e.user(jid)
	if err != nil {
		return reply(c, ev, "「❌」 No se pudo cargar tu saldo.")
	}
	total := u.Wallet + u.Bank
	net := income - expense
	summary := fmt.Sprintf(
		"Fecha: %s\nUsuario: @%s\n\nIngresos: %s\nGastos: %s\nBalance del día: %s\n\nWallet: %s\nBanco: %s\nTotal disponible: %s\nTransacciones: %d\n\n%s\n\nSPIDER-MD · HISTORIAL DE ECONOMÍA",
		now.Format("02/01/2006"), jidNumber(jid), money(income), money(expense), money(net),
		money(u.Wallet), money(u.Bank), money(total), count, details.String(),
	)

	orderID := fmt.Sprintf("SPIDER-%s-%s", now.Format("20060102"), strings.TrimPrefix(jidNumber(jid), "+"))
	title := "SPIDER-MD · Historial diario"
	seller := ""
	if c.Store != nil && c.Store.ID != nil {
		seller = c.Store.ID.ToNonAD().String()
	}
	status := waProto.OrderMessage_ACCEPTED
	surface := waProto.OrderMessage_CATALOG
	itemCount := count
	amount1000 := total * 1000
	currency := "JPY"
	version := int32(1)
	message := summary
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
				Participant: stringPointer(ev.Info.Sender.String()),
				RemoteJID:   stringPointer(ev.Info.Chat.String()),
			},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := c.SendMessage(ctx, ev.Info.Chat, card); err != nil {
		fmt.Printf("[ SPIDER-MD / HISTORIAL ] No se pudo enviar la tarjeta de pedido: %v\n", err)
		return reply(c, ev, "「❌」 WhatsApp no aceptó la tarjeta de historial.\n\n"+summary)
	}
	return true
}
