package economia

import (
 "fmt"
 "strings"
 "go.mau.fi/whatsmeow"
 "go.mau.fi/whatsmeow/types/events"
)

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
