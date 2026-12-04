package general

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Fer2809fl/Spider-MD/config"
	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

type groupProtection struct { Kick, Warn, Del bool }
func (p groupProtection) enabled() bool { return p.Kick || p.Warn || p.Del }

type groupPolicy struct {
	AdminOnly, NoPrefix, AntiStatus, WelcomeOn, ByeOn, AutoApprove, AntiBots, AntiSubbots bool
	Couples []groupCouple
	Proposals []groupProposal
	Warnings map[string]int
	Prefixes, Blocked, Muted []string
	Welcome, Bye string
	Link, WhatsApp, Spam groupProtection
}

var policyMu sync.Mutex
var policyPath = filepath.Join(filepath.Dir(config.DatabasePath), "group-settings.json")
var groupAliases = map[string]string{
	"bal":"balance","wallet":"balance","dinero":"balance","bank":"banco",
	"depositar":"deposit","retirar":"withdraw","transferir":"pay","history":"historial","movimientos":"historial","transacciones":"historial",
	"préstamo":"prestamo","loan":"prestamo","prestamos":"prestamo","trabajar":"work","mendigar":"beg","robar":"rob","cazar":"hunt","mine":"minar","fish":"pescar","excavar":"dig","workall":"allw","tienda":"shop","comprar":"buy","vender":"sell","inv":"mochila","logros":"achievements","misiones":"missions","unlock":"unlocks","usar":"use",
}

func policyRead() (map[string]groupPolicy, error) {
	data := map[string]groupPolicy{}
	b, err := os.ReadFile(policyPath)
	if errors.Is(err, os.ErrNotExist) { return data, nil }
	if err != nil { return nil, err }
	if err = json.Unmarshal(b, &data); err != nil { return nil, err }
	if data == nil { return nil, errors.New("invalid group settings") }
	return data, nil
}

func policyGet(chat string) (groupPolicy, error) {
	policyMu.Lock()
	defer policyMu.Unlock()
	data, err := policyRead()
	return data[chat], err
}

func policyChange(chat string, edit func(*groupPolicy)) (groupPolicy, error) {
	policyMu.Lock()
	defer policyMu.Unlock()
	data, err := policyRead()
	if err != nil { return groupPolicy{}, err }
	p := data[chat]
	edit(&p)
	data[chat] = p
	b, err := json.MarshalIndent(data, "", "  ")
	if err != nil { return p, err }
	if err = os.MkdirAll(filepath.Dir(policyPath), 0700); err != nil { return p, err }
	f, err := os.CreateTemp(filepath.Dir(policyPath), ".group-settings-*")
	if err != nil { return p, err }
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil { err = f.Sync() }
	if e := f.Close(); err == nil { err = e }
	if err == nil { err = os.Rename(f.Name(), policyPath) }
	return p, err
}

func init() {
	for _, spec := range []groupCommand{
		{"mute","Silencia a un miembro.","silenciar",true,true},
		{"unmute","Retira el silencio.","desilenciar",true,false},
		{"adminmode","Limita el bot a administradores.","modeadmin modoadmin adminonly soloadmins",true,false},
		{"restringir","Restringe un comando.","restrict bancomando bloqueador",true,false},
		{"permitir","Quita una restricción.","unrestrict permitircomando",true,false},
		{"setprefix","Configura prefijos adicionales.","prefix setp",true,false},
		{"sinprefijo","Permite comandos sin prefijo.","noprefix sinpref",true,false},
		{"antilink","Modera enlaces externos.","antilinks protect",true,true},
		{"antilinwat","Modera enlaces de WhatsApp.","antilinkwa antiwhatsapp",true,true},
		{"antispam","Protege contra mensajes repetidos.","spam",true,true},
		{"anti-estado","Modera estados de grupo.","antiestado antistatus",true,true},
		{"welcome","Configura bienvenidas.","bienvenida",true,false},
		{"bye","Configura despedidas.","despedida",true,false},
		{"autosoli","Acepta solicitudes de ingreso automáticamente.","autoadmitir autoaceptar",true,true},
		{"antibots","Modera cuentas identificadas como bots por WhatsApp.","anti-bots",true,true},
		{"antisupbots","Retira subbots oficiales redundantes.","antisupbot anti-supbots",true,true},
	} {
		s := spec
		h := func(c *whatsmeow.Client, e *events.Message, _ time.Time) bool { return handlePolicyCommand(c,e,s) }
		Register(s.name,s.description,h)
		registerCommandInfo(s.name,s.description,"Grupos")
		for _, a := range strings.Fields(s.aliases) { commandHandlers[a] = h; groupAliases[a] = s.name }
	}
}

