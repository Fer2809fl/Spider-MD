package general

import (
	"testing"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func TestGroupArgsPreserveCase(t *testing.T) {
	if got := groupArgs("!setname Nuevo Nombre"); got != "Nuevo Nombre" {
		t.Fatalf("got %q", got)
	}
	if got := groupArgs("!open"); got != "" {
		t.Fatalf("unexpected args: %q", got)
	}
}

func TestGroupAdminIdentity(t *testing.T) {
	pn := types.NewJID("5215551234567", types.DefaultUserServer)
	lid := types.NewJID("123456789", types.HiddenUserServer)
	info := &types.GroupInfo{Participants: []types.GroupParticipant{
		{JID: lid, PhoneNumber: pn, LID: lid, IsAdmin: true},
	}}
	if !groupHasAdmin(info, pn) || !groupHasAdmin(info, lid) {
		t.Fatal("both verified addresses must resolve to the administrator")
	}
	if groupHasAdmin(info, types.NewJID("123456789", types.DefaultUserServer)) {
		t.Fatal("identical digits in different JID namespaces must not authorize")
	}
	if groupHasAdmin(info, types.JID{}) {
		t.Fatal("empty identity must not authorize")
	}
	info.Participants[0].IsAdmin = false
	if groupHasAdmin(info, lid) {
		t.Fatal("ordinary member must not authorize")
	}
}

func TestGroupTargets(t *testing.T) {
	e := &events.Message{Message: &waProto.Message{}}
	got := groupTargets(e, "+5215551234567, 5215551234567 invalid 123", true)
	if len(got) != 1 || got[0].User != "5215551234567" || got[0].Server != types.DefaultUserServer {
		t.Fatalf("unexpected targets: %v", got)
	}
}

func TestGroupRegistrations(t *testing.T) {
	for _, name := range []string{
		"open", "close", "link", "resetlink", "setname", "setdesc", "admins",
		"infogrupo", "tagall", "hidetag", "sorteo", "leave", "add", "kick",
		"promote", "demote", "del", "kicknum", "tempmsg", "enlace", "expulsar",
	} {
		if commandHandlers[name] == nil {
			t.Errorf("missing command %q", name)
		}
	}
}

// Elaborado por: Sakura Chan
// (https://github.com/Lou-Nyx)
