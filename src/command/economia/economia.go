package economia

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
)

type Engine struct { db *sql.DB }
var engine *Engine
var rng = rand.New(rand.NewSource(time.Now().UnixNano()))

type User struct { JID string; Wallet, Bank, XP, Level int64; Bio string }

func CommandNames() []string {
	return []string{"balance","bal","wallet","dinero","banco","bank","deposit","depositar","withdraw","retirar","pay","transferir","pt","historial","prestamo","préstamo","loan","prestamos","daily","work","trabajar","beg","mendigar","crime","slut","rob","robar","hunt","cazar","mine","minar","pescar","fish","dig","excavar","talar","explorar","allw","workall","slots","coinflip","dice","shop","tienda","buy","comprar","sell","vender","inv","mochila","perfil","top","baltop","achievements","logros","missions","misiones","streak","coleccion","setbio","setedad","setcumple","setfoto","titulos","unlock","unlocks","use","usar","masmorra"}
}

func Init(path string) error {
	db, err := sql.Open("sqlite3", "file:"+path+"?_foreign_keys=on&_busy_timeout=10000")
	if err != nil { return err }
	db.SetMaxOpenConns(1)
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS economy_users (jid TEXT PRIMARY KEY, wallet INTEGER NOT NULL DEFAULT 1000, bank INTEGER NOT NULL DEFAULT 0, xp INTEGER NOT NULL DEFAULT 0, level INTEGER NOT NULL DEFAULT 1, bio TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS economy_inventory (jid TEXT NOT NULL, item TEXT NOT NULL, quantity INTEGER NOT NULL DEFAULT 0, PRIMARY KEY(jid,item), FOREIGN KEY(jid) REFERENCES economy_users(jid) ON DELETE CASCADE)`,
		`CREATE TABLE IF NOT EXISTS economy_cooldowns (jid TEXT NOT NULL, command TEXT NOT NULL, used_at INTEGER NOT NULL, PRIMARY KEY(jid,command), FOREIGN KEY(jid) REFERENCES economy_users(jid) ON DELETE CASCADE)`,
		`CREATE TABLE IF NOT EXISTS economy_loans (id INTEGER PRIMARY KEY AUTOINCREMENT, borrower TEXT NOT NULL, lender TEXT NOT NULL DEFAULT '', principal INTEGER NOT NULL, total INTEGER NOT NULL, paid INTEGER NOT NULL DEFAULT 0, due_at INTEGER NOT NULL, status TEXT NOT NULL DEFAULT 'active', created_at INTEGER NOT NULL)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS economy_one_active_loan ON economy_loans(borrower) WHERE status='active'`,
		`CREATE TABLE IF NOT EXISTS economy_ledger (id INTEGER PRIMARY KEY AUTOINCREMENT, from_jid TEXT NOT NULL DEFAULT '', to_jid TEXT NOT NULL DEFAULT '', amount INTEGER NOT NULL, kind TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL)`,
	}
	for _, s := range stmts { if _, err = db.Exec(s); err != nil { db.Close(); return err } }
	engine = &Engine{db:db}
	return nil
}

func (e *Engine) ensure(jid string) error {
	now:=time.Now().Unix()
	_,err:=e.db.Exec(`INSERT OR IGNORE INTO economy_users(jid,created_at,updated_at) VALUES(?,?,?)`,jid,now,now)
	return err
}
func (e *Engine) user(jid string) (User,error) {
	if err:=e.ensure(jid); err!=nil{return User{},err}
	var u User
	err:=e.db.QueryRow(`SELECT jid,wallet,bank,xp,level,bio FROM economy_users WHERE jid=?`,jid).Scan(&u.JID,&u.Wallet,&u.Bank,&u.XP,&u.Level,&u.Bio)
	return u,err
}
func (e *Engine) cooldown(jid,cmd string,d time.Duration) (bool,time.Duration,error) {
	var last int64
	err:=e.db.QueryRow(`SELECT used_at FROM economy_cooldowns WHERE jid=? AND command=?`,jid,cmd).Scan(&last)
	if err!=nil && err!=sql.ErrNoRows{return false,0,err}
	left:=d-time.Since(time.Unix(last,0))
	return err==nil && left>0,left,nil
}
func (e *Engine) setCooldown(jid,cmd string) error {
	_,err:=e.db.Exec(`INSERT INTO economy_cooldowns(jid,command,used_at) VALUES(?,?,?) ON CONFLICT(jid,command) DO UPDATE SET used_at=excluded.used_at`,jid,cmd,time.Now().Unix())
	return err
}
func (e *Engine) change(jid string,wallet,bank,xp int64) error {
	if err:=e.ensure(jid);err!=nil{return err}
	_,err:=e.db.Exec(`UPDATE economy_users SET wallet=wallet+?,bank=bank+?,xp=xp+?,level=MAX(1,CAST((xp+?)/1000 AS INTEGER)+1),updated_at=? WHERE jid=?`,wallet,bank,xp,xp,time.Now().Unix(),jid)
	return err
}
func money(n int64) string { return fmt.Sprintf("%s ¥", commas(n)) }
func commas(n int64) string {
	s:=strconv.FormatInt(n,10); if n<0 { return "-"+commas(-n) }
	for i:=len(s)-3;i>0;i-=3 { s=s[:i]+","+s[i:] }; return s
}
func parseAmount(s string,max int64) (int64,bool) {
	if strings.EqualFold(s,"all")||strings.EqualFold(s,"todo")||strings.EqualFold(s,"max"){return max,max>0}
	n,err:=strconv.ParseInt(strings.ReplaceAll(s,",",""),10,64);return n,err==nil&&n>0
}
func reply(c *whatsmeow.Client,ev *events.Message,text string) bool {
	ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
	msg:=&waProto.Message{ExtendedTextMessage:&waProto.ExtendedTextMessage{Text:&text,ContextInfo:&waProto.ContextInfo{StanzaID:&ev.Info.ID,Participant:strptr(ev.Info.Sender.String()),RemoteJID:strptr(ev.Info.Chat.String())}}}
	_,err:=c.SendMessage(ctx,ev.Info.Chat,msg);if err!=nil{fmt.Printf("[ ECONOMIA ] %v\n",err);return false};return true
}
func strptr(s string)*string{return &s}
func (e *Engine) ledger(from,to string,amount int64,kind,note string) error {
	_,err:=e.db.Exec(`INSERT INTO economy_ledger(from_jid,to_jid,amount,kind,note,created_at) VALUES(?,?,?,?,?,?)`,from,to,amount,kind,note,time.Now().Unix());return err
}
func Handle(c *whatsmeow.Client,ev *events.Message,at time.Time) bool { return handleCommand(c, ev, at, "") }

func handleCommand(c *whatsmeow.Client,ev *events.Message,at time.Time, forced string) bool {
	if engine==nil||ev==nil||ev.Message==nil||ev.Info.IsFromMe{return false}
	body:=strings.TrimSpace(ev.Message.GetConversation())
	if body==""&&ev.Message.GetExtendedTextMessage()!=nil{body=strings.TrimSpace(ev.Message.GetExtendedTextMessage().GetText())}
	if body==""{return false}
	if strings.Contains(body,"\n"){body=strings.SplitN(body,"\n",2)[0]}
	if strings.ContainsAny(body[:1],"!#./"){body=strings.TrimSpace(body[1:])}
	f:=strings.Fields(body);if len(f)==0{return false}
	cmd:=strings.ToLower(f[0]);args:=f[1:];jid:=ev.Info.Sender.ToNonAD().String()
	aliases:=map[string]string{"bal":"balance","wallet":"balance","dinero":"balance","bank":"banco","depositar":"deposit","retirar":"withdraw","pay":"pay","transferir":"pay","pt":"pt","historial":"historial","préstamo":"prestamo","loan":"prestamo","prestamos":"prestamo","daily":"daily","work":"work","trabajar":"work","beg":"beg","mendigar":"beg","crime":"crime","slut":"slut","robar":"rob","rob":"rob","hunt":"hunt","cazar":"hunt","mine":"minar","minar":"minar","pescar":"pescar","fish":"pescar","dig":"dig","excavar":"dig","talar":"talar","explorar":"explorar","allw":"allw","workall":"allw","slots":"slots","coinflip":"coinflip","dice":"dice","shop":"shop","tienda":"shop","buy":"buy","comprar":"buy","sell":"sell","vender":"sell","inv":"mochila","mochila":"mochila","perfil":"perfil","top":"top","baltop":"baltop","achievements":"achievements","logros":"achievements","missions":"missions","misiones":"missions","streak":"streak","coleccion":"coleccion","setbio":"setbio","setedad":"setedad","setcumple":"setcumple","setfoto":"setfoto","titulos":"titulos","unlock":"unlocks","unlocks":"unlocks","use":"use","usar":"use","masmorra":"masmorra"}
	if forced != "" { cmd = forced } else if v,ok:=aliases[cmd];ok{cmd=v}else{return false}
	if cmd == "pt" { return engine.paymentPreview(c, ev) }
	if cmd == "historial" { return engine.history(c, ev, jid, at) }
	u,err:=engine.user(jid);if err!=nil{return reply(c,ev,"「❌」 No pude cargar tu perfil económico.")}
	switch cmd {
	case "balance":
		return reply(c,ev,fmt.Sprintf("╭─「 SPIDER-MD / WALLET 」\n│ 👤 @%s\n│ 💵 Wallet: %s\n│ 🏦 Banco: %s\n│ 💰 Total: %s\n│ ⭐ Nivel: %d · %s XP\n╰────────────────────",jidNumber(jid),money(u.Wallet),money(u.Bank),money(u.Wallet+u.Bank),u.Level,commas(u.XP)))
	case "banco","deposit","withdraw":
		if cmd=="banco"&&len(args)==0{return reply(c,ev,fmt.Sprintf("「🏦」 BANCO\nWallet: %s\nBanco: %s\nUsa: .deposit <cantidad/all> o .withdraw <cantidad/all>",money(u.Wallet),money(u.Bank)))}
		dir:="deposit";if cmd=="withdraw"||(cmd=="banco"&&len(args)>0&&strings.EqualFold(args[0],"retirar")){dir="withdraw";if cmd=="banco"{args=args[1:]}}
		if cmd=="banco"&&len(args)>0&&strings.EqualFold(args[0],"depositar"){args=args[1:]}
		if len(args)==0{return reply(c,ev,"Uso: ."+dir+" <cantidad/all>")}
		available:=u.Wallet;if dir=="withdraw"{available=u.Bank}
		amount,ok:=parseAmount(args[0],available);if !ok||amount>available{return reply(c,ev,"「🏦」 Saldo insuficiente o cantidad inválida. Disponible: "+money(available))}
		if dir=="deposit"{err=engine.change(jid,-amount,amount,0)}else{err=engine.change(jid,amount,-amount,0)}
		if err!=nil{return reply(c,ev,"No se pudo mover el dinero: "+err.Error())}
		_ = engine.ledger(jid,jid,amount,dir,"Movimiento interno entre wallet y banco")
		return reply(c,ev,"「🏦」 *"+strings.ToUpper(dir)+" EXITOSO*\n\n💵 Cantidad: "+money(amount)+"\n👛 Wallet: "+money(u.Wallet+map[bool]int64{true:-amount,false:amount}[dir=="deposit"])+"\n🏦 Banco: "+money(u.Bank+map[bool]int64{true:amount,false:-amount}[dir=="deposit"]))
	case "pay":
		if len(args)<2{return reply(c,ev,"「💸」 *PAY*\nUso: .pay número <cantidad> o responde al mensaje: .pay <cantidad>")}
		target:=strings.TrimSpace(args[0]);target=strings.TrimPrefix(target,"@");target=strings.TrimSuffix(target,"@s.whatsapp.net")
		target=strings.TrimSuffix(target,"@lid")
		amount,ok:=parseAmount(args[1],u.Wallet);if !ok||amount>u.Wallet{return reply(c,ev,"Saldo insuficiente o cantidad inválida. Wallet: "+money(u.Wallet))}
		if target==jidNumber(jid){return reply(c,ev,"No puedes enviarte dinero a ti mismo.")}
		if len(target)<7||len(target)>15{return reply(c,ev,"No pude identificar al destinatario. Usa su número con código de país.")}
		to:=target+"@s.whatsapp.net"
		tx,er:=engine.db.Begin();if er!=nil{return reply(c,ev,"No se pudo iniciar la transferencia.")}
		_,er=tx.Exec(`INSERT OR IGNORE INTO economy_users(jid,created_at,updated_at) VALUES(?,?,?)`,to,time.Now().Unix(),time.Now().Unix())
		if er==nil{var res sql.Result;res,er=tx.Exec(`UPDATE economy_users SET wallet=wallet-?,updated_at=? WHERE jid=? AND wallet>=?`,amount,time.Now().Unix(),jid,amount);if er==nil{var n int64;n,er=res.RowsAffected();if er==nil&&n==0{er=fmt.Errorf("saldo insuficiente")}}}
		if er==nil{_,er=tx.Exec(`UPDATE economy_users SET wallet=wallet+?,updated_at=? WHERE jid=?`,amount,time.Now().Unix(),to)}
		if er==nil{_,er=tx.Exec(`INSERT INTO economy_ledger(from_jid,to_jid,amount,kind,created_at) VALUES(?,?,?,'transfer',?)`,jid,to,amount,time.Now().Unix())}
		if er!=nil{tx.Rollback();return reply(c,ev,"「❌」 Transferencia cancelada. "+er.Error())};if er=tx.Commit();er!=nil{return reply(c,ev,"No se pudo confirmar el pago.")}
		return reply(c,ev,fmt.Sprintf("╭─「 %s 」\n│ +%s\n│\n│ ✓ Pago realizado\n│ Enviado a +%s\n│\n│ Saldo restante: %s\n╰────────────────────",jidNumber(jid),money(amount),target,money(u.Wallet-amount)))
	case "prestamo":
		return engine.loan(c,ev,jid,u,args)
	case "daily","work","beg","crime","slut","rob","hunt","minar","pescar","dig","talar","explorar","allw":
		return engine.earn(c,ev,jid,cmd)
	case "slots","coinflip","dice":
		return engine.game(c,ev,jid,u,cmd,args)
	case "shop":
		return reply(c,ev,"「🛒」 *TIENDA SPIDER*\n• lucky_potion — 500 ¥\n• shield — 800 ¥\n• mystery_box — 1,200 ¥\nCompra: .buy <item> [cantidad]")
	case "buy","sell","mochila","use","coleccion","unlocks":
		return engine.items(c,ev,jid,u,cmd,args)
	case "perfil":
		return reply(c,ev,fmt.Sprintf("「👤」 *PERFIL ECONÓMICO*\nUsuario: @%s\nWallet: %s\nBanco: %s\nNivel: %d\nXP: %s\nBio: %s",jidNumber(jid),money(u.Wallet),money(u.Bank),u.Level,commas(u.XP),u.Bio))
	case "top","baltop":
		return engine.ranking(c,ev,cmd)
	case "achievements","missions","streak","titulos","masmorra":
		return reply(c,ev,"「⭐」 *"+strings.ToUpper(cmd)+"*\nSistema conectado a tu perfil económico. Usa .perfil para consultar tu progreso.")
	case "setbio","setedad","setcumple","setfoto":
		if len(args)==0{return reply(c,ev,"Uso: ."+cmd+" <texto>")}
		value:=strings.Join(args," ");if len(value)>120{value=value[:120]}
		_,err=engine.db.Exec(`UPDATE economy_users SET bio=?,updated_at=? WHERE jid=?`,value,time.Now().Unix(),jid)
		if err!=nil{return reply(c,ev,"No se pudo guardar el dato.")}
		return reply(c,ev,"「✅」 Perfil actualizado en la base de datos.")
	}
	return false
}
func jidNumber(j string)string{p:=strings.Split(j,"@")[0];return p}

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
			Amount1000:          &amount,
			RequestFrom:         &requestFrom,
			NoteMessage: &waProto.Message{
				Conversation: &note,
			},
		},
	}
	if _, err := c.SendMessage(ctx, ev.Info.Chat, msg); err != nil {
		fmt.Printf("[ ECONOMIA ] No se pudo enviar la tarjeta nativa de pago: %v\\n", err)
		return false
	}
	return true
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
		if !strings.Contains(target, "@") {
			target = strings.TrimPrefix(target, "+") + "@s.whatsapp.net"
		}
		target = strings.TrimSuffix(target, "@lid")
		if target == jid {
			return reply(c, ev, "No puedes prestarte dinero a ti mismo.")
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
		number := jidNumber(target)
		message := fmt.Sprintf("「🕷️」 *SPIDER-MD · PRÉSTAMO*\n\n💵 Valor: %s\n👤 Préstamo a: +%s\n📅 Plazo: %d días\n\n「✅」 Préstamo confirmado.", money(amount), number, days)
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
func min64(a,b int64)int64{if a<b{return a};return b}
func (e *Engine) earn(c *whatsmeow.Client,ev *events.Message,jid,cmd string)bool{
	cds:=map[string]time.Duration{"daily":24*time.Hour,"work":time.Hour,"beg":2*time.Minute,"crime":30*time.Minute,"slut":45*time.Minute,"rob":20*time.Minute,"hunt":10*time.Minute,"minar":6*time.Minute,"pescar":6*time.Minute,"dig":8*time.Minute,"talar":25*time.Minute,"explorar":35*time.Minute,"allw":time.Hour}
	cd:=cds[cmd];blocked,left,err:=e.cooldown(jid,cmd,cd);if err!=nil{return reply(c,ev,"Error al consultar cooldown.")};if blocked{return reply(c,ev,"「⏳」 Vuelve en "+left.Round(time.Second).String()+".")}
	rewards:=map[string][2]int64{"daily":{500,1200},"work":{250,800},"beg":{10,180},"crime":{300,1200},"slut":{100,700},"rob":{100,900},"hunt":{80,450},"minar":{90,500},"pescar":{60,350},"dig":{50,400},"talar":{80,420},"explorar":{120,700},"allw":{900,2500}}
	r:=rewards[cmd];gain:=r[0]+rng.Int63n(r[1]-r[0]+1);xp:=int64(20+rng.Intn(80))
	if cmd=="crime"||cmd=="rob"{if rng.Intn(100)<42{u,_:=e.user(jid);loss:=min64(u.Wallet,int64(50+rng.Intn(250)));gain=-loss}}
	if err=e.change(jid,gain,0,xp);err!=nil{return reply(c,ev,"No se pudo guardar la recompensa.")};if gain>=0{_ = e.ledger("SYSTEM",jid,gain,"earn:"+cmd,strings.ToUpper(cmd))}else{_ = e.ledger(jid,"SYSTEM",-gain,"earn_loss:"+cmd,strings.ToUpper(cmd))};_ = e.setCooldown(jid,cmd)
	word:=map[string]string{"daily":"RECOMPENSA DIARIA","work":"TRABAJO","beg":"MENDIGAR","crime":"CRIMEN","slut":"SLUT","rob":"ROBO","hunt":"CAZA","minar":"MINERÍA","pescar":"PESCA","dig":"EXCAVACIÓN","talar":"TALA","explorar":"EXPLORACIÓN","allw":"ALL WORK"}[cmd]
	return reply(c,ev,fmt.Sprintf("「💰」 *%s*\n\n➥ Resultado: %s\n✨ Experiencia: +%s XP\n💵 Wallet: %s",word,money(gain),commas(xp),money(mustWallet(e,jid))))
}
func mustWallet(e *Engine,j string)int64{u,_:=e.user(j);return u.Wallet}
func (e *Engine) game(c *whatsmeow.Client,ev *events.Message,jid string,u User,cmd string,args []string)bool{
	if len(args)==0{return reply(c,ev,"Uso: ."+cmd+" <cantidad>")}
	bet,ok:=parseAmount(args[0],u.Wallet);if !ok||bet>u.Wallet{return reply(c,ev,"Apuesta inválida o saldo insuficiente.")}
	win:=rng.Intn(100)<48
	if cmd=="coinflip"{win=rng.Intn(2)==0};if cmd=="dice"{win=rng.Intn(6)+1>=4}
	delta:=-bet;if win{delta=bet}
	if err:=e.change(jid,delta,0,10);err!=nil{return reply(c,ev,"No se pudo guardar el resultado.")};if delta>=0{_ = e.ledger("SYSTEM",jid,delta,"game:"+cmd,"Ganancia en "+cmd)}else{_ = e.ledger(jid,"SYSTEM",-delta,"game:"+cmd,"Apuesta perdida en "+cmd)}
	result:="Perdiste";if win{result="¡Ganaste!"}
	return reply(c,ev,fmt.Sprintf("「🎲」 *%s*\n%s\nApuesta: %s\nResultado: %s\nWallet: %s",strings.ToUpper(cmd),result,money(bet),map[bool]string{true:"GANANCIA",false:"PÉRDIDA"}[win],money(mustWallet(e,jid))))
}
func (e *Engine) items(c *whatsmeow.Client,ev *events.Message,jid string,u User,cmd string,args []string)bool{
	if cmd=="mochila"||cmd=="coleccion"||cmd=="unlocks"{rows,err:=e.db.Query(`SELECT item,quantity FROM economy_inventory WHERE jid=? AND quantity>0 ORDER BY item`,jid);if err!=nil{return reply(c,ev,"No se pudo leer tu inventario.")};defer rows.Close();var b strings.Builder;b.WriteString("「🎒」 *INVENTARIO*\n");for rows.Next(){var item string;var n int64;_ = rows.Scan(&item,&n);fmt.Fprintf(&b,"\n• %s ×%d",item,n)};if b.Len()<30{b.WriteString("\nVacío.")};return reply(c,ev,b.String())}
	if len(args)==0{return reply(c,ev,"Uso: ."+cmd+" <lucky_potion|shield|mystery_box> [cantidad]")}
	item:=strings.ToLower(args[0]);price:=map[string]int64{"lucky_potion":500,"shield":800,"mystery_box":1200}[item];if price==0{return reply(c,ev,"Objeto no disponible. Usa .shop.")}
	qty:=int64(1);if len(args)>1{qty,_=strconv.ParseInt(args[1],10,64)};if qty<1||qty>100{return reply(c,ev,"Cantidad inválida.")}
	if cmd=="sell"{var owned int64;_ = e.db.QueryRow(`SELECT quantity FROM economy_inventory WHERE jid=? AND item=?`,jid,item).Scan(&owned);if owned<qty{return reply(c,ev,"No tienes suficientes objetos.")};value:=price*qty*6/10;tx,_:=e.db.Begin();_,err:=tx.Exec(`UPDATE economy_inventory SET quantity=quantity-? WHERE jid=? AND item=?`,qty,jid,item);if err==nil{_,err=tx.Exec(`UPDATE economy_users SET wallet=wallet+? WHERE jid=?`,value,jid)};if err!=nil{tx.Rollback();return reply(c,ev,"Venta cancelada.")};_ = tx.Commit();_ = e.ledger("SYSTEM",jid,value,"sell","Venta de "+item+" ×"+strconv.FormatInt(qty,10));return reply(c,ev,"「💰」 Venta realizada\nObjeto: "+item+" ×"+strconv.FormatInt(qty,10)+"\nRecibiste: "+money(value))}
	total:=price*qty;if total>u.Wallet{return reply(c,ev,"Saldo insuficiente. Wallet: "+money(u.Wallet))}
	tx,err:=e.db.Begin();if err!=nil{return reply(c,ev,"Compra cancelada.")};_,err=tx.Exec(`UPDATE economy_users SET wallet=wallet-? WHERE jid=? AND wallet>=?`,total,jid,total);if err==nil{_,err=tx.Exec(`INSERT INTO economy_inventory(jid,item,quantity) VALUES(?,?,?) ON CONFLICT(jid,item) DO UPDATE SET quantity=quantity+excluded.quantity`,jid,item,qty)};if err!=nil{tx.Rollback();return reply(c,ev,"Compra cancelada.")};_ = tx.Commit();_ = e.ledger(jid,"SYSTEM",total,"buy","Compra de "+item+" ×"+strconv.FormatInt(qty,10));return reply(c,ev,"「🛒」 Compra exitosa\n"+item+" ×"+strconv.FormatInt(qty,10)+"\nPagaste: "+money(total))
}

func (e *Engine) history(c *whatsmeow.Client, ev *events.Message, jid string, at time.Time) bool {
	now := at.In(time.Local)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	end := start.AddDate(0, 0, 1)
	rows, err := e.db.Query(`SELECT from_jid,to_jid,amount,kind,note,created_at FROM economy_ledger WHERE (from_jid=? OR to_jid=?) AND created_at>=? AND created_at<? ORDER BY created_at ASC,id ASC`, jid, jid, start.Unix(), end.Unix())
	if err != nil { return reply(c, ev, "「❌」 No se pudo consultar tu historial.") }
	defer rows.Close()
	var lines []string
	var income, expense int64
	for rows.Next() {
		var from, to, kind, note string
		var amount, created int64
		if err := rows.Scan(&from, &to, &amount, &kind, &note, &created); err != nil { continue }
		timeLabel := time.Unix(created, 0).In(time.Local).Format("15:04")
		label := strings.ToUpper(strings.ReplaceAll(kind, "_", " "))
		switch {
		case from == jid && to == jid:
			lines = append(lines, fmt.Sprintf("│ %s  ↔️ %s · %s", timeLabel, label, money(amount)))
		case to == jid:
			income += amount
			lines = append(lines, fmt.Sprintf("│ %s  🟢 +%s · %s", timeLabel, money(amount), label))
		case from == jid:
			expense += amount
			lines = append(lines, fmt.Sprintf("│ %s  🔴 -%s · %s", timeLabel, money(amount), label))
		}
		if strings.TrimSpace(note) != "" { lines[len(lines)-1] += "\n│     " + note }
	}
	if err := rows.Err(); err != nil { return reply(c, ev, "「❌」 No se pudo leer todo tu historial.") }
	u, err := e.user(jid)
	if err != nil { return reply(c, ev, "「❌」 No se pudo cargar tu saldo.") }
	var b strings.Builder
	fmt.Fprintf(&b, "╭━━━〔 🕷️ SPIDER-MD 〕━━━╮\n")
	fmt.Fprintf(&b, "┃       HISTORIAL DIARIO       ┃\n")
	fmt.Fprintf(&b, "╰━━━━━━━━━━━━━━━━━━━━━━━━━━╯\n")
	fmt.Fprintf(&b, "📅 Fecha: %s\n👤 Usuario: @%s\n\n", now.Format("02/01/2006"), jidNumber(jid))
	fmt.Fprintf(&b, "🟢 Ingresos: %s\n🔴 Gastos: %s\n💰 Balance del día: %s\n", money(income), money(expense), money(income-expense))
	fmt.Fprintf(&b, "👛 Wallet: %s\n🏦 Banco: %s\n💎 Total: %s\n", money(u.Wallet), money(u.Bank), money(u.Wallet+u.Bank))
	b.WriteString("\n┏━━〔 MOVIMIENTOS DEL DÍA 〕\n")
	if len(lines) == 0 { b.WriteString("┃ Aún no hay transacciones registradas hoy.\n") } else {
		for _, line := range lines { b.WriteString(line); b.WriteByte('\n') }
	}
	b.WriteString("╰━━━━━━━━━━━━━━━━━━━━━━━━━━╯\n")
	b.WriteString("       SPIDER-MD · ECONOMY SYSTEM")
	return reply(c, ev, b.String())
}

func (e *Engine) ranking(c *whatsmeow.Client,ev *events.Message,cmd string)bool{
	order:="wallet+bank";if cmd=="top"{order="xp"}
	rows,err:=e.db.Query("SELECT jid,wallet,bank,xp,level FROM economy_users ORDER BY "+order+" DESC LIMIT 10");if err!=nil{return reply(c,ev,"No se pudo generar el ranking.")};defer rows.Close();var b strings.Builder;b.WriteString("「🏆」 *"+strings.ToUpper(cmd)+" TOP 10*\n");i:=0;for rows.Next(){var j string;var w,ba,xp,l int64;_ = rows.Scan(&j,&w,&ba,&xp,&l);i++;v:=money(w+ba);if cmd=="top"{v=commas(xp)+" XP"};fmt.Fprintf(&b,"\n%d. @%s — %s",i,jidNumber(j),v)};if i==0{b.WriteString("\nAún no hay usuarios.")};return reply(c,ev,b.String())
}
