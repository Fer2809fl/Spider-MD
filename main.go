package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/mdp/qrterminal/v3"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

type pairingMode int

const (
	pairByQR pairingMode = iota
	pairByCode
)

type spiderBot struct {
	client *whatsmeow.Client
}

func main() {
	printBanner()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	mode, phone, err := choosePairingMode()
	if err != nil {
		fatal("No se pudo seleccionar la vinculación: %v", err)
	}

	if err := os.MkdirAll("storage", 0o700); err != nil {
		fatal("No se pudo crear storage: %v", err)
	}

	dbPath := strings.TrimSpace(os.Getenv("SPIDER_DB_PATH"))
	if dbPath == "" {
		dbPath = filepath.Join("storage", "spider.db")
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil && filepath.Dir(dbPath) != "." {
		fatal("No se pudo crear la carpeta de la sesión: %v", err)
	}

	dbLog := waLog.Stdout("SPIDER-DB", "ERROR", true)
	container, err := sqlstore.New(ctx, "sqlite3", "file:"+dbPath+"?_foreign_keys=on", dbLog)
	if err != nil {
		fatal("No se pudo abrir la base de sesión: %v", err)
	}
	defer container.Close()

	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		fatal("No se pudo cargar el dispositivo: %v", err)
	}

	client := whatsmeow.NewClient(device, waLog.Stdout("SPIDER-WA", "WARN", true))
	bot := &spiderBot{client: client}
	client.AddEventHandler(bot.handleEvent)

	if err := bot.connect(ctx, mode, phone); err != nil {
		fatal("Error de conexión: %v", err)
	}

	printConnected(client)
	<-ctx.Done()

	fmt.Println()
	fmt.Println(style.dim + "[ SPIDER ] Cerrando conexión de forma segura..." + style.reset)
	client.Disconnect()
}

type terminalStyle struct {
	red, cyan, white, dim, green, magenta, purple, yellow, blue, reset string
}

var style = terminalStyle{
	red:     "\\033[38;5;196m",
	cyan:    "\\033[38;5;51m",
	white:   "\\033[38;5;255m",
	dim:     "\\033[38;5;244m",
	green:   "\\033[38;5;82m",
	magenta: "\\033[38;5;201m",
	purple:  "\\033[38;5;141m",
	yellow:  "\\033[38;5;220m",
	blue:    "\\033[38;5;39m",
	reset:   "\\033[0m",
}

func printBanner() {
	fmt.Println()
	fmt.Println(style.purple + "  ⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿" + style.reset)
	fmt.Println(style.cyan + "  ⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿" + style.reset)
	fmt.Println()
	fmt.Println(style.blue + "             .  .  .  .  .  .  .")
	fmt.Println("          .  .  .  .  .  .  .  .  .")
	fmt.Println(style.cyan + "       .----.                 .----.")
	fmt.Println("      / .--. \\_______________/ .--. \\")
	fmt.Println("     / /    \\  .-----------.  /    \\ \\")
	fmt.Println(style.magenta + "    / /      \\ |  SPIDER   | /      \\ \\")
	fmt.Println(style.purple + "   /_/________\\|____MD_____ |/________\\_\\")
	fmt.Println(style.cyan + "        \\       /  /   \\  \\       /")
	fmt.Println("         \\_____/__/     \\__\\_____/")
	fmt.Println(style.blue + "          .  .  .  .  .  .  .  .")
	fmt.Println("             .  .  .  .  .  .")
	fmt.Println(style.reset)
	fmt.Println(style.red + "       S" + style.yellow + "P" + style.green + "I" + style.cyan + "D" + style.blue + "E" + style.magenta + "R" + style.white + "  " + style.purple + "M" + style.cyan + "D" + style.reset)
	fmt.Println(style.white + "       W H A T S A P P   A U T O M A T I O N" + style.reset)
	fmt.Println(style.dim + "       ──┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄──" + style.reset)
	fmt.Println(style.magenta + "  ⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿⠿" + style.reset)
	fmt.Println()
}

func choosePairingMode() (pairingMode, string, error) {
	reader := bufio.NewReader(os.Stdin)
	fmt.Println(style.white + "  MÉTODO DE VINCULACIÓN" + style.reset)
	fmt.Println(style.dim + "  [1] Código QR")
	fmt.Println("  [2] Código de vinculación (número de teléfono)" + style.reset)
	fmt.Print(style.cyan + "\n  Selecciona [1/2]: " + style.reset)

	choice, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, os.ErrClosed) {
		return pairByQR, "", err
	}
	choice = strings.TrimSpace(choice)
	if choice == "" || choice == "1" {
		return pairByQR, "", nil
	}
	if choice != "2" {
		return pairByQR, "", fmt.Errorf("opción no válida: %q", choice)
	}

	fmt.Print(style.cyan + "  Número con código de país, sin + ni espacios: " + style.reset)
	phone, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, os.ErrClosed) {
		return pairByCode, "", err
	}
	phone = strings.TrimSpace(phone)
	digits := strings.Builder{}
	for _, r := range phone {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	if digits.Len() < 7 || strings.HasPrefix(digits.String(), "0") {
		return pairByQR, "", errors.New("número inválido: incluye el código de país y no uses un cero inicial")
	}
	return pairByCode, digits.String(), nil
}

