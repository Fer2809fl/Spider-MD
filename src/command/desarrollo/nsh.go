package desarrollo

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Fer2809fl/Spider-MD/config"
	"go.mau.fi/whatsmeow"
	waAICommon "go.mau.fi/whatsmeow/proto/waAICommon"
	waAICommonDeprecated "go.mau.fi/whatsmeow/proto/waAICommonDeprecated"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
)

const (
	commandDescription = "Instala, administra y ejecuta juegos NES en la consola interactiva SPIDER POCKET."
	maxROMSize = 32 << 20
	maxDocumentSize = 64 << 20
)

type registrar func(string, string, string, func(*whatsmeow.Client, *events.Message, time.Time) bool)

type savedGame struct {
	Command string `json:"command"`
	Title string `json:"title"`
	File string `json:"file"`
	InstalledAt int64 `json:"installedAt"`
}

var (
	rootDir = filepath.Join("games", "nes")
	registryPath = filepath.Join(rootDir, "games.json")
	engineCachePath = filepath.Join(rootDir, "jsnes.min.js.gz")
	engineMu sync.Mutex
	engineCache string
	namePattern = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
	registerDynamic registrar
	unregisterDynamic func(string)
)

func SetUnregister(fn func(string)) {
	unregisterDynamic = fn
}

func RegisterCommands(register registrar) {
	if register == nil { return }
	registerDynamic = register
	register("nsh", commandDescription, "Desarrollo", handleNSH)
	for _, item := range readGames() {
		game := item
		register(game.Command, "Ejecuta "+game.Title+" en SPIDER POCKET NES.", "Desarrollo", func(c *whatsmeow.Client, ev *events.Message, _ time.Time) bool {
			return runGame(c, ev, game)
		})
	}
}

