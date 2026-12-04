package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/Fer2809fl/Spider-MD/config"
	"github.com/Fer2809fl/Spider-MD/src/identity"
	pingcmd "github.com/Fer2809fl/Spider-MD/src/command/general"
	economiacmd "github.com/Fer2809fl/Spider-MD/src/command/economia"
	desarrollocmd "github.com/Fer2809fl/Spider-MD/src/command/desarrollo"
	"github.com/mdp/qrterminal/v3"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"

)

type pairingMode int

const (
	pairByQR pairingMode = iota
	pairByCode
)

type spiderBot struct {
	client      *whatsmeow.Client
	connected   chan struct{}
	loggedOut   chan struct{}
	connectedOnce sync.Once
	startedAt time.Time
	seenMu sync.Mutex
	seenMessages map[string]struct{}
}

func main() {
	printBanner()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := os.MkdirAll("storage", 0o700); err != nil {
		fatal("No se pudo crear storage: %v", err)
	}

	dbPath := filepath.Clean(config.DatabasePath)
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil && filepath.Dir(dbPath) != "." {
		fatal("No se pudo crear la carpeta de la sesión: %v", err)
	}

	dbLog := waLog.Stdout("SPIDER-DB", "ERROR", true)
	container, err := sqlstore.New(ctx, "sqlite3", "file:"+dbPath+"?_foreign_keys=on", dbLog)
	if err != nil {
		fatal("No se pudo abrir la base de sesión: %v", err)
	}
	defer container.Close()

	if err := economiacmd.Init(dbPath); err != nil {
		fatal("No se pudo inicializar la economía: %v", err)
	}
	for _, name := range economiacmd.CommandNames() {
		if handler := economiacmd.HandlerFor(name); handler != nil {
			pingcmd.Register(name, economiacmd.DescriptionFor(name), pingcmd.CommandHandler(handler))
		}
	}

	desarrollocmd.RegisterCommands(func(name, description, category string, handler func(*whatsmeow.Client, *events.Message, time.Time) bool) {
		pingcmd.RegisterWithCategory(name, description, category, pingcmd.CommandHandler(handler))
	})
	desarrollocmd.SetUnregister(pingcmd.Unregister)

	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		fatal("No se pudo cargar el dispositivo: %v", err)
	}

	mode, phone := pairByQR, ""
	if device.ID == nil {
		mode, phone, err = choosePairingMode()
		if err != nil {
			fatal("No se pudo seleccionar la vinculación: %v", err)
		}
	} else {
		fmt.Println(style.green + "[ SESSION ] Sesión guardada encontrada. Se reconectará automáticamente." + style.reset)
	}

	client := whatsmeow.NewClient(device, waLog.Stdout("SPIDER-WA", "ERROR", true))
	bot := &spiderBot{
		client:    client,
		connected: make(chan struct{}, 1),
		loggedOut: make(chan struct{}, 1),
		startedAt: time.Now(),
		seenMessages: make(map[string]struct{}),
	}
	client.AddEventHandler(bot.handleEvent)

	if err := bot.connect(ctx, mode, phone); err != nil {
		fatal("Error de conexión: %v", err)
	}

	printConnected(client)
	go pingcmd.RunGroupApprovals(ctx, client)
	select {
	case <-ctx.Done():
		fmt.Println()
		fmt.Println(style.dim + "[ SPIDER ] Cerrando conexión; la sesión se conservará." + style.reset)
	case <-bot.loggedOut:
		fmt.Println()
		fmt.Println(style.red + "[ SESSION ] La cuenta desvinculó Spider-MD desde WhatsApp." + style.reset)
		fmt.Println(style.yellow + "[ SESSION ] La sesión local fue invalidada. Al iniciar de nuevo podrás vincularlo otra vez." + style.reset)
	}
	client.Disconnect()
}

type terminalStyle struct {
	red, cyan, white, dim, green, magenta, purple, yellow, blue, reset string
}

var style = terminalStyle{
	red:     "\033[38;5;196m",
	cyan:    "\033[38;5;51m",
	white:   "\033[38;5;255m",
	dim:     "\033[38;5;244m",
	green:   "\033[38;5;82m",
	magenta: "\033[38;5;201m",
	purple:  "\033[38;5;141m",
	yellow:  "\033[38;5;220m",
	blue:    "\033[38;5;39m",
	reset:   "\033[0m",
}