func (b *spiderBot) connect(ctx context.Context, mode pairingMode, phone string) error {
	// An existing linked device is reused; the QR/code menu is only needed once.
	if b.client.Store.ID != nil {
		fmt.Println(style.green + "[ SESSION ] Sesión guardada encontrada. Reconectando..." + style.reset)
		return b.client.Connect()
	}

	qrChan, err := b.client.GetQRChannel(ctx)
	if err != nil {
		return fmt.Errorf("no se pudo preparar la vinculación: %w", err)
	}
	if err := b.client.Connect(); err != nil {
		return fmt.Errorf("no se pudo abrir la conexión de WhatsApp: %w", err)
	}

	fmt.Println(style.cyan + "\n[ LINK ] Esperando respuesta de WhatsApp..." + style.reset)
	if mode == pairByCode {
		first, ok := <-qrChan
		if !ok {
			return errors.New("WhatsApp cerró el canal de vinculación")
		}
		if first.Event == "error" {
			return fmt.Errorf("WhatsApp rechazó la vinculación: %w", first.Error)
		}
		if first.Event != "code" {
			return fmt.Errorf("evento de vinculación inesperado: %s", first.Event)
		}

		code, err := b.client.PairPhone(ctx, phone, true, whatsmeow.PairClientChrome, "Chrome (Linux)")
		if err != nil {
			return fmt.Errorf("no se pudo generar el código: %w", err)
		}
		fmt.Println()
		fmt.Println(style.red + "  +----------------------------------------+" + style.reset)
		fmt.Println(style.red + "  |         SPIDER - PAIRING CODE          |" + style.reset)
		fmt.Println(style.white + "  |                 " + code + "                 |" + style.reset)
		fmt.Println(style.red + "  +----------------------------------------+" + style.reset)
		fmt.Println(style.dim + "  WhatsApp > Dispositivos vinculados > Vincular con número" + style.reset)
	} else {
		fmt.Println(style.white + "  Escanea este código desde WhatsApp:" + style.reset)
	}

	for item := range qrChan {
		switch item.Event {
		case "code":
			if mode == pairByQR {
				fmt.Println()
				if err := qrterminal.GenerateHalfBlock(item.Code, qrterminal.L, os.Stdout); err != nil {
					fmt.Printf("%s[ QR ] No se pudo dibujar el QR: %v%s\n", style.red, err, style.reset)
					fmt.Println("Código QR:", item.Code)
				}
				fmt.Println(style.dim + "WhatsApp > Dispositivos vinculados > Vincular un dispositivo" + style.reset)
			}
		case "success":
			fmt.Println(style.green + "\n[ LINK ] WhatsApp vinculado correctamente." + style.reset)
			return nil
		case "timeout":
			return errors.New("el código QR expiró; reinicia Spider-MD para generar otro")
		case "error":
			if item.Error != nil {
				return fmt.Errorf("error durante la vinculación: %w", item.Error)
			}
			return errors.New("error durante la vinculación")
		case "err-client-outdated":
			return errors.New("WhatsApp requiere una versión más reciente del cliente")
		case "err-scanned-without-multidevice":
			return errors.New("activa los dispositivos vinculados y vuelve a escanear")
		}
	}

	if b.client.Store.ID == nil {
		return errors.New("el canal terminó antes de completar la vinculación")
	}
	return nil
}

func (b *spiderBot) handleEvent(raw any) {
	switch evt := raw.(type) {
	case *events.Message:
		receivedAt := time.Now()
		if evt.Info.IsFromMe {
			return
		}

		body := strings.TrimSpace(evt.Message.GetConversation())
		if body == "" && evt.Message.GetExtendedTextMessage() != nil {
			body = strings.TrimSpace(evt.Message.GetExtendedTextMessage().GetText())
		}
		command := strings.ToLower(body)
		if command != "!ping" && command != ".ping" && command != "ping" {
			return
		}

		messageAge := time.Duration(0)
		if !evt.Info.Timestamp.IsZero() {
			messageAge = time.Since(evt.Info.Timestamp)
			if messageAge < 0 {
				messageAge = 0
			}
		}

		// Processing is measured from event dispatch to response construction.
		// Message age is measured from WhatsApp's message timestamp to handling.
		processing := time.Since(receivedAt)
		reply := fmt.Sprintf(
			"╭─「 SPIDER-MD / PING 」\n"+
				"│ BOT PING     : %s\n"+
				"│ PROCESS      : %s\n"+
				"│ STATUS       : ONLINE\n"+
				"╰────────────────────",
			formatLatency(messageAge),
			formatLatency(processing),
		)

		sendCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if _, err := b.client.SendMessage(sendCtx, evt.Info.Chat, &waProto.Message{
			Conversation: proto.String(reply),
		}); err != nil {
			fmt.Printf("%s[ PING ] No se pudo responder: %v%s\n", style.red, err, style.reset)
		}
	}
}

func formatLatency(d time.Duration) string {
	if d < time.Millisecond {
		return fmt.Sprintf("%d µs", d.Microseconds())
	}
	return fmt.Sprintf("%.2f ms", float64(d.Microseconds())/1000)
}

func printConnected(client *whatsmeow.Client) {
	fmt.Println()
	fmt.Println(style.green + "  ╭──────────────────────────────────────╮")
	fmt.Println("  │       SPIDER-MD :: SYSTEM ONLINE     │")
	fmt.Println("  ╰──────────────────────────────────────╯" + style.reset)
	if client.Store.ID != nil {
		fmt.Printf("%s  DEVICE  : %s%s\n", style.dim, client.Store.ID.String(), style.reset)
	}
	fmt.Println(style.white + "  COMMAND : !ping" + style.reset)
	fmt.Println(style.dim + "  Esperando mensajes de WhatsApp..." + style.reset)
	fmt.Println()
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "%s[ FATAL ] %s%s\n", style.red, fmt.Sprintf(format, args...), style.reset)
	os.Exit(1)
}

