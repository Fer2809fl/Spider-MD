package economia

import (
 "fmt"
 "strings"
 "time"
 "go.mau.fi/whatsmeow"
 "go.mau.fi/whatsmeow/types/events"
)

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
