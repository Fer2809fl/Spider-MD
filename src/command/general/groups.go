package general

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

type groupCommand struct {
	name, description, aliases string
	admin, botAdmin bool
}

func init() {
	for _, spec := range []groupCommand{
		{"open", "Permite escribir a todos.", "", true, true},
		{"close", "Restringe mensajes a administradores.", "", true, true},
		{"link", "Obtiene el enlace de invitación.", "enlace linkgrupo linkgp", true, true},
		{"resetlink", "Renueva el enlace de invitación.", "revoke restablecerlink nuevolink", true, true},
		{"setname", "Modifica el nombre del grupo.", "nombregrupo nuevonombre", true, true},
		{"setdesc", "Modifica la descripción del grupo.", "descgrupo nuevadesc", true, true},
		{"admins", "Lista administradores.", "adminlist listaadmins", false, false},
		{"infogrupo", "Consulta información del grupo.", "groupinfo gpinfo", false, false},
		{"tagall", "Menciona a los miembros.", "todos invocar everyone", true, false},
		{"hidetag", "Notifica a los miembros sin listar menciones.", "notificar n tag", true, false},
		{"sorteo", "Elige hasta diez miembros al azar.", "sorteoaleatorio draw", true, false},
		{"leave", "Hace salir al bot del grupo.", "salir", true, false},
		{"add", "Agrega participantes por número.", "agregar añadir anadir", true, true},
		{"kick", "Retira participantes.", "expulsar sacar ban", true, true},
		{"promote", "Concede administración.", "daradmin promover admin", true, true},
		{"demote", "Retira administración.", "quitaradmin degradar unadmin", true, true},
		{"del", "Elimina el mensaje citado.", "delete borrar", true, true},
		{"kicknum", "Retira hasta veinte miembros por código de país.", "kickcode kickpais kickcountry", true, true},
		{"tempmsg", "Configura mensajes temporales.", "ephemeral mensajestemporales", true, true},
	} {
		s := spec
		handler := func(c *whatsmeow.Client, e *events.Message, _ time.Time) bool {
			return handleGroupCommand(c, e, s)
		}
		Register(s.name, s.description, handler)
		registerCommandInfo(s.name, s.description, "Grupos")
		for _, alias := range strings.Fields(s.aliases) {
			commandHandlers[alias] = handler
			groupAliases[alias] = s.name
		}
	}
}

func groupBody(e *events.Message) string {
	if e == nil || e.Message == nil {
		return ""
	}
	body := e.Message.GetConversation()
	if body == "" {
		body = e.Message.GetExtendedTextMessage().GetText()
	}
	return strings.TrimSpace(body)
}

func groupArgs(body string) string {
	if i := strings.IndexAny(body, " \t\r\n"); i >= 0 {
		return strings.TrimSpace(body[i:])
	}
	return ""
}

func sameGroupID(a, b types.JID) bool {
	return !a.IsEmpty() && !b.IsEmpty() && a.ToNonAD() == b.ToNonAD()
}

func groupParticipantMatches(p types.GroupParticipant, ids ...types.JID) bool {
	for _, id := range ids {
		if sameGroupID(p.JID, id) || sameGroupID(p.LID, id) || sameGroupID(p.PhoneNumber, id) {
			return true
		}
	}
	return false
}

func groupIsAdmin(p types.GroupParticipant) bool {
	return p.IsAdmin || p.IsSuperAdmin
}

func groupHasAdmin(info *types.GroupInfo, ids ...types.JID) bool {
	for _, p := range info.Participants {
		if groupParticipantMatches(p, ids...) && groupIsAdmin(p) {
			return true
		}
	}
	return false
}