func canonicalGroupCommand(name string) string {
	if s := groupAliases[name]; s != "" { return s }
	return name
}

func groupParse(body string, p groupPolicy) (string, string, bool) {
	prefixes := append([]string{"!","#",".","/"}, p.Prefixes...)
	sort.SliceStable(prefixes,func(i,j int) bool { return len(prefixes[i]) > len(prefixes[j]) })
	found := false
	body = strings.TrimSpace(body)
	for _, prefix := range prefixes {
		if prefix != "" && strings.HasPrefix(body,prefix) { body = strings.TrimSpace(strings.TrimPrefix(body,prefix)); found = true; break }
	}
	if !found && !p.NoPrefix { return "","",false }
	fields := strings.Fields(body)
	if len(fields)==0 { return "","",found }
	return strings.ToLower(fields[0]),groupArgs(body),found
}

func groupContains(items []string, item string) bool {
	for _, v := range items { if v == item { return true } }
	return false
}

func groupToggle(s string) (bool,bool) {
	switch strings.ToLower(s) {
	case "on","activar": return true,true
	case "off","desactivar": return false,true
	}
	return false,false
}

func groupState(v bool) string { if v { return "ON" }; return "OFF" }

func handlePolicyCommand(c *whatsmeow.Client,e *events.Message,s groupCommand) bool {
	reply := func(t string) bool { return groupReply(c,e,t,nil,true) }
	if !e.Info.IsGroup || e.Info.Chat.Server != types.GroupServer { return reply("Solo disponible en grupos.") }
	chat := e.Info.Chat.String()
	p,err := policyGet(chat)
	if err != nil { return reply("No se pudo leer la configuración del grupo.") }
	_,args,explicit := groupParse(groupBody(e),p)
	if !explicit { return reply("Usa un prefijo para configurar el grupo.") }
	ctx,cancel := context.WithTimeout(context.Background(),30*time.Second)
	defer cancel()
	info,err := c.GetGroupInfo(ctx,e.Info.Chat)
	if err != nil || info == nil { return reply("No se pudieron verificar los permisos.") }
	if !groupHasAdmin(info,e.Info.Sender,e.Info.SenderAlt) { return reply("Solo administradores.") }
	if s.botAdmin && !groupHasAdmin(info,c.Store.GetJID(),c.Store.GetLID()) { return reply("El bot debe ser administrador.") }
	fields := strings.Fields(args)
	arg := ""; if len(fields)>0 { arg=strings.ToLower(fields[0]) }
	var edit func(*groupPolicy)
	switch s.name {
	case "antisupbots":
		if arg==""{arg="on"}
		if enabled,ok:=groupToggle(arg);ok{if enabled{ids,err:=officialBots();if err!=nil||len(ids)==0{return reply("El operador debe configurar primero el registro de subbots oficiales.")}};edit=func(p *groupPolicy){p.AntiSubbots=enabled}}else if arg!="status"{return reply("Uso: !antisupbots on|off|status")}
	case "antibots":
		if arg=="" {arg="on"}
		if enabled,ok:=groupToggle(arg);ok{edit=func(p *groupPolicy){p.AntiBots=enabled}}else if arg!="status"{return reply("Uso: !antibots on|off|status")}
	case "adminmode","sinprefijo","anti-estado","autosoli":
		if enabled,ok := groupToggle(arg); ok {
			edit=func(p *groupPolicy){ switch s.name { case "adminmode": p.AdminOnly=enabled; case "sinprefijo":p.NoPrefix=enabled; case "anti-estado":p.AntiStatus=enabled; case "autosoli":p.AutoApprove=enabled } }
		} else if arg!="" && arg!="status" { return reply("Uso: !"+s.name+" on|off") }
	case "setprefix":
		if arg=="reset" { edit=func(p *groupPolicy){p.Prefixes=nil} } else if len(fields)>0 {
			if len(fields)>3 {return reply("Máximo tres prefijos.")}
			unique:=[]string{}
			for _, v:=range fields {
				if utf8.RuneCountInString(v)>3 || strings.ContainsFunc(v,func(r rune)bool{return unicode.IsLetter(r)||unicode.IsNumber(r)||unicode.IsSpace(r)}) { return reply("Usa símbolos de hasta tres caracteres.") }
				if !groupContains(unique,v) {unique=append(unique,v)}
			}
			edit=func(p *groupPolicy){p.Prefixes=unique}
		}
	case "restringir","permitir":
		name:=canonicalGroupCommand(strings.TrimLeft(arg,"!#./"))
		if name=="" {return reply("Restringidos: "+strings.Join(p.Blocked,", "))}
		if s.name=="restringir" && (commandHandlers[name]==nil || groupContains([]string{"adminmode","antilink","restringir","permitir","update"},name)) {return reply("Comando desconocido o protegido.")}
		edit=func(p *groupPolicy){ next:=[]string{};for _,n:=range p.Blocked{if n!=name{next=append(next,n)}};if s.name=="restringir"{next=append(next,name)};p.Blocked=next }
	case "mute","unmute":
		targets:=groupTargets(e,args,false)
		ids:=[]string{}
		for _, target:=range targets {
			for _,member:=range info.Participants {
				if !groupParticipantMatches(member,target){continue}
				if s.name=="mute" && (groupIsAdmin(member)||groupParticipantMatches(member,c.Store.GetJID(),c.Store.GetLID())){continue}
				for _,id:=range []types.JID{member.JID,member.PhoneNumber,member.LID}{if !id.IsEmpty(){ids=append(ids,id.ToNonAD().String())}}
			}
		}
		if len(ids)==0{return reply("Indica miembros válidos y no protegidos.")}
		edit=func(p *groupPolicy){next:=[]string{};for _,id:=range p.Muted{if !groupContains(ids,id){next=append(next,id)}};if s.name=="mute"{for _,id:=range ids{if !groupContains(next,id){next=append(next,id)}}};p.Muted=next}
	case "antilink","antilinwat","antispam":
		if arg=="on"||arg=="off"||groupContains([]string{"kick","warn","del"},arg) {
			value:=arg
			if arg!="on"&&arg!="off" {if len(fields)!=2||(fields[1]!="on"&&fields[1]!="off"){return reply("Uso: !"+s.name+" kick|warn|del on|off")};value=fields[1]}
			edit=func(p *groupPolicy){m:=&p.Link;if s.name=="antilinwat"{m=&p.WhatsApp}else if s.name=="antispam"{m=&p.Spam};on:=value=="on";switch arg{case "on":m.Del=true;case "off":*m=groupProtection{};case "kick":m.Kick=on;case "warn":m.Warn=on;case "del":m.Del=on}}
		} else if arg!=""&&arg!="status"{return reply("Uso: !"+s.name+" on|off|status|kick|warn|del")}
	case "welcome","bye":
		template:=groupArgs(args)
		if arg=="set"&&(template==""||utf8.RuneCountInString(template)>3500){return reply("Indica un mensaje de hasta 3500 caracteres.")}
		if enabled,ok:=groupToggle(arg);ok {edit=func(p *groupPolicy){if s.name=="welcome"{p.WelcomeOn=enabled}else{p.ByeOn=enabled}}} else if arg=="set"||arg=="reset" {edit=func(p *groupPolicy){if arg=="reset"{template=""};if s.name=="welcome"{p.Welcome=template;if arg=="set"{p.WelcomeOn=true}}else{p.Bye=template;if arg=="set"{p.ByeOn=true}}}} else if arg!=""&&arg!="status"{return reply("Uso: !"+s.name+" on|off|set <texto>|reset")}
	}
	if edit!=nil {p,err=policyChange(chat,edit);if err!=nil{return reply("No se pudo guardar la configuración.")}}
	switch s.name {
	case "adminmode":return reply("Modo administradores: "+groupState(p.AdminOnly))
	case "sinprefijo":return reply("Sin prefijo: "+groupState(p.NoPrefix))
	case "anti-estado":return reply("Anti estados: "+groupState(p.AntiStatus))
	case "autosoli":return reply("Aceptación automática: "+groupState(p.AutoApprove))
	case "antisupbots":return reply("Anti subbots: "+groupState(p.AntiSubbots))
	case "antibots":return reply("Anti bots: "+groupState(p.AntiBots)+" (solo identidades de bot reconocidas por WhatsApp)")
	case "setprefix":return reply("Prefijos adicionales: "+strings.Join(p.Prefixes," "))
	case "mute","unmute":return reply("Configuración de silencio guardada.")
	case "restringir","permitir":return reply("Restringidos: "+strings.Join(p.Blocked,", "))
	case "antilink","antilinwat","antispam":
		m:=p.Link;if s.name=="antilinwat"{m=p.WhatsApp}else if s.name=="antispam"{m=p.Spam}
		return reply(fmt.Sprintf("%s: kick %s | warn %s | del %s",s.name,groupState(m.Kick),groupState(m.Warn),groupState(m.Del)))
	case "welcome","bye":
		on,template:=p.WelcomeOn,p.Welcome;if s.name=="bye"{on,template=p.ByeOn,p.Bye}
		return reply(s.name+": "+groupState(on)+"\n"+template+"\nVariables: {usuario}, {grupo}, {descripcion}, {miembros}, {fecha}, {hora}, {bot}")
	}
	return true
}

