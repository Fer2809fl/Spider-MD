package economia

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types/events"
	"github.com/Fer2809fl/Spider-MD/src/identity"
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
	jid := identity.ResolvePN(context.Background(), c, ev.Info.Sender).String()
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
	mark := "↔️"
	if incoming {
		mark = "🟢"
	} else if outgoing {
		mark = "🔴"
	}
	return fmt.Sprintf("%s *%s*\n   Cantidad: %s", mark, label, money(amount)), incoming, outgoing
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
	var count int
	fmt.Fprintf(&details, "╭─「 🕷️ SPIDER-MD · HISTORIAL 」\n│ PEDIDO N.º SPIDER-%s-%s\n│ Fecha: %s\n│ Usuario: %s\n╰────────────────────\n",
		now.Format("20060102"), jidNumber(jid), now.Format("02/01/2006"), jidNumber(jid))
	details.WriteString("\n🛍️ *ARTÍCULOS / MOVIMIENTOS DEL DÍA*\n")

	for rows.Next() {
		var from, to, kind, note string
		var amount, created int64
		if err := rows.Scan(&from, &to, &amount, &kind, &note, &created); err != nil {
			return reply(c, ev, "「❌」 No se pudo leer una transacción del historial.")
		}
		count++
		item, incoming, outgoing := historialItem(kind, note, from, to, jid, amount)
		hour := time.Unix(created, 0).In(time.Local).Format("15:04")
		fmt.Fprintf(&details, "\n\n┌─ ARTÍCULO %02d\n%s\n   Hora: %s\n└────────────────", count, item, hour)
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
		details.WriteString("\n\nTodavía no hay movimientos registrados hoy.")
	}

	u, err := e.user(jid)
	if err != nil {
		return reply(c, ev, "「❌」 No se pudo cargar tu saldo.")
	}
	total := u.Wallet + u.Bank
	fmt.Fprintf(&details, "\n\n━━━━━━━━━━━━━━━━━━━━\n*RESUMEN DEL PEDIDO*\nArtículos: %d\nIngresos: %s\nGastos: %s\nBalance del día: %s\n\n*TOTAL DISPONIBLE*\nWallet: %s\nBanco: %s\nTotal: %s\n\n✓ Historial generado por *SPIDER-MD*",
		count, money(income), money(expense), money(income-expense), money(u.Wallet), money(u.Bank), money(total))

	return reply(c, ev, details.String())
}