func groupReply(c *whatsmeow.Client, e *events.Message, text string, mentions []string, quote bool) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ci := &waProto.ContextInfo{MentionedJID: mentions}
	if quote {
		ci.StanzaID = &e.Info.ID
		ci.Participant = stringPointer(e.Info.Sender.String())
		ci.RemoteJID = stringPointer(e.Info.Chat.String())
	}
	_, err := c.SendMessage(ctx, e.Info.Chat, &waProto.Message{
		ExtendedTextMessage: &waProto.ExtendedTextMessage{Text: &text, ContextInfo: ci},
	})
	if err != nil {
		fmt.Printf("[ SPIDER-MD ] Error al responder comando de grupo: %v\n", err)
	}
	return true
}

func groupQuotedText(e *events.Message) string {
	q := e.Message.GetExtendedTextMessage().GetContextInfo().GetQuotedMessage()
	if q == nil {
		return ""
	}
	if text := q.GetConversation(); text != "" {
		return text
	}
	return q.GetExtendedTextMessage().GetText()
}

func groupDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func groupTargets(e *events.Message, args string, onlyNumbers bool) []types.JID {
	var result []types.JID
	seen := map[types.JID]bool{}
	add := func(id types.JID) {
		id = id.ToNonAD()
		if !id.IsEmpty() && (id.Server == types.DefaultUserServer || id.Server == types.HiddenUserServer) && !seen[id] {
			seen[id] = true
			result = append(result, id)
		}
	}
	if !onlyNumbers {
		ci := e.Message.GetExtendedTextMessage().GetContextInfo()
		for _, raw := range ci.GetMentionedJID() {
			if id, err := types.ParseJID(raw); err == nil {
				add(id)
			}
		}
		if len(result) == 0 && ci.GetParticipant() != "" {
			if id, err := types.ParseJID(ci.GetParticipant()); err == nil {
				add(id)
			}
		}
		if len(result) > 0 {
			return result
		}
	}
	for _, raw := range strings.Fields(strings.ReplaceAll(args, ",", " ")) {
		n := strings.TrimPrefix(raw, "+")
		if groupDigits(n) && len(n) >= 7 && len(n) <= 15 && n[0] != '0' {
			add(types.NewJID(n, types.DefaultUserServer))
		}
	}
	return result
}