func printBanner() {
	fmt.Println()
	fmt.Println(style.purple + "                 .  .  .  .  .  .")
	fmt.Println("            .       /  |  \\       .")
	fmt.Println(style.cyan + "        .       \\   /   \\   /       .")
	fmt.Println("     .       ----\\ /-----\\ /----       .")
	fmt.Println(style.magenta + "   .  ----------- " + config.BotName + " -----------  .")
	fmt.Println(style.cyan + "     .       ----/ \\-----/ \\----       .")
	fmt.Println("        .       /   \\   /   \\       .")
	fmt.Println(style.purple + "            .       \\  |  /       .")
	fmt.Println("                 .  .  .  .  .  .")
	fmt.Println(style.reset)
	fmt.Println(style.white + "                 by " + config.OwnerName + style.reset)
	fmt.Println(style.dim + "                    " + config.StudioName + style.reset)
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
	if b.client.Store.ID != nil {
		fmt.Println(style.green + "[ SESSION ] Reconectando con la sesión guardada..." + style.reset)
		if err := b.client.Connect(); err != nil {
			return err
		}
		return b.waitConnected(ctx)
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
				qrterminal.GenerateHalfBlock(item.Code, qrterminal.L, os.Stdout)
				fmt.Println(style.dim + "WhatsApp > Dispositivos vinculados > Vincular un dispositivo" + style.reset)
			}
		case "success":
			fmt.Println(style.green + "\n[ LINK ] Vinculación completada. Esperando conexión autenticada..." + style.reset)
			return b.waitConnected(ctx)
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

func (b *spiderBot) waitConnected(ctx context.Context) error {
	waitCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	select {
	case <-b.connected:
		return nil
	case <-waitCtx.Done():
		return fmt.Errorf("WhatsApp no confirmó la conexión autenticada en 45 segundos: %w", waitCtx.Err())
	}
}

func (b *spiderBot) handleEvent(raw any) {
	switch evt := raw.(type) {
	case *events.Connected:
		b.connectedOnce.Do(func() {
			select {
			case b.connected <- struct{}{}:
			default:
			}
		})
		fmt.Println(style.green + "[ SOCKET ] Conexión autenticada con WhatsApp." + style.reset)
	case *events.Disconnected:
		fmt.Println(style.yellow + "[ SOCKET ] WhatsApp cerró la conexión; esperando recuperación automática..." + style.reset)
	case *events.LoggedOut:
		fmt.Println(style.red + "[ SESSION ] WhatsApp informó que este dispositivo fue desvinculado." + style.reset)
		select {
		case b.loggedOut <- struct{}{}:
		default:
		}
	case *events.KeepAliveTimeout:
		fmt.Printf("%s[ SOCKET ] Tiempo de espera agotado (keepalive: %d).%s\n", style.yellow, evt.ErrorCount, style.reset)
	case *events.GroupInfo:
		pingcmd.HandleGroupEvent(b.client, evt)
	case *events.Message:
		if evt == nil || evt.Message == nil || evt.Info.IsFromMe || evt.Info.Timestamp.IsZero() || !evt.Info.Timestamp.After(b.startedAt) {
			return
		}
		messageID := strings.TrimSpace(evt.Info.ID)
		if messageID == "" {
			return
		}
		b.seenMu.Lock()
		if _, exists := b.seenMessages[messageID]; exists {
			b.seenMu.Unlock()
			return
		}
		b.seenMessages[messageID] = struct{}{}
		b.seenMu.Unlock()

		receivedAt := time.Now()
		if pingcmd.GroupGate(b.client, evt) { return }
		handled := pingcmd.Handle(b.client, evt, receivedAt)
		if !handled && !evt.Info.IsGroup {
			handled = economiacmd.Handle(b.client, evt, receivedAt)
		}
		if handled {
			fmt.Printf("%s[ COMMAND ] %s en %s%s\n", style.cyan, evt.Info.Sender.String(), evt.Info.Chat.String(), style.reset)
		}
	}
}

func printConnected(client *whatsmeow.Client) {
	fmt.Println()
	fmt.Println(style.green + "  ╭──────────────────────────────────────╮")
	fmt.Println("  │       SPIDER-MD :: SYSTEM ONLINE     │")
	fmt.Println("  ╰──────────────────────────────────────╯" + style.reset)
	if client.Store.ID != nil {
		fmt.Printf("%s  DEVICE  : %s%s\n", style.dim, client.Store.ID.String(), style.reset)
	}
	ownerIDs := identity.OwnerIDs(context.Background(), client)
	for _, ownerID := range ownerIDs {
		fmt.Printf("%s  OWNER   : %s%s\n", style.dim, ownerID.String(), style.reset)
	}
	fmt.Println(style.white + "  COMMAND : !ping" + style.reset)
	fmt.Println(style.dim + "  Esperando mensajes de WhatsApp..." + style.reset)
	fmt.Println()
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "%s[ FATAL ] %s%s\n", style.red, fmt.Sprintf(format, args...), style.reset)
	os.Exit(1)
}