var externalLink = regexp.MustCompile("(?i)(https?://|www\\.)[a-z0-9.-]+\\.[a-z]{2,}|\\b[a-z0-9.-]+\\.(com|net|org|io|app|dev|me|info|co|mx)\\b")
var whatsappLink = regexp.MustCompile("(?i)\\b(chat\\.whatsapp\\.com|api\\.whatsapp\\.com|whatsapp\\.com|wa\\.me|whatsapp\\.net)\\b")
type spamEntry struct { id string; at time.Time }
type spamBucket struct { recent []spamEntry; blocked bool }
var repeatMu sync.Mutex
var repeats = map[string]spamBucket{}

func recordGroupSpam(key,id string,now time.Time)([]string,bool,bool) {
	repeatMu.Lock()
	defer repeatMu.Unlock()
	if len(repeats)>=1500 {
		for k,v:=range repeats{if len(v.recent)==0||now.Sub(v.recent[len(v.recent)-1].at)>=30*time.Second{delete(repeats,k)}}
		if len(repeats)>=1500{for k:=range repeats{delete(repeats,k);break}}
	}
	b:=repeats[key]
	recent:=[]spamEntry{}
	for _,entry:=range b.recent{if now.Sub(entry.at)<30*time.Second{recent=append(recent,entry)}}
	if len(recent)<=5{b.blocked=false}
	recent=append(recent,spamEntry{id:id,at:now})
	over:=len(recent)>5
	first:=over&&!b.blocked
	b.blocked=over
	if len(recent)>64{recent=recent[len(recent)-64:]}
	b.recent=recent
	repeats[key]=b
	if !over{return nil,false,false}
	if !first{return []string{id},true,false}
	ids:=[]string{}
	for _,entry:=range recent{ids=append(ids,entry.id)}
	return ids,true,true
}

