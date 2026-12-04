package general

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Fer2809fl/Spider-MD/config"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

type groupCouple struct { A, B string }
type groupProposal struct { From, To string; Expires time.Time }

func init() {
	Register("parejas","Muestra parejas registradas del grupo.",handleCouples)
	registerCommandInfo("parejas","Muestra parejas registradas del grupo.","Grupos")
	for _,alias:=range []string{"casados","couples","matrimonios"} {
		commandHandlers[alias]=handleCouples
		groupAliases[alias]="parejas"
	}
}

func participantKey(p types.GroupParticipant) string {
	for _,id:=range []types.JID{p.PhoneNumber,p.LID,p.JID} {
		if !id.IsEmpty(){return id.ToNonAD().String()}
	}
	return ""
}

func memberFor(info *types.GroupInfo,ids ...types.JID) *types.GroupParticipant {
	for i:=range info.Participants {
		if groupParticipantMatches(info.Participants[i],ids...){return &info.Participants[i]}
	}
	return nil
}

func memberByKey(info *types.GroupInfo,key string) *types.GroupParticipant {
	id,err:=types.ParseJID(key)
	if err!=nil{return nil}
	return memberFor(info,id)
}

func coupleHas(p groupCouple,id string)bool{return p.A==id||p.B==id}

func memberHasKey(p *types.GroupParticipant,key string)bool {
	id,err:=types.ParseJID(key)
	return p!=nil&&err==nil&&groupParticipantMatches(*p,id)
}

func handleCouples(c *whatsmeow.Client,e *events.Message,_ time.Time)bool{
	reply:=func(t string)bool{return groupReply(c,e,t,nil,true)}
	if !e.Info.IsGroup||e.Info.Chat.Server!=types.GroupServer{return reply("Solo disponible en grupos.")}
	p,err:=policyGet(e.Info.Chat.String());if err!=nil{return reply("No se pudo leer el registro.")}
	_,args,explicit:=groupParse(groupBody(e),p)
	ctx,cancel:=context.WithTimeout(context.Background(),25*time.Second);defer cancel()
	info,err:=c.GetGroupInfo(ctx,e.Info.Chat);if err!=nil||info==nil{return reply("No se pudo consultar el grupo.")}
	if args==""{
		lines,mentions:=[]string{},[]string{}
		seen:=map[string]bool{}
		for _,pair:=range p.Couples {
			a,b:=memberByKey(info,pair.A),memberByKey(info,pair.B)
			if a==nil||b==nil||a.JID==b.JID||a.JID.IsEmpty()||b.JID.IsEmpty(){continue}
			keyA,keyB:=a.JID.String(),b.JID.String()
			if seen[keyA]||seen[keyB]{continue};seen[keyA]=true;seen[keyB]=true
			lines=append(lines,"@"+a.JID.User+" + @"+b.JID.User)
			mentions=append(mentions,keyA,keyB)
			if len(lines)==30{break}
		}
		if len(lines)==0{return reply("No hay parejas registradas en este grupo.")}
		return groupReply(c,e,fmt.Sprintf("PAREJAS (%d)\n%s",len(lines),strings.Join(lines,"\n")),mentions,true)
	}
	if !explicit{return reply("Usa un prefijo para modificar el registro.")}
	self:=memberFor(info,e.Info.Sender,e.Info.SenderAlt)
	if self==nil{return reply("No se pudo verificar tu identidad.")}
	me:=participantKey(*self);if me==""{return reply("Identidad no disponible.")}
	fields:=strings.Fields(args);action:=strings.ToLower(fields[0])
	if action=="salir"||action=="cancelar"{
		_,err:=policyChange(e.Info.Chat.String(),func(p *groupPolicy){
			next:=[]groupCouple{};for _,pair:=range p.Couples{if action!="salir"||(!memberHasKey(self,pair.A)&&!memberHasKey(self,pair.B)){next=append(next,pair)}};p.Couples=next
			pending:=[]groupProposal{};for _,proposal:=range p.Proposals{if !memberHasKey(self,proposal.From)&&!memberHasKey(self,proposal.To){pending=append(pending,proposal)}};p.Proposals=pending
		})
		if err!=nil{return reply("No se pudo actualizar el registro.")};return reply("Registro actualizado.")
	}
	if action!="registrar"&&action!="aceptar"{return reply("Uso: !parejas | !parejas registrar @miembro | !parejas aceptar @miembro | !parejas cancelar | !parejas salir")}
	targets:=groupTargets(e,groupArgs(args),false)
	if len(targets)!=1{return reply("Indica exactamente un miembro.")}
	other:=memberFor(info,targets[0]);if other==nil||groupParticipantMatches(*other,e.Info.Sender,e.Info.SenderAlt)||groupParticipantMatches(*other,c.Store.GetJID(),c.Store.GetLID()){return reply("Elige otro miembro del grupo.")}
	them:=participantKey(*other);if them==""{return reply("Identidad no disponible.")}
	now:=time.Now();result:=""
	_,err=policyChange(e.Info.Chat.String(),func(p *groupPolicy){
		for _,pair:=range p.Couples{
			if memberHasKey(self,pair.A)||memberHasKey(self,pair.B)||memberHasKey(other,pair.A)||memberHasKey(other,pair.B){result="Alguno ya tiene pareja registrada.";return}
		}
		valid:=[]groupProposal{}
		accepted:=false
		for _,proposal:=range p.Proposals{
			if !proposal.Expires.After(now){continue}
			if memberHasKey(other,proposal.From)&&memberHasKey(self,proposal.To)&&action=="aceptar"{accepted=true;continue}
			if action=="registrar"&&memberHasKey(self,proposal.From){continue}
			valid=append(valid,proposal)
		}
		p.Proposals=valid
		if action=="aceptar"{
			if !accepted{result="No existe una solicitud vigente de ese miembro.";return}
			p.Couples=append(p.Couples,groupCouple{A:me,B:them})
			result="Pareja registrada con aceptación de ambos miembros.";return
		}
		if len(p.Proposals)>=500{result="Hay demasiadas solicitudes pendientes.";return}
		p.Proposals=append(p.Proposals,groupProposal{From:me,To:them,Expires:now.Add(24*time.Hour)})
		result="@"+other.JID.User+", puedes aceptar con !parejas aceptar @"+self.JID.User+". La solicitud vence en 24 horas."
	})
	if err!=nil{return reply("No se pudo guardar el registro.")}
	return groupReply(c,e,result,[]string{other.JID.String(),self.JID.String()},true)
}

