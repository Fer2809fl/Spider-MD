# SPIDER-MD

<div align="center">

```text
       .----.                 .----.
      / .--. \_______________/ .--. \
     / /    \  .-----------.  /    \ \
    / /      \ |  SPIDER   | /      \ \
   /_/________\|____MD_____|/________\_/
        \       /  /   \  \       /
         \_____/__/     \__\_____/

             S P I D E R - M D
       GO WHATSAPP AUTOMATION CORE
```

**Bot base de WhatsApp escrito exclusivamente en Go.**

</div>

Spider-MD es una base pequeña para comenzar un bot de WhatsApp usando [whatsmeow](https://github.com/tulir/whatsmeow). Incluye conexión multi-dispositivo, vinculación por QR o código numérico, persistencia local de sesión, configuración centralizada y un menú dinámico que obtiene los comandos registrados.

## Requisitos

- Go 1.26 o superior.
- GCC/Clang disponible para compilar SQLite mediante `go-sqlite3`.
- Una cuenta de WhatsApp para vincular como dispositivo secundario.

## Instalar

```bash
git clone https://github.com/Fer2809fl/Spider-MD.git
cd Spider-MD
go mod tidy
go run .
```

También puedes compilar el ejecutable:

```bash
go build -trimpath -ldflags="-s -w" -o Spider-MD .
./Spider-MD
```

## Vincular WhatsApp

Al iniciar, el terminal muestra dos métodos:

1. **QR:** escanea el código desde WhatsApp → Dispositivos vinculados → Vincular un dispositivo.
2. **Código:** introduce el número internacional sin `+`, espacios ni guiones. Después, en WhatsApp → Dispositivos vinculados → Vincular con número de teléfono, introduce el código que aparece en la consola.

La sesión queda guardada en `storage/spider.db`. En los siguientes arranques se reutiliza automáticamente y no solicita volver a vincular, salvo que cierres la sesión desde WhatsApp o elimines la base local.

## Comandos disponibles

| Comando | Descripción |
|---|---|
| `!menu`, `#menu`, `.menu`, `/menu` | Lista automáticamente todos los comandos registrados. |
| `!ping`, `#ping`, `.ping`, `/ping` | Muestra la antigüedad del mensaje y el tiempo de procesamiento. |

El menú se genera desde el registro central de comandos. Para que un comando nuevo aparezca automáticamente, debe registrarse con `Register(nombre, descripción, handler)` dentro del paquete `src/command/general`.

El ping no es un valor aleatorio: `BOT PROCESS` mide el tiempo real transcurrido desde que el evento entra al handler hasta que se construye la respuesta. `MESSAGE AGE` mide el tiempo desde la marca de tiempo del mensaje hasta su procesamiento. Son métricas distintas y se muestran por separado.

## Configuración

Edita `config/config.go` para cambiar el nombre del bot, propietario, número del propietario, nombre del estudio y ubicación de la base de sesión.

## Estructura

```text
Spider-MD/
├── main.go
├── config/
│   └── config.go
├── src/
│   └── command/
│       └── general/
│           └── ping.go
├── go.mod
├── .gitignore
└── README.md
```

## Seguridad

- No compartas `storage/spider.db`: contiene la sesión de WhatsApp.
- No subas archivos de sesión ni credenciales al repositorio.
- Vincula únicamente una cuenta que controles.
- Whatsmeow es una implementación no oficial del protocolo WhatsApp Web; cambios del protocolo pueden requerir actualizar la dependencia.

## Créditos

- [whatsmeow](https://github.com/tulir/whatsmeow) — conexión con WhatsApp.
- [qrterminal](https://github.com/mdp/qrterminal) — renderizado QR en terminal.

## Comandos de grupos (rama test)

Los comandos se registran automáticamente en el menú. Se admiten los prefijos `!`, `#`, `.`, `/` y los adicionales definidos para el grupo.

- Administración: open, close, link, resetlink, setname, setdesc, tempmsg.
- Participantes: add, kick, kicknum, promote, demote, leave.
- Consultas y menciones: admins, infogrupo, tagall, hidetag, sorteo, parejas.
- Moderación: del, mute, unmute, antilink, antilinwat, antispam, antibots, antisupbots, anti-estado.
- Configuración: adminmode, restringir, permitir, setprefix, sinprefijo, autosoli, welcome, bye.

La configuración se guarda en `storage/group-settings.json`. Los comandos de administración requieren un prefijo explícito, aunque se habilite sinprefijo. Las protecciones automáticas están desactivadas por defecto.

### Subbots oficiales

El operador debe crear localmente `storage/official-subbots.json` como un arreglo JSON de JID completos de cuentas de bots oficiales. Por defecto no existe ningún registro y no se expulsa a nadie. No incluir cuentas de usuarios. El bot actual y los administradores quedan protegidos. `!antisupbots on` activa la comprobación periódica; `!antisupbots off` la desactiva. `antibots` solo actúa sobre cuentas reconocidas como bots por Whatsmeow, no sobre cualquier cuenta automatizada.

### Parejas

`!parejas` lista las parejas registradas en el grupo. Un miembro puede solicitar un registro con `!parejas registrar @miembro`; la otra persona debe aceptarlo con `!parejas aceptar @miembro`. La propuesta caduca en 24 horas. `!parejas cancelar` retira propuestas propias o dirigidas a la persona; `!parejas salir` elimina su pareja registrada. Este registro local no importa automáticamente los matrimonios de Asta.

### Validación

```bash
go test -mod=mod ./...
go build -mod=mod .
```

Las operaciones de red requieren una sesión de WhatsApp y permisos adecuados. Los saludos utilizan texto con menciones; las tarjetas enriquecidas de Baileys no se trasladan literalmente. La aceptación automática de solicitudes se consulta cada 45 segundos.