func handleNSH(client *whatsmeow.Client, ev *events.Message, _ time.Time) bool {
	if ev == nil || ev.Message == nil || ev.Info.IsFromMe { return false }
	if !isOwner(ev) { return sendText(client, ev, "🔒 Este comando solo puede usarlo el owner.") }
	args := commandArgs(ev)
	action := ""
	if len(args) > 0 { action = strings.ToLower(args[0]) }
	target := strings.TrimSpace(strings.Join(args[1:], " "))
	games := readGames()
	switch action {
	case "lista", "listar", "list":
		if len(games) == 0 { return sendText(client, ev, "📂 No hay juegos NES guardados. Responde a un documento .nes o .zip con .nsh NombreDelJuego.") }
		var b strings.Builder
		b.WriteString("🎮 *SPIDER POCKET · JUEGOS INSTALADOS*")
		for _, game := range games { b.WriteString(nl()+"🕹️ *"+game.Title+"*"+nl()+"Comando: ."+game.Command+nl()) }
		b.WriteString(nl()+"SPIDER-MD · DESARROLLO")
		return sendText(client, ev, b.String())
	case "sacar", "exportar", "export":
		if target == "" { return sendText(client, ev, "📤 Uso: .nsh sacar NombreDelJuego") }
		game, ok := findGame(games, target)
		if !ok { return sendText(client, ev, "❌ No existe ese juego. Usa .nsh lista.") }
		data, err := os.ReadFile(filepath.Join(rootDir, game.File))
		if err != nil { return sendText(client, ev, "❌ No se pudo leer la ROM guardada.") }
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		uploaded, err := client.Upload(ctx, data, whatsmeow.MediaDocument)
		if err != nil { return sendText(client, ev, "❌ No se pudo preparar el documento: "+err.Error()) }
		length := uploaded.FileLength
		msg := &waProto.Message{DocumentMessage: &waProto.DocumentMessage{
			URL: &uploaded.URL, DirectPath: &uploaded.DirectPath, MediaKey: uploaded.MediaKey,
			FileEncSHA256: uploaded.FileEncSHA256, FileSHA256: uploaded.FileSHA256,
			FileLength: &length, Mimetype: strPtr("application/octet-stream"),
			FileName: strPtr(game.File), Title: strPtr(game.Title),
			Caption: strPtr("🎮 ROM exportada · "+game.Title+" · SPIDER-MD"),
		}}
		if _, err = client.SendMessage(ctx, ev.Info.Chat, msg); err != nil { return sendText(client, ev, "❌ WhatsApp no pudo enviar la ROM: "+err.Error()) }
		return true
	case "eliminar", "borrar", "delete", "remove":
		if target == "" { return sendText(client, ev, "🗑️ Uso: .nsh eliminar NombreDelJuego") }
		game, ok := findGame(games, target)
		if !ok { return sendText(client, ev, "❌ No existe ese juego. Usa .nsh lista.") }
		next := make([]savedGame, 0, len(games)-1)
		for _, item := range games { if item.Command != game.Command { next = append(next, item) } }
		if err := writeGames(next); err != nil { return sendText(client, ev, "❌ No se pudo actualizar el registro: "+err.Error()) }
		_ = os.Remove(filepath.Join(rootDir, game.File))
		if unregisterDynamic != nil {
			unregisterDynamic(game.Command)
		}
		return sendText(client, ev, strings.Join([]string{"✅ *JUEGO ELIMINADO*", "", "🎮 "+game.Title, "🕷️ SPIDER-MD · DESARROLLO"}, nl()))
	case "actualizar", "update", "refresh":
		valid := make([]savedGame, 0, len(games))
		for _, game := range games {
			data, err := os.ReadFile(filepath.Join(rootDir, game.File))
			if err == nil && validROM(data) { valid = append(valid, game) }
		}
		if err := writeGames(valid); err != nil { return sendText(client, ev, "❌ No se pudo sincronizar la lista.") }
		if registerDynamic != nil {
			for _, item := range valid {
				game := item
				registerDynamic(game.Command, "Ejecuta "+game.Title+" en SPIDER POCKET NES.", "Desarrollo", func(c *whatsmeow.Client, e *events.Message, _ time.Time) bool {
					return runGame(c, e, game)
				})
			}
		}
		return sendText(client, ev, fmt.Sprintf("✅ *SPIDER POCKET ACTUALIZADO*%s🎮 Juegos sincronizados: *%d*%s💾 Carpeta: *games/nes*%s🕹️ Ejecuta cada juego con su comando.", nl()+nl(), len(valid), nl(), nl()))
	}
	title := strings.TrimSpace(strings.Join(args, " "))
	if title == "" {
		return sendText(client, ev, strings.Join([]string{
			"🎮 *SPIDER POCKET NES*", "",
			"📥 Responde a un documento *.nes* o *.zip* que contenga una ROM NES y escribe:",
			".nsh NombreDelJuego", "",
			"*Administración*",
			"• .nsh lista",
			"• .nsh sacar Nombre",
			"• .nsh eliminar Nombre",
			"• .nsh actualizar", "",
			"Los juegos instalados se ejecutan con su propio comando.",
		}, nl()))
	}
	doc, fileName := quotedDocument(ev)
	if doc == nil {
		game, ok := findGame(games, title)
		if !ok { return sendText(client, ev, "📥 Para instalarlo, responde a un documento .nes o .zip con .nsh "+title+". Usa .nsh lista para ver tus juegos.") }
		return runGame(client, ev, game)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	download, err := client.Download(ctx, doc)
	if err != nil { return sendText(client, ev, "❌ No se pudo descargar el documento de WhatsApp: "+err.Error()) }
	if len(download) == 0 || len(download) > maxDocumentSize { return sendText(client, ev, "❌ El documento está vacío o supera el límite permitido de 64 MB.") }
	rom, err := extractROM(download, fileName)
	if err != nil { return sendText(client, ev, "❌ "+err.Error()) }
	key := normalizeName(title)
	if len(key) < 2 { return sendText(client, ev, "❌ Nombre inválido. Usa al menos 2 letras o números.") }
	if err := ensureStore(); err != nil { return sendText(client, ev, "❌ No se pudo preparar el almacenamiento: "+err.Error()) }
	game := savedGame{Command:key, Title:truncate(title,64), File:key+".nes", InstalledAt:time.Now().UnixMilli()}
	if err := atomicWrite(filepath.Join(rootDir,game.File),rom); err != nil { return sendText(client,ev,"❌ No se pudo guardar la ROM: "+err.Error()) }
	next := make([]savedGame,0,len(games)+1)
	for _, item := range games { if item.Command != key { next=append(next,item) } }
	next=append(next,game)
	if err:=writeGames(next); err!=nil { _=os.Remove(filepath.Join(rootDir,game.File)); return sendText(client,ev,"❌ No se pudo registrar el juego: "+err.Error()) }
	if registerDynamic != nil {
		registerDynamic(game.Command,"Ejecuta "+game.Title+" en SPIDER POCKET NES.","Desarrollo",func(c *whatsmeow.Client,e *events.Message,_ time.Time) bool { return runGame(c,e,game) })
	}
	return sendText(client,ev,strings.Join([]string{
		"✅ *JUEGO INSTALADO EN SPIDER POCKET*", "",
		"🎮 Juego: *"+game.Title+"*",
		"🕹️ Sistema: *NES · 8-BIT*",
		"💾 Guardado en *games/nes/*", "",
		"⌨️ Nuevo comando: *."+key+"*",
		"Ya puedes ejecutarlo directamente.",
		"🕷️ SPIDER-MD · DESARROLLO",
	},nl()))
}

func runGame(client *whatsmeow.Client, ev *events.Message, game savedGame) bool {
	data, err := os.ReadFile(filepath.Join(rootDir,game.File))
	if err != nil { return sendText(client,ev,"❌ No encuentro la ROM guardada. Reinstálala con .nsh "+game.Title+".") }
	if !validROM(data) { return sendText(client,ev,"❌ La ROM guardada no es válida. Instálala nuevamente.") }
	engine, err := getEngineGzipB64()
	if err != nil { return sendText(client,ev,"❌ SPIDER POCKET: "+err.Error()) }
	var compressed bytes.Buffer
	gz:=gzip.NewWriter(&compressed)
	if _,err=gz.Write(data); err!=nil { return sendText(client,ev,"❌ No se pudo preparar la ROM.") }
	if err=gz.Close(); err!=nil { return sendText(client,ev,"❌ No se pudo comprimir la ROM.") }
	payload:=buildConsoleHTML(engine,base64.StdEncoding.EncodeToString(compressed.Bytes()),game.Title)
	if err:=sendRichConsole(client,ev,game.Title,payload); err!=nil {
		fmt.Printf("[ SPIDER POCKET ] Error enviando consola: %v",err)
		return sendText(client,ev,"❌ WhatsApp no aceptó el mensaje interactivo. "+err.Error())
	}
	return true
}

func sendRichConsole(client *whatsmeow.Client, ev *events.Message, title, payload string) error {
	responseID:="SpiderPocketNES_"+normalizeName(title)+"_"+strconv.FormatInt(time.Now().UnixMilli(),10)
	textPrimitive:=map[string]any{"__typename":"GenAITextPrimitive","text":"🎮 SPIDER POCKET · "+title+" Toca la pantalla del juego y utiliza los controles táctiles."}
	progressPrimitive:=map[string]any{"__typename":"GenAIBotProgressStatusPrimitive","title":"SPIDER POCKET · "+title,"is_in_progress":true}
	htmlPrimitive:=map[string]any{"__typename":"GenAIaeacdsnwHtmlPrimitive","payload":payload,"url":"https://whatsapp.com","trusted_sources":[]string{"whatsapp.com","unpkg.com","cdn.jsdelivr.net"}}
	data:=map[string]any{
		"response_id":responseID,
		"sections":[]any{
			map[string]any{"__typename":"GenAIUnifiedResponseSection","view_model":map[string]any{"__typename":"GenAISingleLayoutViewModel","primitive":textPrimitive}},
			map[string]any{"__typename":"GenAIUnifiedResponseSection","view_model":map[string]any{"__typename":"GenAISingleLayoutViewModel","primitive":progressPrimitive}},
		},
		"embedded_screens":[]any{map[string]any{"title":"SPIDER POCKET · "+title,"content":[]any{map[string]any{
			"__typename":"FOAIDNixelButtonSheets","tabs":[]any{map[string]any{"id":"tab_0","tab_header":"SPIDER POCKET","sections":[]any{map[string]any{"__typename":"GenAIUnifiedResponseSection","view_model":map[string]any{"__typename":"GenAISingleLayoutViewModel","primitive":htmlPrimitive}}},"step_entries":[]any{}}},
		}}}},
	}
	raw,err:=json.Marshal(data); if err!=nil{return err}
	encoded:=[]byte(base64.StdEncoding.EncodeToString(raw))
	messageType:=waAICommonDeprecated.AIRichResponseMessageType_AI_RICH_RESPONSE_TYPE_STANDARD
	score:=uint32(1); forwarded:=true; origin:=waProto.ContextInfo_META_AI
	botJID:="13135550002@s.whatsapp.net"
	rich:=&waProto.Message{RichResponseMessage:&waProto.AIRichResponseMessage{
		MessageType:&messageType, UnifiedResponse:&waAICommon.AIRichResponseUnifiedResponse{Data:encoded},
		ContextInfo:&waProto.ContextInfo{ForwardingScore:&score,IsForwarded:&forwarded,ForwardedAiBotMessageInfo:&waAICommon.ForwardedAIBotMessageInfo{BotJID:&botJID},ForwardOrigin:&origin},
	}}
	disclaimer:="SPIDER POCKET"; botResponseID:=responseID; version:=int32(2)
	out:=&waProto.Message{
		MessageContextInfo:&waProto.MessageContextInfo{
			DeviceListMetadata:&waProto.DeviceListMetadata{},DeviceListMetadataVersion:&version,
			BotMetadata:&waAICommon.BotMetadata{MessageDisclaimerText:&disclaimer,BotResponseID:&botResponseID,RichResponseSourcesMetadata:&waAICommon.BotSourcesMetadata{}},
		},
		BotForwardedMessage:&waProto.FutureProofMessage{Message:rich},
	}
	ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
	_,err=client.SendMessage(ctx,ev.Info.Chat,out)
	return err
}

func buildConsoleHTML(engineB64,romB64,title string) string {
	page:=`<!doctype html><html lang="es"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1,maximum-scale=1,user-scalable=no"><style>
*{box-sizing:border-box;user-select:none;-webkit-tap-highlight-color:transparent}html,body{margin:0;min-height:100%;background:#10151a;color:#e8edf2;font-family:Arial,sans-serif}body{padding:8px}#console{max-width:720px;margin:auto;border:3px solid #74818e;border-radius:26px;background:linear-gradient(150deg,#505c69,#252e38);box-shadow:0 12px 30px #0009;overflow:hidden}header{text-align:center;padding:15px;background:#202832;border-bottom:3px solid #101820}header b{font-size:27px;letter-spacing:4px}header b span{color:#e5b95e}header small{display:block;margin-top:5px;letter-spacing:2px;color:#b7c1cb}#bezel{margin:12px;padding:12px;border:3px solid #687481;border-radius:22px;background:#10161c}#title{text-align:center;font-weight:900;letter-spacing:2px;margin:3px 0 12px;text-transform:uppercase}#screen{position:relative;width:100%;aspect-ratio:256/240;background:#000;border:4px solid #53606b;border-radius:14px;overflow:hidden}canvas{width:100%;height:100%;image-rendering:pixelated}#status{position:absolute;top:8px;left:9px;color:#9ee6b4;font:bold 12px monospace;text-shadow:0 1px 3px #000}#status[data-state=error]{color:#ff8989}#error{color:#ffb7b7;padding:8px;font-size:12px}#meta{display:flex;justify-content:space-between;color:#aab4be;font:bold 10px monospace;padding-top:8px;letter-spacing:1px}#middle{display:flex;justify-content:center;gap:40px;padding:8px 12px 14px}.pill{min-width:115px;padding:12px;border:2px solid #18212a;border-radius:28px;background:linear-gradient(#687583,#303a45);color:#fff;font-weight:900;letter-spacing:2px;box-shadow:0 4px #151c23}#controls{display:flex;align-items:center;justify-content:space-between;gap:12px;padding:15px;background:#252f39}#dpad{width:150px;height:150px;display:grid;grid-template:repeat(3,1fr)/repeat(3,1fr);gap:5px;padding:8px;background:#18212a;border:2px solid #687481;border-radius:22px}button{touch-action:none}#dpad button,#actions button{border:2px solid #17212a;background:linear-gradient(#74818d,#3c4854);color:#fff;font-weight:900;box-shadow:0 4px #111820}#dpad button{border-radius:10px;font-size:24px}.empty{pointer-events:none}#actions{display:flex;gap:12px;padding:12px;border-radius:50px;background:#18212a;transform:rotate(-15deg)}#actions button{width:58px;height:58px;border-radius:50%;font-size:22px}#actions #a{background:linear-gradient(#ec7774,#a72f37)}#actions #b{background:linear-gradient(#e5bd62,#98702a)}.pressed{transform:translateY(3px) scale(.96);filter:brightness(.8)}#bottom{text-align:center;padding:0 0 18px}#reset{padding:11px 24px;border:2px solid #17212a;border-radius:28px;background:linear-gradient(#687583,#303a45);color:white;font-weight:900;box-shadow:0 4px #151c23}@media(max-width:380px){#dpad{width:125px;height:125px}#actions button{width:48px;height:48px}#controls{padding:10px;gap:5px}#middle{gap:16px}.pill{min-width:100px}}
</style></head><body><main id="console"><header><b>SPIDER <span>POCKET</span></b><small>PORTABLE GAME SYSTEM · NES 8-BIT</small></header><section id="bezel"><div id="title">__TITLE__</div><div id="screen"><div id="status">● INICIANDO</div><canvas id="nes" width="256" height="240"></canvas></div><div id="error" hidden></div><div id="meta"><span>LCD COLOR DISPLAY</span><span>SPIDER-MD</span></div></section><section id="middle"><button class="pill" id="select">SELECT</button><button class="pill" id="start">START</button></section><section id="controls"><div id="dpad"><i class="empty"></i><button id="up">▲</button><i class="empty"></i><button id="left">◀</button><i class="empty"></i><button id="right">▶</button><i class="empty"></i><button id="down">▼</button><i class="empty"></i></div><div id="actions"><button id="b">B</button><button id="a">A</button></div></section><div id="bottom"><button id="reset">↻ REINICIAR</button></div></main><script>
(function(){
const ENGINE_GZIP_B64="__ENGINE__",ROM_GZIP_B64="__ROM__";
const canvas=document.getElementById("nes"),ctx=canvas.getContext("2d",{alpha:false}),image=ctx.createImageData(256,240),pixels=new Uint32Array(image.data.buffer),status=document.getElementById("status"),error=document.getElementById("error");
let nes=null,romBinary="",running=false,audioContext=null;const SIZE=8192,MASK=SIZE-1,left=new Float32Array(SIZE),right=new Float32Array(SIZE);let write=0,read=0;
function setStatus(t,s){status.textContent=t;status.dataset.state=s||"active"}function fail(e){setStatus("ERROR","error");error.hidden=false;error.textContent=String(e)}
async function unzip(b){const raw=atob(b),a=new Uint8Array(raw.length);for(let i=0;i<raw.length;i++)a[i]=raw.charCodeAt(i);return new Uint8Array(await new Response(new Blob([a]).stream().pipeThrough(new DecompressionStream("gzip"))).arrayBuffer())}
function binary(a){let out="";for(let i=0;i<a.length;i+=32768)out+=String.fromCharCode.apply(null,a.subarray(i,Math.min(i+32768,a.length)));return out}
function unlock(){try{if(!audioContext){const A=window.AudioContext||window.webkitAudioContext;if(!A)return;audioContext=new A();const p=audioContext.createScriptProcessor(2048,0,2);p.onaudioprocess=e=>{const l=e.outputBuffer.getChannelData(0),r=e.outputBuffer.getChannelData(1);for(let i=0;i<l.length;i++){if(read!==write){l[i]=left[read];r[i]=right[read];read=(read+1)&MASK}else l[i]=r[i]=0}};p.connect(audioContext.destination)}if(audioContext.state==="suspended")audioContext.resume()}catch(e){}}
function init(){nes=new window.jsnes.NES({onFrame(frame){for(let i=0;i<61440;i++)pixels[i]=0xff000000|frame[i];ctx.putImageData(image,0,0)},onAudioSample(l,r){const n=(write+1)&MASK;if(n!==read){left[write]=l*.65;right[write]=r*.65;write=n}}})}
function loop(){if(running&&nes){nes.frame();requestAnimationFrame(loop)}}
function bind(id,key){const el=document.getElementById(id),down=e=>{e.preventDefault();unlock();el.classList.add("pressed");if(nes)nes.buttonDown(1,key)},up=e=>{e.preventDefault();el.classList.remove("pressed");if(nes)nes.buttonUp(1,key)};el.addEventListener("pointerdown",down);["pointerup","pointercancel","pointerleave"].forEach(x=>el.addEventListener(x,up))}
async function boot(){try{setStatus("● CARGANDO MOTOR","loading");const [eb,rb]=await Promise.all([unzip(ENGINE_GZIP_B64),unzip(ROM_GZIP_B64)]);const script=document.createElement("script");script.text=new TextDecoder().decode(eb);document.head.appendChild(script);if(!window.jsnes)throw Error("No se pudo iniciar JSNES");init();const C=window.jsnes.Controller;bind("up",C.BUTTON_UP);bind("down",C.BUTTON_DOWN);bind("left",C.BUTTON_LEFT);bind("right",C.BUTTON_RIGHT);bind("a",C.BUTTON_A);bind("b",C.BUTTON_B);bind("start",C.BUTTON_START);bind("select",C.BUTTON_SELECT);const keys={ArrowUp:C.BUTTON_UP,KeyW:C.BUTTON_UP,ArrowDown:C.BUTTON_DOWN,KeyS:C.BUTTON_DOWN,ArrowLeft:C.BUTTON_LEFT,KeyA:C.BUTTON_LEFT,ArrowRight:C.BUTTON_RIGHT,KeyD:C.BUTTON_RIGHT,KeyK:C.BUTTON_A,KeyZ:C.BUTTON_A,Space:C.BUTTON_A,KeyJ:C.BUTTON_B,KeyX:C.BUTTON_B,Enter:C.BUTTON_START,Tab:C.BUTTON_SELECT};addEventListener("keydown",e=>{if(keys[e.code]!==undefined&&nes){e.preventDefault();unlock();nes.buttonDown(1,keys[e.code])}});addEventListener("keyup",e=>{if(keys[e.code]!==undefined&&nes)nes.buttonUp(1,keys[e.code])});document.getElementById("reset").onclick=e=>{e.preventDefault();unlock();if(nes&&romBinary){nes.reset();nes.loadROM(romBinary)}};romBinary=binary(rb);nes.loadROM(romBinary);running=true;setStatus("● ACTIVO","active");requestAnimationFrame(loop)}catch(e){fail(e&&e.message?e.message:e)}}boot();
})();
</script></body></html>`
	page=strings.ReplaceAll(page,"__TITLE__",html.EscapeString(title))
	page=strings.ReplaceAll(page,"__ENGINE__",engineB64)
	page=strings.ReplaceAll(page,"__ROM__",romB64)
	return page
}

func quotedDocument(ev *events.Message)(*waProto.DocumentMessage,string) {
	if ev==nil||ev.Message==nil{return nil,""}
	var doc *waProto.DocumentMessage
	if ext:=ev.Message.GetExtendedTextMessage();ext!=nil&&ext.GetContextInfo()!=nil {
		q:=ext.GetContextInfo().GetQuotedMessage()
		if q!=nil {
			doc=q.GetDocumentMessage()
			if doc==nil&&q.GetDocumentWithCaptionMessage()!=nil&&q.GetDocumentWithCaptionMessage().GetMessage()!=nil {doc=q.GetDocumentWithCaptionMessage().GetMessage().GetDocumentMessage()}
		}
	}
	if doc==nil{doc=ev.Message.GetDocumentMessage()}
	if doc==nil&&ev.Message.GetDocumentWithCaptionMessage()!=nil&&ev.Message.GetDocumentWithCaptionMessage().GetMessage()!=nil{doc=ev.Message.GetDocumentWithCaptionMessage().GetMessage().GetDocumentMessage()}
	if doc==nil{return nil,""}
	name:=doc.GetFileName();if name==""{name="game.nes"};return doc,name
}

func extractROM(data []byte,_ string)([]byte,error) {
	if validROM(data){return data,nil}
	if !bytes.HasPrefix(data,[]byte{'P','K',3,4}){return nil,errors.New("El archivo no contiene una ROM NES válida. Se admite .nes y .zip con un archivo .nes.")}
	reader,err:=zip.NewReader(bytes.NewReader(data),int64(len(data)));if err!=nil{return nil,errors.New("El ZIP está dañado o no se puede abrir.")}
	for _,f:=range reader.File {
		if !strings.HasSuffix(strings.ToLower(f.Name),".nes")||f.FileInfo().IsDir()||f.UncompressedSize64>maxROMSize{continue}
		rc,err:=f.Open();if err!=nil{continue}
		rom,readErr:=io.ReadAll(io.LimitReader(rc,maxROMSize+1));closeErr:=rc.Close()
		if readErr==nil&&closeErr==nil&&validROM(rom){return rom,nil}
	}
	return nil,errors.New("El ZIP no contiene una ROM .nes válida.")
}

func validROM(data []byte)bool{return len(data)>4096&&len(data)<=maxROMSize&&bytes.Equal(data[:4],[]byte{0x4e,0x45,0x53,0x1a})}
func ensureStore()error {
	if err:=os.MkdirAll(rootDir,0o700);err!=nil{return err}
	if _,err:=os.Stat(registryPath);err==nil{return nil}
	for _,dir:=range []string{filepath.Join("data","games","nsh"),filepath.Join("data","nsh_games")} {
		raw,err:=os.ReadFile(filepath.Join(dir,"games.json"));if err!=nil{continue}
		var entries []savedGame;if json.Unmarshal(raw,&entries)!=nil{continue}
		migrated:=make([]savedGame,0)
		for _,entry:=range entries {
			if filepath.Base(entry.File)!=entry.File||!strings.HasSuffix(strings.ToLower(entry.File),".nes"){continue}
			source,err:=os.ReadFile(filepath.Join(dir,entry.File));if err!=nil||!validROM(source){continue}
			command:=normalizeName(entry.Command);if command==""{command=normalizeName(strings.TrimSuffix(entry.File,filepath.Ext(entry.File)))};if command==""{continue}
			entry.Command,entry.File=command,command+".nes";if entry.Title==""{entry.Title=strings.TrimSuffix(entry.File,".nes")};if entry.InstalledAt==0{entry.InstalledAt=time.Now().UnixMilli()}
			if atomicWrite(filepath.Join(rootDir,entry.File),source)==nil{migrated=append(migrated,entry)}
		}
		if len(migrated)>0{return writeGames(migrated)}
	}
	return writeGames([]savedGame{})
}
func readGames()[]savedGame {
	if ensureStore()!=nil{return nil};raw,err:=os.ReadFile(registryPath);if err!=nil{return nil}
	var games []savedGame;if json.Unmarshal(raw,&games)!=nil{return nil}
	valid:=make([]savedGame,0,len(games))
	for _,game:=range games{if namePattern.MatchString(game.Command)&&game.Title!=""&&filepath.Base(game.File)==game.File&&strings.HasSuffix(strings.ToLower(game.File),".nes"){valid=append(valid,game)}}
	return valid
}
func writeGames(games []savedGame)error {
	if err:=os.MkdirAll(rootDir,0o700);err!=nil{return err};raw,err:=json.MarshalIndent(games,"","  ");if err!=nil{return err};return atomicWrite(registryPath,raw)
}
func atomicWrite(file string,data []byte)error {
	tmp:=file+".tmp";if err:=os.WriteFile(tmp,data,0o600);err!=nil{return err};if err:=os.Rename(tmp,file);err!=nil{_ = os.Remove(tmp);return err};return nil
}
func getEngineGzipB64()(string,error) {
	engineMu.Lock();defer engineMu.Unlock()
	if engineCache!=""{return engineCache,nil}
	if err:=os.MkdirAll(rootDir,0o700);err!=nil{return "",err}
	if raw,err:=os.ReadFile(engineCachePath);err==nil&&len(raw)>1000{engineCache=base64.StdEncoding.EncodeToString(raw);return engineCache,nil}
	client:=&http.Client{Timeout:12*time.Second}
	for _,url:=range []string{"https://unpkg.com/jsnes@1.2.1/dist/jsnes.min.js","https://cdn.jsdelivr.net/npm/jsnes@1.2.1/dist/jsnes.min.js"} {
		req,err:=http.NewRequest(http.MethodGet,url,nil);if err!=nil{continue};resp,err:=client.Do(req);if err!=nil{continue}
		source,readErr:=io.ReadAll(io.LimitReader(resp.Body,8<<20));resp.Body.Close()
		if readErr!=nil||resp.StatusCode!=http.StatusOK||!bytes.Contains(source,[]byte("jsnes")){continue}
		var compressed bytes.Buffer;gz,_:=gzip.NewWriterLevel(&compressed,gzip.BestCompression);_,writeErr:=gz.Write(source);closeErr:=gz.Close()
		if writeErr!=nil||closeErr!=nil{continue};if err:=atomicWrite(engineCachePath,compressed.Bytes());err!=nil{return "",err}
		engineCache=base64.StdEncoding.EncodeToString(compressed.Bytes());return engineCache,nil
	}
	return "",errors.New("No se pudo descargar JSNES desde los servidores disponibles.")
}
func normalizeName(value string)string {
	value=strings.ToLower(strings.TrimSpace(value))
	value=strings.NewReplacer("á","a","é","e","í","i","ó","o","ú","u","ñ","n"," ","",".","","'","").Replace(value)
	var b strings.Builder
	for _,r:=range value{if r>='a'&&r<='z'||r>='0'&&r<='9'||r=='_'||r=='-'{b.WriteRune(r)};if b.Len()>=32{break}}
	return b.String()
}
func findGame(games []savedGame,name string)(savedGame,bool) {
	key:=normalizeName(name);for _,game:=range games{if game.Command==key||normalizeName(game.Title)==key{return game,true}};return savedGame{},false
}
func commandArgs(ev *events.Message)[]string {
	body:=strings.TrimSpace(ev.Message.GetConversation());if body==""&&ev.Message.GetExtendedTextMessage()!=nil{body=strings.TrimSpace(ev.Message.GetExtendedTextMessage().GetText())}
	if body==""{return nil};if i:=strings.IndexByte(body,10);i>=0{body=body[:i]};if strings.ContainsAny(body[:1],"!#./"){body=strings.TrimSpace(body[1:])}
	fields:=strings.Fields(body);if len(fields)>1{return fields[1:]};return nil
}
func isOwner(ev *events.Message)bool {
	if ev==nil{return false};user:=ev.Info.Sender.ToNonAD().User;var b strings.Builder
	for _,r:=range user{if r>='0'&&r<='9'{b.WriteRune(r)}}
	return b.String()==config.OwnerNumber
}
func sendText(client *whatsmeow.Client,ev *events.Message,text string)bool {
	ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
	_,err:=client.SendMessage(ctx,ev.Info.Chat,&waProto.Message{Conversation:&text})
	if err!=nil{fmt.Printf("[ SPIDER-MD / DESARROLLO ] No se pudo responder: %v",err);return false};return true
}
func strPtr(v string)*string{return &v}
func truncate(s string,n int)string{r:=[]rune(s);if len(r)>n{return string(r[:n])};return s}
func nl()string{return string(rune(10))}
