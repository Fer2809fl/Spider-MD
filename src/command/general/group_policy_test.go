package general

import (
	"path/filepath"
	"testing"
	"time"
)

func TestGroupPrefixParsing(t *testing.T) {
	p := groupPolicy{Prefixes: []string{"!!", "@"}}
	for _, tc := range []struct{body,name,args string; explicit bool}{
		{"!!setname Nombre Nuevo","setname","Nombre Nuevo",true},
		{"@admins","admins","",true},
		{"!open","open","",true},
		{"open","","",false},
	}{
		name,args,explicit:=groupParse(tc.body,p)
		if name!=tc.name||args!=tc.args||explicit!=tc.explicit{t.Errorf("%q: %q %q %t",tc.body,name,args,explicit)}
	}
	p.NoPrefix=true
	if name,_,explicit:=groupParse("admins",p);name!="admins"||explicit{t.Fatal("no-prefix parsing failed")}
}

func TestGroupPolicyPersistenceAndIsolation(t *testing.T) {
	old:=policyPath
	policyPath=filepath.Join(t.TempDir(),"group-settings.json")
	t.Cleanup(func(){policyPath=old})
	const a="123@g.us"
	const b="456@g.us"
	if _,err:=policyChange(a,func(p *groupPolicy){p.AdminOnly=true;p.Muted=[]string{"111@lid"}});err!=nil{t.Fatal(err)}
	if _,err:=policyChange(a,func(p *groupPolicy){p.NoPrefix=true});err!=nil{t.Fatal(err)}
	p,err:=policyGet(a)
	if err!=nil||!p.AdminOnly||!p.NoPrefix||!groupContains(p.Muted,"111@lid"){t.Fatalf("not persisted: %+v %v",p,err)}
	p,err=policyGet(b)
	if err!=nil||p.AdminOnly||p.NoPrefix||len(p.Muted)!=0{t.Fatalf("leaked configuration: %+v %v",p,err)}
}

func TestGroupPolicyRegistration(t *testing.T) {
	for _,name:=range []string{"mute","unmute","adminmode","restringir","permitir","setprefix","sinprefijo","antilink","antilinwat","antispam","anti-estado","welcome","bye","autosoli","antibots","antisupbots","parejas"}{
		if commandHandlers[name]==nil{t.Errorf("not registered: %s",name)}
	}
	if canonicalGroupCommand("expulsar")!="kick"||canonicalGroupCommand("bancomando")!="restringir"||canonicalGroupCommand("bal")!="balance"{t.Fatal("alias restriction mismatch")}
}

func TestSpamWindow(t *testing.T) {
	now:=time.Now()
	for i:=0;i<5;i++{
		if _,over,_:=recordGroupSpam("test-spam","message",now.Add(time.Duration(i)*time.Second));over{t.Fatal("triggered before sixth message")}
	}
	ids,over,first:=recordGroupSpam("test-spam","six",now.Add(5*time.Second))
	if !over||!first||len(ids)!=6{t.Fatalf("unexpected first trigger: %v %t %t",ids,over,first)}
	ids,over,first=recordGroupSpam("test-spam","seven",now.Add(6*time.Second))
	if !over||first||len(ids)!=1{t.Fatal("repeated warning or incorrect deletion")}
	if _,over,_:=recordGroupSpam("test-spam","new",now.Add(40*time.Second));over{t.Fatal("window did not reset")}
}

// Elaborado por: Sakura Chan
// (https://github.com/Lou-Nyx)
