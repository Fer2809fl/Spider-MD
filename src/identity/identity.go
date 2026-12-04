package identity

import (
	"context"
	"strings"

	"github.com/Fer2809fl/Spider-MD/config"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func Normalize(jid types.JID) types.JID {
	return jid.ToNonAD()
}

func NormalizeString(value string) string {
	value = strings.TrimSpace(value)
	if at := strings.IndexByte(value, '@'); at >= 0 {
		user := strings.SplitN(value[:at], ":", 2)[0]
		return user + value[at:]
	}
	return strings.SplitN(value, ":", 2)[0]
}

func IsLID(jid types.JID) bool {
	return jid.Server == types.HiddenUserServer
}

func PhoneJID(number string) types.JID {
	number = digits(number)
	if number == "" {
		return types.JID{}
	}
	return types.JID{User: number, Server: types.DefaultUserServer}
}

func ResolvePN(ctx context.Context, client *whatsmeow.Client, jid types.JID) types.JID {
	jid = Normalize(jid)
	if jid.IsEmpty() || !IsLID(jid) || client == nil || client.Store == nil || client.Store.LIDs == nil {
		return jid
	}
	pn, err := client.Store.LIDs.GetPNForLID(ctx, jid)
	if err == nil && !pn.IsEmpty() {
		return Normalize(pn)
	}
	return jid
}

func ResolveLID(ctx context.Context, client *whatsmeow.Client, jid types.JID) types.JID {
	jid = Normalize(jid)
	if jid.IsEmpty() || IsLID(jid) || client == nil || client.Store == nil || client.Store.LIDs == nil {
		return jid
	}
	lid, err := client.Store.LIDs.GetLIDForPN(ctx, jid)
	if err == nil && !lid.IsEmpty() {
		return Normalize(lid)
	}
	return types.JID{}
}

func Pair(ctx context.Context, client *whatsmeow.Client, jid types.JID) []types.JID {
	jid = Normalize(jid)
	if jid.IsEmpty() {
		return nil
	}
	seen := map[string]bool{}
	out := make([]types.JID, 0, 2)
	add := func(value types.JID) {
		value = Normalize(value)
		if !value.IsEmpty() && !seen[value.String()] {
			seen[value.String()] = true
			out = append(out, value)
		}
	}
	add(jid)
	if IsLID(jid) {
		add(ResolvePN(ctx, client, jid))
	} else {
		add(ResolveLID(ctx, client, jid))
	}
	return out
}

func ResolveSender(ctx context.Context, client *whatsmeow.Client, ev *events.Message) types.JID {
	if ev == nil {
		return types.JID{}
	}
	sender := Normalize(ev.Info.Sender)
	alt := Normalize(ev.Info.SenderAlt)
	if IsLID(sender) && !alt.IsEmpty() && !IsLID(alt) {
		return alt
	}
	return ResolvePN(ctx, client, sender)
}

func OwnerIDs(ctx context.Context, client *whatsmeow.Client) []types.JID {
	return Pair(ctx, client, PhoneJID(config.OwnerNumber))
}

func IsOwner(ctx context.Context, client *whatsmeow.Client, ev *events.Message) bool {
	if ev == nil {
		return false
	}
	owner := map[string]bool{}
	for _, jid := range OwnerIDs(ctx, client) {
		owner[jid.String()] = true
	}
	candidates := []types.JID{Normalize(ev.Info.Sender), Normalize(ev.Info.SenderAlt)}
	for _, candidate := range candidates {
		if candidate.IsEmpty() {
			continue
		}
		for _, equivalent := range Pair(ctx, client, candidate) {
			if owner[equivalent.String()] {
				return true
			}
		}
	}
	return false
}

func Display(ctx context.Context, client *whatsmeow.Client, jid types.JID) string {
	pair := Pair(ctx, client, jid)
	if len(pair) == 0 {
		return "JID no disponible"
	}
	if len(pair) == 1 {
		return pair[0].String()
	}
	if IsLID(pair[0]) {
		return pair[1].String() + " ↔ " + pair[0].String()
	}
	return pair[0].String() + " ↔ " + pair[1].String()
}

func digits(value string) string {
	var b strings.Builder
	for _, r := range value {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
