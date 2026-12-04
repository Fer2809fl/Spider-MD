package economia

import (
	"time"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types/events"
)

func HandleSetcumple(c *whatsmeow.Client, ev *events.Message, at time.Time) bool { return handleCommand(c, ev, at, "setcumple") }
