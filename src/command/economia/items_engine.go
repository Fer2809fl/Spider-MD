package economia

import (
 "fmt"
 "strconv"
 "strings"
 "go.mau.fi/whatsmeow"
 "go.mau.fi/whatsmeow/types/events"
)

func (e *Engine) items(c *whatsmeow.Client,ev *events.Message,jid string,u User,cmd string,args []string)bool{
	if cmd=="mochila"||cmd=="coleccion"||cmd=="unlocks"{rows,err:=e.db.Query(`SELECT item,quantity FROM economy_inventory WHERE jid=? AND quantity>0 ORDER BY item`,jid);if err!=nil{return reply(c,ev,"No se pudo leer tu inventario.")};defer rows.Close();var b strings.Builder;b.WriteString("「🎒」 *INVENTARIO*\n");for rows.Next(){var item string;var n int64;_ = rows.Scan(&item,&n);fmt.Fprintf(&b,"\n• %s ×%d",item,n)};if b.Len()<30{b.WriteString("\nVacío.")};return reply(c,ev,b.String())}
	if len(args)==0{return reply(c,ev,"Uso: ."+cmd+" <lucky_potion|shield|mystery_box> [cantidad]")}
	item:=strings.ToLower(args[0]);price:=map[string]int64{"lucky_potion":500,"shield":800,"mystery_box":1200}[item];if price==0{return reply(c,ev,"Objeto no disponible. Usa .shop.")}
	qty:=int64(1);if len(args)>1{qty,_=strconv.ParseInt(args[1],10,64)};if qty<1||qty>100{return reply(c,ev,"Cantidad inválida.")}
	if cmd=="sell"{var owned int64;_ = e.db.QueryRow(`SELECT quantity FROM economy_inventory WHERE jid=? AND item=?`,jid,item).Scan(&owned);if owned<qty{return reply(c,ev,"No tienes suficientes objetos.")};value:=price*qty*6/10;tx,_:=e.db.Begin();_,err:=tx.Exec(`UPDATE economy_inventory SET quantity=quantity-? WHERE jid=? AND item=?`,qty,jid,item);if err==nil{_,err=tx.Exec(`UPDATE economy_users SET wallet=wallet+? WHERE jid=?`,value,jid)};if err!=nil{tx.Rollback();return reply(c,ev,"Venta cancelada.")};_ = tx.Commit();_ = e.ledger("SYSTEM",jid,value,"sell","Venta de "+item+" ×"+strconv.FormatInt(qty,10));return reply(c,ev,"「💰」 Venta realizada\nObjeto: "+item+" ×"+strconv.FormatInt(qty,10)+"\nRecibiste: "+money(value))}
	total:=price*qty;if total>u.Wallet{return reply(c,ev,"Saldo insuficiente. Wallet: "+money(u.Wallet))}
	tx,err:=e.db.Begin();if err!=nil{return reply(c,ev,"Compra cancelada.")};_,err=tx.Exec(`UPDATE economy_users SET wallet=wallet-? WHERE jid=? AND wallet>=?`,total,jid,total);if err==nil{_,err=tx.Exec(`INSERT INTO economy_inventory(jid,item,quantity) VALUES(?,?,?) ON CONFLICT(jid,item) DO UPDATE SET quantity=quantity+excluded.quantity`,jid,item,qty)};if err!=nil{tx.Rollback();return reply(c,ev,"Compra cancelada.")};_ = tx.Commit();_ = e.ledger(jid,"SYSTEM",total,"buy","Compra de "+item+" ×"+strconv.FormatInt(qty,10));return reply(c,ev,"「🛒」 Compra exitosa\n"+item+" ×"+strconv.FormatInt(qty,10)+"\nPagaste: "+money(total))
}
