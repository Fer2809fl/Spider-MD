package economia

import (
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types/events"
)

type CommandHandler func(*whatsmeow.Client, *events.Message, time.Time) bool

func HandlerFor(name string) CommandHandler {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "balance", "bal", "wallet", "dinero":
		return HandleBalance
	case "banco", "bank":
		return HandleBank
	case "deposit", "depositar":
		return HandleDepositar
	case "withdraw", "retirar":
		return HandleRetirar
	case "pay", "transferir":
		return HandleTransferir
	case "pt":
		return HandlePt
	case "historial":
		return HandleHistorial
	case "prestamo", "préstamo", "loan", "prestamos":
		return HandlePrestamo
	case "daily":
		return HandleDaily
	case "work", "trabajar":
		return HandleWork
	case "beg", "mendigar":
		return HandleBeg
	case "crime":
		return HandleCrime
	case "rob", "robar":
		return HandleRob
	case "slut":
		return HandleSlut
	case "hunt", "cazar":
		return HandleHunt
	case "minar", "mine":
		return HandleMinar
	case "pescar", "fish":
		return HandlePescar
	case "dig", "excavar":
		return HandleDig
	case "talar":
		return HandleTalar
	case "explorar":
		return HandleExplorar
	case "allw", "workall":
		return HandleAllw
	case "slots":
		return HandleSlots
	case "coinflip":
		return HandleCoinflip
	case "dice":
		return HandleDice
	case "shop", "tienda":
		return HandleShop
	case "buy", "comprar":
		return HandleBuy
	case "sell", "vender":
		return HandleSell
	case "mochila", "inv":
		return HandleMochila
	case "perfil":
		return HandlePerfil
	case "top":
		return HandleTop
	case "baltop":
		return HandleBaltop
	case "achievements", "logros":
		return HandleAchievements
	case "missions", "misiones":
		return HandleMissions
	case "streak":
		return HandleStreak
	case "coleccion":
		return HandleColeccion
	case "setbio":
		return HandleSetbio
	case "setcumple":
		return HandleSetcumple
	case "setedad":
		return HandleSetedad
	case "setfoto":
		return HandleSetfoto
	case "titulos":
		return HandleTitulos
	case "unlocks", "unlock":
		return HandleUnlocks
	case "use", "usar":
		return HandleUse
	case "masmorra":
		return HandleMasmorra
	default:
		return nil
	}
}

func HandlePt(c *whatsmeow.Client, ev *events.Message, at time.Time) bool {
	return handleCommand(c, ev, at, "pt")
}

func HandleHistorial(c *whatsmeow.Client, ev *events.Message, at time.Time) bool {
	return handleCommand(c, ev, at, "historial")
}