// GroupGate applies moderation and command restrictions before dispatch.
func GroupGate(c *whatsmeow.Client,e *events.Message) bool {
	if !e.Info.IsGroup||e.Info.Chat.Server!=types.GroupServer{return false}
	p,err:=policyGet(e.Info.Chat.String())
	if err!=nil{fmt.Printf("[ SPIDER-MD ] Configuración de grupos: %v\n",err);return true}
	body:=groupBody(e)
	name,_,_:=groupParse(body,p)
	known:=commandHandlers[name]!=nil
	sender:=e.Info.Sender.ToNonAD().String()
	alt:=e.Info.SenderAlt.ToNonAD().String()
	muted:=groupContains(p.Muted,sender)||(!e.Info.SenderAlt.IsEmpty()&&groupContains(p.Muted,alt))
	m:=groupProtection{}
	text:=body
	if text==""{text=e.Message.GetImageMessage().GetCaption();if text==""{text=e.Message.GetVideoMessage().GetCaption()}}
	if whatsappLink.MatchString(text){m=p.WhatsApp}else if externalLink.MatchString(text){m=p.Link}
	spamIDs:=[]string{}
	spamOver:=false
	if p.Spam.enabled(){
		var first bool
		spamIDs,spamOver,first=recordGroupSpam(e.Info.Chat.String()+":"+sender,e.Info.ID,time.Now())
		if spamOver{m=groupProtection{m.Kick||(p.Spam.Kick&&first),m.Warn||(p.Spam.Warn&&first),m.Del||p.Spam.Del}}
	}
	status:=p.AntiStatus&&e.Message.GetGroupStatusMessageV2()!=nil
	botSignal:=p.AntiBots&&(e.Info.Sender.IsBot()||e.Info.SenderAlt.IsBot())
	restricted:=known&&(p.AdminOnly||len(p.Blocked)>0)
	if !muted&&!m.enabled()&&!status&&!restricted&&!botSignal&&!spamOver{return false}
	ctx,cancel:=context.WithTimeout(context.Background(),25*time.Second);defer cancel()
	info,err:=c.GetGroupInfo(ctx,e.Info.Chat)
	if err!=nil||info==nil{return restricted||muted}
	if groupHasAdmin(info,e.Info.Sender,e.Info.SenderAlt){return false}
	if botSignal {
		official,registryErr:=officialBots()
		if registryErr!=nil{botSignal=false}
		for _, member:=range info.Participants {
			if botSignal&&groupParticipantMatches(member,e.Info.Sender,e.Info.SenderAlt)&&!groupIsAdmin(member)&&!groupParticipantMatches(member,c.Store.GetJID(),c.Store.GetLID())&&!groupParticipantMatches(member,official...) {
				m.Del=true;m.Kick=true
				break
			}
		}
	}
	if muted||status||m.enabled()||spamOver{
		if groupHasAdmin(info,c.Store.GetJID(),c.Store.GetLID()){
			if muted||status||m.Del{
				ids:=[]string{e.Info.ID}
				if spamOver&&p.Spam.Del&&len(spamIDs)>0{ids=spamIDs}
				for _,id:=range ids{if _,err:=c.SendMessage(ctx,e.Info.Chat,c.BuildRevoke(e.Info.Chat,e.Info.Sender,id));err!=nil{fmt.Printf("[ SPIDER-MD ] Revocación: %v\n",err)}}
			}
			if m.Warn{
				key:=sender
				if member:=memberFor(info,e.Info.Sender,e.Info.SenderAlt);member!=nil{key=participantKey(*member)}
				count:=0
				_,err:=policyChange(e.Info.Chat.String(),func(p *groupPolicy){if p.Warnings==nil{p.Warnings=map[string]int{}};p.Warnings[key]++;count=p.Warnings[key]})
				if err==nil{groupReply(c,e,fmt.Sprintf("Advertencia %d: @%s. Mensaje contrario a las reglas del grupo.",count,e.Info.Sender.User),[]string{e.Info.Sender.String()},true)}else{fmt.Printf("[ SPIDER-MD ] Advertencia: %v\n",err)}
			}
			if m.Kick{if _,err:=c.UpdateGroupParticipants(ctx,e.Info.Chat,[]types.JID{e.Info.Sender},whatsmeow.ParticipantChangeRemove);err!=nil{fmt.Printf("[ SPIDER-MD ] Moderación: %v\n",err)}}
		}
		return true
	}
	if known&&(p.AdminOnly||groupContains(p.Blocked,canonicalGroupCommand(name))){groupReply(c,e,"Comando restringido a administradores.",nil,true);return true}
	return false
}

