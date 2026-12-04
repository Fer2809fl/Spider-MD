package economia

import (
 "fmt"
 "strings"
 "go.mau.fi/whatsmeow"
 "go.mau.fi/whatsmeow/types/events"
)

func (e *Engine) ranking(c *whatsmeow.Client,ev *events.Message,cmd string)bool{
	order:="wallet+bank";if cmd=="top"{order="xp"}
	rows,err:=e.db.Query("SELECT jid,wallet,bank,xp,level FROM economy_users ORDER BY "+order+" DESC LIMIT 10");if err!=nil{return reply(c,ev,"No se pudo generar el ranking.")};defer rows.Close();var b strings.Builder;b.WriteString("「🏆」 *"+strings.ToUpper(cmd)+" TOP 10*\n");i:=0;for rows.Next(){var j string;var w,ba,xp,l int64;_ = rows.Scan(&j,&w,&ba,&xp,&l);i++;v:=money(w+ba);if cmd=="top"{v=commas(xp)+" XP"};fmt.Fprintf(&b,"\n%d. @%s — %s",i,jidNumber(j),v)};if i==0{b.WriteString("\nAún no hay usuarios.")};return reply(c,ev,b.String())
}
