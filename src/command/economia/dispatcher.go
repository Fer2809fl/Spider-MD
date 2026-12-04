package economia

import (
 "context"
 "database/sql"
 "fmt"
 "strings"
 "time"
 "go.mau.fi/whatsmeow"
 "go.mau.fi/whatsmeow/types/events"
 "go.mau.fi/whatsmeow/types"
 "github.com/Fer2809fl/Spider-MD/src/identity"
)

func Handle(c *whatsmeow.Client,ev *events.Message,at time.Time) bool { return handleCommand(c, ev, at, "") }

func handleCommand(c *whatsmeow.Client,ev *events.Message,at time.Time, forced string) bool {
	if engine==nil||ev==nil||ev.Message==nil||ev.Info.IsFromMe{return false}
	body:=strings.TrimSpace(ev.Message.GetConversation())
	if body==""&&ev.Message.GetExtendedTextMessage()!=nil{body=strings.TrimSpace(ev.Message.GetExtendedTextMessage().GetText())}
	if body==""{return false}
	if strings.Contains(body,"\n"){body=strings.SplitN(body,"\n",2)[0]}
	if strings.ContainsAny(body[:1],"!#./"){body=strings.TrimSpace(body[1:])}
	f:=strings.Fields(body);if len(f)==0{return false}
	cmd:=strings.ToLower(f[0]);args:=f[1:];jid:=identity.ResolvePN(context.Background(),c,ev.Info.Sender).String()
	aliases:=map[string]string{"bal":"balance","wallet":"balance","dinero":"balance","bank":"banco","depositar":"deposit","retirar":"withdraw","pay":"pay","transferir":"pay","pt":"pt","historial":"historial","préstamo":"prestamo","loan":"prestamo","prestamos":"prestamo","daily":"daily","work":"work","trabajar":"work","beg":"beg","mendigar":"beg","crime":"crime","slut":"slut","robar":"rob","rob":"rob","hunt":"hunt","cazar":"hunt","mine":"minar","minar":"minar","pescar":"pescar","fish":"pescar","dig":"dig","excavar":"dig","talar":"talar","explorar":"explorar","allw":"allw","workall":"allw","slots":"slots","coinflip":"coinflip","dice":"dice","shop":"shop","tienda":"shop","buy":"buy","comprar":"buy","sell":"sell","vender":"sell","inv":"mochila","mochila":"mochila","perfil":"perfil","top":"top","baltop":"baltop","achievements":"achievements","logros":"achievements","missions":"missions","misiones":"missions","streak":"streak","coleccion":"coleccion","setbio":"setbio","setedad":"setedad","setcumple":"setcumple","setfoto":"setfoto","titulos":"titulos","unlock":"unlocks","unlocks":"unlocks","use":"use","usar":"use","masmorra":"masmorra"}
	if forced != "" { cmd = forced } else if v,ok:=aliases[cmd];ok{cmd=v}else{return false}
	if cmd == "pt" { return engine.paymentPreview(c, ev) }
	if cmd == "historial" { return engine.historyCard(c, ev, jid, at) }
	u,err:=engine.user(jid);if err!=nil{return reply(c,ev,"「❌」 No pude cargar tu perfil económico.")}
	switch cmd {
	case "balance":
		return reply(c,ev,fmt.Sprintf("╭─「 SPIDER-MD / WALLET 」\n│ 👤 %s\n│ 💵 Wallet: %s\n│ 🏦 Banco: %s\n│ 💰 Total: %s\n│ ⭐ Nivel: %d · %s XP\n╰────────────────────",jidNumber(jid),money(u.Wallet),money(u.Bank),money(u.Wallet+u.Bank),u.Level,commas(u.XP)))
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
		target:=strings.TrimSpace(args[0]);target=strings.TrimPrefix(target,"@")
		var targetJID types.JID
		if strings.Contains(target,"@") { parts:=strings.SplitN(target,"@",2); server:=parts[1]; if server=="s.whatsapp.net" { targetJID=types.JID{User:strings.SplitN(parts[0],":",2)[0],Server:types.DefaultUserServer} } else if server=="lid" { targetJID=types.JID{User:strings.SplitN(parts[0],":",2)[0],Server:types.HiddenUserServer} } } else { targetJID=identity.PhoneJID(target) }
		targetJID=identity.ResolvePN(context.Background(),c,targetJID);target=targetJID.String()
		amount,ok:=parseAmount(args[1],u.Wallet);if !ok||amount>u.Wallet{return reply(c,ev,"Saldo insuficiente o cantidad inválida. Wallet: "+money(u.Wallet))}
		if target==jid{return reply(c,ev,"No puedes enviarte dinero a ti mismo.")}
		if targetJID.IsEmpty() || targetJID.Server!=types.DefaultUserServer{return reply(c,ev,"No pude resolver el JID del destinatario. Menciónalo o usa un JID válido.")}
		to:=targetJID.String()
		tx,er:=engine.db.Begin();if er!=nil{return reply(c,ev,"No se pudo iniciar la transferencia.")}
		_,er=tx.Exec(`INSERT OR IGNORE INTO economy_users(jid,created_at,updated_at) VALUES(?,?,?)`,to,time.Now().Unix(),time.Now().Unix())
		if er==nil{var res sql.Result;res,er=tx.Exec(`UPDATE economy_users SET wallet=wallet-?,updated_at=? WHERE jid=? AND wallet>=?`,amount,time.Now().Unix(),jid,amount);if er==nil{var n int64;n,er=res.RowsAffected();if er==nil&&n==0{er=fmt.Errorf("saldo insuficiente")}}}
		if er==nil{_,er=tx.Exec(`UPDATE economy_users SET wallet=wallet+?,updated_at=? WHERE jid=?`,amount,time.Now().Unix(),to)}
		if er==nil{_,er=tx.Exec(`INSERT INTO economy_ledger(from_jid,to_jid,amount,kind,created_at) VALUES(?,?,?,'transfer',?)`,jid,to,amount,time.Now().Unix())}
		if er!=nil{tx.Rollback();return reply(c,ev,"「❌」 Transferencia cancelada. "+er.Error())};if er=tx.Commit();er!=nil{return reply(c,ev,"No se pudo confirmar el pago.")}
		return reply(c,ev,fmt.Sprintf("╭─「 %s 」\n│ +%s\n│\n│ ✓ Pago realizado\n│ Enviado a %s\n│\n│ Saldo restante: %s\n╰────────────────────",jidNumber(jid),money(amount),target,money(u.Wallet-amount)))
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
		return reply(c,ev,fmt.Sprintf("「👤」 *PERFIL ECONÓMICO*\nUsuario: %s\nWallet: %s\nBanco: %s\nNivel: %d\nXP: %s\nBio: %s",jidNumber(jid),money(u.Wallet),money(u.Bank),u.Level,commas(u.XP),u.Bio))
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