// HandleGroupEvent sends configured greetings for membership changes.
func HandleGroupEvent(c *whatsmeow.Client,e *events.GroupInfo) {
	if e==nil||e.JID.Server!=types.GroupServer||len(e.Join)+len(e.Leave)==0{return}
	p,err:=policyGet(e.JID.String());if err!=nil||(!p.WelcomeOn&&!p.ByeOn){return}
	ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
	info,err:=c.GetGroupInfo(ctx,e.JID);if err!=nil||info==nil{return}
	for _,batch:=range []struct{ids []types.JID;on bool;template,fallback string}{{e.Join,p.WelcomeOn,p.Welcome,"Bienvenido @{usuario} a {grupo}."},{e.Leave,p.ByeOn,p.Bye,"Hasta pronto @{usuario}, de {grupo}."}}{
		if !batch.on{continue}
		template:=batch.template;if template==""{template=batch.fallback}
		for _,id:=range batch.ids{
			if sameGroupID(id,c.Store.GetJID())||sameGroupID(id,c.Store.GetLID()){continue}
			now:=time.Now()
			text:=strings.NewReplacer("{usuario}",id.User,"{grupo}",info.Name,"{descripcion}",info.Topic,"{miembros}",fmt.Sprint(len(info.Participants)),"{fecha}",now.Format("2006-01-02"),"{hora}",now.Format("15:04"),"{bot}",config.BotName).Replace(template)
			if _,err:=c.SendMessage(ctx,e.JID,&waProto.Message{ExtendedTextMessage:&waProto.ExtendedTextMessage{Text:&text,ContextInfo:&waProto.ContextInfo{MentionedJID:[]string{id.String()}}}});err!=nil{fmt.Printf("[ SPIDER-MD ] Saludo: %v\n",err)}
		}
	}
}

