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
	"github.com/Fer2809fl/Spider-MD/src/identity"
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

func jidNumber(j string)string{return identity.NormalizeString(j)}


func min64(a,b int64)int64{if a<b{return a};return b}