// The official list is provisioned by the bot operator, not inferred from message content.
var officialBotsPath=filepath.Join(filepath.Dir(config.DatabasePath),"official-subbots.json")

func officialBots()([]types.JID,error){
	b,err:=os.ReadFile(officialBotsPath)
	if os.IsNotExist(err){return nil,nil}
	if err!=nil{return nil,err}
	var raw []string
	if err=json.Unmarshal(b,&raw);err!=nil{return nil,err}
	ids:=[]types.JID{}
	for _,s:=range raw{
		id,err:=types.ParseJID(s)
		if err!=nil||id.IsEmpty()||(id.Server!=types.DefaultUserServer&&id.Server!=types.HiddenUserServer)||!groupDigits(id.User){return nil,fmt.Errorf("invalid official subbot identity")}
		id=id.ToNonAD();duplicate:=false
		for _,prev:=range ids{if prev==id{duplicate=true;break}}
		if !duplicate{ids=append(ids,id)}
	}
	return ids,nil
}

func redundantSubbots(info *types.GroupInfo,official []types.JID,own,lid types.JID)[]types.JID{
	// Keep the current bot. If an official administrator is present, preserve it too.
	foundOwn:=false
	for _,p:=range info.Participants{if groupParticipantMatches(p,own,lid){foundOwn=true;break}}
	if !foundOwn{return nil}
	targets:=[]types.JID{}
	for _,p:=range info.Participants{
		if p.JID.IsEmpty()||groupIsAdmin(p)||groupParticipantMatches(p,own,lid){continue}
		if groupParticipantMatches(p,official...){targets=append(targets,p.JID);if len(targets)==20{break}}
	}
	return targets
}

func enforceSubbots(parent context.Context,c *whatsmeow.Client,chat types.JID){
	p,err:=policyGet(chat.String());if err!=nil||!p.AntiSubbots{return}
	official,err:=officialBots();if err!=nil||len(official)==0{return}
	ctx,cancel:=context.WithTimeout(parent,25*time.Second);defer cancel()
	info,err:=c.GetGroupInfo(ctx,chat)
	if err!=nil||info==nil||!groupHasAdmin(info,c.Store.GetJID(),c.Store.GetLID()){return}
	targets:=redundantSubbots(info,official,c.Store.GetJID(),c.Store.GetLID())
	if len(targets)==0{return}
	p,err=policyGet(chat.String());if err!=nil||!p.AntiSubbots{return}
	result,err:=c.UpdateGroupParticipants(ctx,chat,targets,whatsmeow.ParticipantChangeRemove)
	if err!=nil{fmt.Printf("[ SPIDER-MD ] Anti subbots: %v\n",err);return}
	for _,r:=range result{if r.Error!=0{fmt.Printf("[ SPIDER-MD ] Anti subbots: código %d\n",r.Error)}}
}

// Elaborado por: Sakura Chan
// (https://github.com/Lou-Nyx)