// RunGroupApprovals polls only groups where an administrator enabled autosoli.
func RunGroupApprovals(ctx context.Context,c *whatsmeow.Client) {
	ticker:=time.NewTicker(45*time.Second)
	defer ticker.Stop()
	for {
		select {case <-ctx.Done():return;case <-ticker.C:}
		policyMu.Lock()
		data,err:=policyRead()
		policyMu.Unlock()
		if err!=nil{continue}
		for chat,p:=range data {
			if ctx.Err()!=nil{return}
			if !p.AutoApprove&&!p.AntiSubbots{continue}
			id,err:=types.ParseJID(chat);if err!=nil||id.Server!=types.GroupServer{continue}
			if p.AutoApprove{approveGroupRequests(ctx,c,id)}
			if p.AntiSubbots{enforceSubbots(ctx,c,id)}
		}
	}
}

func approveGroupRequests(parent context.Context,c *whatsmeow.Client,id types.JID) {
	ctx,cancel:=context.WithTimeout(parent,25*time.Second);defer cancel()
	info,err:=c.GetGroupInfo(ctx,id)
	if err!=nil||info==nil||!groupHasAdmin(info,c.Store.GetJID(),c.Store.GetLID()){return}
	pending,err:=c.GetGroupRequestParticipants(ctx,id)
	if err!=nil{return}
	targets:=[]types.JID{}
	for _,r:=range pending{if !r.JID.IsEmpty(){targets=append(targets,r.JID);if len(targets)>=20{break}}}
	if len(targets)==0{return}
	current,err:=policyGet(id.String());if err!=nil||!current.AutoApprove{return}
	if _,err:=c.UpdateGroupRequestParticipants(ctx,id,targets,whatsmeow.ParticipantChangeApprove);err!=nil{fmt.Printf("[ SPIDER-MD ] Solicitudes: %v\n",err)}
}

// Elaborado por: Sakura Chan
// (https://github.com/Lou-Nyx)