func handleGroupCommand(c *whatsmeow.Client, e *events.Message, spec groupCommand) bool {
	body := groupBody(e)
	p, err := policyGet(e.Info.Chat.String())
	if err != nil { return true }
	_, args, explicit := groupParse(body, p)
	if !explicit && spec.admin { return groupReply(c,e,"Usa un prefijo para ejecutar este comando.",nil,true) }
	reply := func(text string) bool { return groupReply(c, e, text, nil, true) }
	if !e.Info.IsGroup || e.Info.Chat.Server != types.GroupServer {
		return reply("Este comando solo funciona en grupos.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	info, err := c.GetGroupInfo(ctx, e.Info.Chat)
	if err != nil || info == nil {
		return reply("No se pudo verificar la información y los permisos del grupo.")
	}
	own, ownLID := c.Store.GetJID(), c.Store.GetLID()
	botAdmin := groupHasAdmin(info, own, ownLID)
	if spec.admin && !groupHasAdmin(info, e.Info.Sender, e.Info.SenderAlt) {
		return reply("Solo los administradores del grupo pueden usar este comando.")
	}
	if spec.botAdmin && !botAdmin {
		return reply("Spider-MD necesita ser administrador del grupo.")
	}
	chat := e.Info.Chat
	var actionErr error
	switch spec.name {
	case "open", "close":
		actionErr = c.SetGroupAnnounce(ctx, chat, spec.name == "close")
	case "link", "resetlink":
		link, err := c.GetGroupInviteLink(ctx, chat, spec.name == "resetlink")
		if err != nil {
			return reply("No se pudo obtener el enlace del grupo.")
		}
		return reply(link)
	case "setname", "setdesc":
		limit := 100
		if spec.name == "setdesc" {
			limit = 2048
		}
		if args == "" || utf8.RuneCountInString(args) > limit {
			return reply(fmt.Sprintf("Uso: !%s <texto de 1 a %d caracteres>", spec.name, limit))
		}
		if spec.name == "setname" {
			actionErr = c.SetGroupName(ctx, chat, args)
		} else {
			actionErr = c.SetGroupDescription(ctx, chat, args)
		}
	case "admins", "infogrupo":
		lines, mentions := []string{}, []string{}
		for _, p := range info.Participants {
			if groupIsAdmin(p) && !p.JID.IsEmpty() {
				lines = append(lines, "@"+p.JID.User)
				mentions = append(mentions, p.JID.String())
			}
		}
		title := fmt.Sprintf("ADMINISTRADORES (%d)", len(lines))
		if spec.name == "infogrupo" {
			owner := "No disponible"
			if !info.OwnerJID.IsEmpty() {
				owner = "@"+info.OwnerJID.User
				mentions = append(mentions, info.OwnerJID.String())
			}
			created := "No disponible"
			if !info.GroupCreated.IsZero() {
				created = info.GroupCreated.Format(time.RFC3339)
			}
			yesNo := func(b bool) string { if b { return "Sí" }; return "No" }
			title = fmt.Sprintf("GRUPO: %s\nID: %s\nCreador: %s\nCreado: %s\nMiembros: %d\nBot administrador: %s\nSolo admins escriben: %s\nSolo admins editan: %s\nModo de incorporación: %s\nAprobación de ingreso: %s\nMensajes temporales: %d s\nDescripción: %s\n\n%s",
				info.Name, chat.String(), owner, created, len(info.Participants), yesNo(botAdmin), yesNo(info.IsAnnounce), yesNo(info.IsLocked), info.MemberAddMode, yesNo(info.IsJoinApprovalRequired), info.DisappearingTimer, info.Topic, title)
		}
		return groupReply(c, e, title+"\n"+strings.Join(lines, "\n"), mentions, true)
	case "tagall", "hidetag", "sorteo":
		pool := []types.JID{}
		for _, p := range info.Participants {
			if !p.JID.IsEmpty() && (spec.name != "sorteo" || !p.IsSuperAdmin) {
				pool = append(pool, p.JID)
			}
		}
		if len(pool) == 0 {
			return reply("No hay participantes disponibles.")
		}
		if spec.name == "sorteo" {
			count, _ := strconv.Atoi(args)
			if count < 1 { count = 1 }
			if count > 10 { count = 10 }
			rand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
			if count < len(pool) { pool = pool[:count] }
			args = "GANADORES DEL SORTEO"
		} else if args == "" {
			args = groupQuotedText(e)
			if args == "" && spec.name == "hidetag" {
				return reply("Uso: !hidetag <texto> o responde a un mensaje.")
			}
			if args == "" { args = "Aviso para todos los miembros" }
		}
		mentions, lines := []string{}, []string{}
		for _, id := range pool {
			mentions = append(mentions, id.String())
			lines = append(lines, "@"+id.User)
		}
		if spec.name != "hidetag" {
			args += "\n\n"+strings.Join(lines, "\n")
		}
		return groupReply(c, e, args, mentions, spec.name != "hidetag")
	case "leave":
		actionErr = c.LeaveGroup(ctx, chat)
		if actionErr == nil { return true }
	case "tempmsg":
		durations := map[string]time.Duration{"1m": time.Minute, "1h": time.Hour, "1d": 24*time.Hour, "24h": 24*time.Hour, "7d": 7*24*time.Hour, "90d": 90*24*time.Hour, "off": 0, "desactivar": 0}
		timer, ok := durations[strings.ToLower(args)]
		if !ok { return reply("Uso: !tempmsg 1m|1h|1d|24h|7d|90d|off") }
		actionErr = c.SetDisappearingTimer(ctx, chat, timer, time.Now())
	case "del":
		ci := e.Message.GetExtendedTextMessage().GetContextInfo()
		sender, err := types.ParseJID(ci.GetParticipant())
		if err != nil || sender.IsEmpty() || ci.GetStanzaID() == "" {
			return reply("Responde al mensaje que deseas borrar.")
		}
		if remote := ci.GetRemoteJID(); remote != "" && remote != chat.String() {
			return reply("El mensaje citado debe pertenecer a este grupo.")
		}
		_, actionErr = c.SendMessage(ctx, chat, c.BuildRevoke(chat, sender, ci.GetStanzaID()))
	case "add", "kick", "promote", "demote", "kicknum":
		return handleGroupParticipants(ctx, c, e, info, spec.name, args)
	}
	if actionErr != nil {
		fmt.Printf("[ SPIDER-MD ] %s rechazado: %v\n", spec.name, actionErr)
		return reply("WhatsApp no completó la operación.")
	}
	return reply("Operación completada: "+spec.name)
}

func handleGroupParticipants(ctx context.Context, c *whatsmeow.Client, e *events.Message, info *types.GroupInfo, name, args string) bool {
	reply := func(text string) bool { return groupReply(c, e, text, nil, true) }
	actions := map[string]whatsmeow.ParticipantChange{
		"add": whatsmeow.ParticipantChangeAdd, "kick": whatsmeow.ParticipantChangeRemove,
		"kicknum": whatsmeow.ParticipantChangeRemove, "promote": whatsmeow.ParticipantChangePromote,
		"demote": whatsmeow.ParticipantChangeDemote,
	}
	own, lid := c.Store.GetJID(), c.Store.GetLID()
	targets := groupTargets(e, args, name == "add")
	if name == "kicknum" {
		code := strings.TrimPrefix(args, "+")
		if !groupDigits(code) || len(code) > 4 {
			return reply("Uso: !kicknum <código de país>")
		}
		targets = nil
		for _, p := range info.Participants {
			phone := p.PhoneNumber
			if phone.IsEmpty() && p.JID.Server == types.DefaultUserServer { phone = p.JID }
			if !groupIsAdmin(p) && !groupParticipantMatches(p, own, lid) && phone.Server == types.DefaultUserServer && strings.HasPrefix(phone.User, code) {
				targets = append(targets, p.JID)
				if len(targets) == 20 { break }
			}
		}
	}
	if len(targets) == 0 { return reply("Indica un número, una mención o responde al mensaje del miembro; no hay objetivos válidos.") }
	var valid []types.JID
	var notes []string
	seen := map[types.JID]bool{}
	for _, target := range targets {
		var found *types.GroupParticipant
		for i := range info.Participants {
			if groupParticipantMatches(info.Participants[i], target) {
				found = &info.Participants[i]
				break
			}
		}
		id := target
		if name == "add" {
			if found != nil { notes = append(notes, target.User+": ya pertenece al grupo"); continue }
		} else {
			if found == nil { notes = append(notes, target.User+": no pertenece al grupo"); continue }
			id = found.JID
			if groupParticipantMatches(*found, own, lid) || found.IsSuperAdmin {
				notes = append(notes, target.User+": objetivo protegido"); continue
			}
			if (name == "promote" && groupIsAdmin(*found)) || (name == "demote" && !groupIsAdmin(*found)) {
				notes = append(notes, target.User+": ya tiene el estado solicitado"); continue
			}
		}
		if !id.IsEmpty() && !seen[id] { seen[id] = true; valid = append(valid, id) }
	}
	if len(valid) > 20 { return reply("Máximo 20 objetivos por operación.") }
	if len(valid) > 0 {
		result, err := c.UpdateGroupParticipants(ctx, e.Info.Chat, valid, actions[name])
		if err != nil {
			fmt.Printf("[ SPIDER-MD ] %s: %v\n", name, err)
			notes = append(notes, "WhatsApp rechazó la operación.")
		} else {
			if len(result) == 0 { notes = append(notes, "WhatsApp no devolvió resultados individuales.") }
			for _, p := range result {
				if p.Error != 0 || p.AddRequest != nil {
					notes = append(notes, fmt.Sprintf("%s: no completado (código %d)", p.JID.User, p.Error))
				} else {
					notes = append(notes, p.JID.User+": completado")
				}
			}
		}
	}
	return reply(strings.Join(notes, "\n"))
}

// Elaborado por: Sakura Chan
// (https://github.com/Lou-Nyx)
