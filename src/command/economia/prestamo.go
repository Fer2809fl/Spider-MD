package economia

import (
 "context"
 "database/sql"
 "fmt"
 "strconv"
 "strings"
 "time"
 "go.mau.fi/whatsmeow"
 "go.mau.fi/whatsmeow/types/events"
 "go.mau.fi/whatsmeow/types"
 "github.com/Fer2809fl/Spider-MD/src/identity"
)

const PrestamoDescription = "Solicita, envía, consulta y paga préstamos del sistema Spider-MD."
var PrestamoAliases = []string{"prestamo","préstamo","loan","prestamos"}

func HandlePrestamo(c *whatsmeow.Client, ev *events.Message, at time.Time) bool {
 return handleCommand(c, ev, at, "prestamo")
}

func (e *Engine) loan(c *whatsmeow.Client, ev *events.Message, jid string, u User, args []string) bool {
	if len(args) >= 2 && !strings.EqualFold(args[0], "estado") && !strings.EqualFold(args[0], "pagar") && !strings.EqualFold(args[0], "pay") {
		target := ""
		if extended := ev.Message.GetExtendedTextMessage(); extended != nil {
			if info := extended.GetContextInfo(); info != nil {
				mentions := info.GetMentionedJID()
				if len(mentions) > 0 {
					target = mentions[0]
				} else if participant := strings.TrimSpace(info.GetParticipant()); participant != "" {
					target = participant
				}
			}
		}
		if target == "" {
			return reply(c, ev, "Para prestar dinero, menciona a la persona con @ o responde a uno de sus mensajes.\nUso: .prestamo <cantidad> <días>")
		}
		target = strings.TrimSpace(target)
		if !strings.Contains(target, "@") { targetJID := identity.PhoneJID(strings.TrimPrefix(target, "+")); target = targetJID.String() } else if strings.HasSuffix(target, "@lid") { raw := strings.TrimSuffix(target, "@lid"); target = identity.ResolvePN(context.Background(), c, types.JID{User: strings.SplitN(raw, ":", 2)[0], Server: types.HiddenUserServer}).String() }
		if target == jid {
			return reply(c, ev, "No puedes prestarte dinero a ti mismo.")
		}
		if strings.HasSuffix(target, "@lid") {
			return reply(c, ev, "No pude convertir el LID del destinatario a su JID de teléfono. Menciónalo desde un grupo donde WhatsApp muestre su identidad o usa su JID PN.")
		}
		amount, ok := parseAmount(args[0], 2000000)
		if !ok || amount < 100 || amount > 2000000 {
			return reply(c, ev, "Cantidad inválida. El límite por préstamo es 2,000,000 ¥.")
		}
		days, err := strconv.Atoi(args[1])
		if err != nil || days < 1 || days > 365 {
			return reply(c, ev, "Indica un plazo válido de 1 a 365 días. Ejemplo: .prestamo 5000 7")
		}
		if err := e.ensure(target); err != nil {
			return reply(c, ev, "No se pudo preparar la cuenta del destinatario.")
		}
		var active int
		if err := e.db.QueryRow(`SELECT COUNT(*) FROM economy_loans WHERE borrower=? AND status='active'`, target).Scan(&active); err != nil {
			return reply(c, ev, "No se pudo verificar si el destinatario tiene un préstamo activo.")
		}
		if active > 0 {
			return reply(c, ev, "Esa persona ya tiene un préstamo activo.")
		}
		total := amount + amount/10
		tx, err := e.db.Begin()
		if err != nil {
			return reply(c, ev, "No se pudo iniciar el préstamo.")
		}
		now := time.Now()
		_, err = tx.Exec(`UPDATE economy_users SET wallet=wallet+?,updated_at=? WHERE jid=?`, amount, now.Unix(), target)
		if err == nil {
			_, err = tx.Exec(`INSERT INTO economy_loans(borrower,lender,principal,total,due_at,created_at) VALUES(?,?,?,?,?,?)`,
				target, "SPIDER-MD", amount, total, now.Add(time.Duration(days)*24*time.Hour).Unix(), now.Unix())
		}
		if err == nil {
			_, err = tx.Exec(`INSERT INTO economy_ledger(from_jid,to_jid,amount,kind,note,created_at) VALUES(?,?,?,?,?,?)`,
				jid, target, amount, "loan_given", "Préstamo enviado por Spider-MD", now.Unix())
		}
		if err != nil {
			_ = tx.Rollback()
			return reply(c, ev, "No se pudo registrar el préstamo.")
		}
		if err = tx.Commit(); err != nil {
			return reply(c, ev, "No se pudo confirmar el préstamo.")
		}
		message := fmt.Sprintf("「🕷️」 *SPIDER-MD · PRÉSTAMO*\n\n💵 Valor: %s\n👤 Préstamo a: %s\n📅 Plazo: %d días\n\n「✅」 Préstamo confirmado.", money(amount), target, days)
		return reply(c, ev, message)
	}
	if len(args) == 0 || strings.EqualFold(args[0], "estado") {
		var total, paid, due int64
		err := e.db.QueryRow(`SELECT total, paid, due_at FROM economy_loans WHERE borrower=? AND status='active'`, jid).Scan(&total, &paid, &due)
		if err == sql.ErrNoRows {
			limit := min64(25000+int64(u.Level-1)*15000, 2000000)
			message := fmt.Sprintf(
				"╭─「 PRÉSTAMO 」\n│ No tienes deuda activa.\n│ Límite disponible: %s\n│ Usa .prestamo <cantidad> <plazo>\n╰────────────────────",
				money(limit),
			)
			return reply(c, ev, message)
		}
		if err != nil {
			return reply(c, ev, "No se pudo consultar tu préstamo.")
		}
		message := fmt.Sprintf(
			"╭─「 PRÉSTAMO 」\n│ Deuda: %s\n│ Pagado: %s\n│ Restante: %s\n│ Vence: %s\n╰────────────────────",
			money(total), money(paid), money(total-paid), time.Unix(due, 0).Format("02/01/2006 15:04"),
		)
		return reply(c, ev, message)
	}

	if strings.EqualFold(args[0], "pagar") || strings.EqualFold(args[0], "pay") {
		var id, total, paid int64
		err := e.db.QueryRow(`SELECT id, total, paid FROM economy_loans WHERE borrower=? AND status='active'`, jid).Scan(&id, &total, &paid)
		if err != nil {
			return reply(c, ev, "No tienes un préstamo pendiente.")
		}
		left := total - paid
		amount := left
		if len(args) > 1 {
			var ok bool
			amount, ok = parseAmount(args[1], left)
			if !ok {
				return reply(c, ev, "Cantidad inválida.")
			}
		}
		if amount <= 0 || amount > left || amount > u.Wallet {
			return reply(c, ev, "Cantidad inválida o saldo insuficiente. Wallet: "+money(u.Wallet))
		}
		tx, err := e.db.Begin()
		if err != nil {
			return reply(c, ev, "No se pudo iniciar el abono.")
		}
		_, err = tx.Exec(`UPDATE economy_users SET wallet=wallet-? WHERE jid=? AND wallet>=?`, amount, jid, amount)
		if err == nil {
			_, err = tx.Exec(`UPDATE economy_loans SET paid=paid+?, status=CASE WHEN paid+?>=total THEN 'paid' ELSE 'active' END WHERE id=?`, amount, amount, id)
		}
		if err != nil {
			_ = tx.Rollback()
			return reply(c, ev, "No se pudo registrar el abono.")
		}
		if err = tx.Commit(); err != nil {
			return reply(c, ev, "No se pudo confirmar el abono.")
		}
		_ = e.ledger(jid, "SPIDER-MD", amount, "loan_payment", "Abono de préstamo")
		message := fmt.Sprintf(
			"╭─「 PAGO DE PRÉSTAMO 」\n│ %s\n│\n│ ✓ Abono realizado\n│ Cantidad: %s\n│ Deuda restante: %s\n╰────────────────────",
			jidNumber(jid), money(amount), money(left-amount),
		)
		return reply(c, ev, message)
	}

	limit := min64(25000+int64(u.Level-1)*15000, 2000000)
	amount, ok := parseAmount(args[0], limit)
	if !ok || amount < 100 || amount > limit {
		return reply(c, ev, fmt.Sprintf("Uso: .prestamo <100..%s> <1d|7d|15d|1m>", commas(limit)))
	}
	term := 7
	if len(args) > 1 {
		switch strings.ToLower(args[1]) {
		case "1", "1d", "1dia":
			term = 1
		case "7", "7d":
			term = 7
		case "15", "15d":
			term = 15
		case "1m", "30", "30d":
			term = 30
		default:
			return reply(c, ev, "Plazo válido: 1d, 7d, 15d o 1m.")
		}
	}
	var count int
	if err := e.db.QueryRow(`SELECT COUNT(*) FROM economy_loans WHERE borrower=? AND status='active'`, jid).Scan(&count); err != nil {
		return reply(c, ev, "No se pudo verificar tu préstamo activo.")
	}
	if count > 0 {
		return reply(c, ev, "Ya tienes un préstamo activo. Usa .prestamo estado o .prestamo pagar <cantidad>.")
	}
	total := amount + amount/10
	tx, err := e.db.Begin()
	if err != nil {
		return reply(c, ev, "No se pudo crear el préstamo.")
	}
	_, err = tx.Exec(`UPDATE economy_users SET wallet=wallet+? WHERE jid=?`, amount, jid)
	if err == nil {
		_, err = tx.Exec(`INSERT INTO economy_loans(borrower, principal, total, due_at, created_at) VALUES(?,?,?,?,?)`,
			jid, amount, total, time.Now().Add(time.Duration(term)*24*time.Hour).Unix(), time.Now().Unix())
	}
	if err != nil {
		_ = tx.Rollback()
		return reply(c, ev, "No se pudo crear el préstamo.")
	}
	if err = tx.Commit(); err != nil {
		return reply(c, ev, "No se pudo confirmar el préstamo.")
	}
	_ = e.ledger("SPIDER-MD", jid, amount, "loan_received", "Préstamo recibido")
	message := fmt.Sprintf(
		"╭─「 PRÉSTAMO APROBADO 」\n│ +%s\n│\n│ ✓ Solicitud aprobada\n│ Capital: %s\n│ Total con interés: %s\n│ Interés: 10%%\n│ Plazo: %d días\n│ Vence: %s\n╰────────────────────",
		money(amount), money(amount), money(total), term, time.Now().Add(time.Duration(term)*24*time.Hour).Format("02/01/2006"),
	)
	return reply(c, ev, message)
}
