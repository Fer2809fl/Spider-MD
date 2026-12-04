package general

import (
	"os"
	"path/filepath"
	"testing"

	"go.mau.fi/whatsmeow/types"
)

func TestRedundantSubbots(t *testing.T) {
	own:=types.NewJID("111111111",types.DefaultUserServer)
	official:=types.NewJID("222222222",types.DefaultUserServer)
	admin:=types.NewJID("333333333",types.DefaultUserServer)
	unknown:=types.NewJID("444444444",types.DefaultUserServer)
	officialLID:=types.NewJID("555555555",types.HiddenUserServer)
	info:=&types.GroupInfo{Participants:[]types.GroupParticipant{
		{JID:own,IsAdmin:true},
		{JID:officialLID,PhoneNumber:official},
		{JID:admin,IsAdmin:true},
		{JID:unknown},
	}}
	got:=redundantSubbots(info,[]types.JID{own,official,admin},own,types.JID{})
	if len(got)!=1||got[0]!=officialLID{t.Fatalf("unexpected removals: %v",got)}
	if len(redundantSubbots(info,nil,own,types.JID{}))!=0{t.Fatal("empty registry must not remove anyone")}
	if len(redundantSubbots(info,[]types.JID{official},types.NewJID("999",types.DefaultUserServer),types.JID{}))!=0{t.Fatal("missing current bot must not remove anyone")}
}

func TestOfficialRegistry(t *testing.T) {
	old:=officialBotsPath
	officialBotsPath=filepath.Join(t.TempDir(),"official-subbots.json")
	t.Cleanup(func(){officialBotsPath=old})
	if ids,err:=officialBots();err!=nil||len(ids)!=0{t.Fatalf("missing registry: %v %v",ids,err)}
	if err:=os.WriteFile(officialBotsPath,[]byte(`["123456789@s.whatsapp.net","123456789@s.whatsapp.net"]`),0600);err!=nil{t.Fatal(err)}
	if ids,err:=officialBots();err!=nil||len(ids)!=1{t.Fatalf("registry: %v %v",ids,err)}
	if err:=os.WriteFile(officialBotsPath,[]byte(`["123@g.us"]`),0600);err!=nil{t.Fatal(err)}
	if _,err:=officialBots();err==nil{t.Fatal("non-user JID accepted")}
}

func TestCouplesIdentity(t *testing.T) {
	pn:=types.NewJID("111111111",types.DefaultUserServer)
	lid:=types.NewJID("222222222",types.HiddenUserServer)
	p:=&types.GroupParticipant{JID:lid,PhoneNumber:pn,LID:lid}
	if participantKey(*p)!=pn.String()||!memberHasKey(p,lid.String()){t.Fatal("member identity mapping failed")}
	if memberHasKey(p,"222222222@s.whatsapp.net"){t.Fatal("cross-namespace identity accepted")}
}

// Elaborado por: Sakura Chan
// (https://github.com/Lou-Nyx)
