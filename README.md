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

Spider-MD es una base pequeña para comenzar un bot de WhatsApp usando [whatsmeow](https://github.com/tulir/whatsmeow). Incluye conexión multi-dispositivo, vinculación por QR o código numérico, persistencia local de sesión y el comando `!ping`.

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

## Comando disponible

| Comando | Descripción |
|---|---|
| `!ping`, `.ping`, `ping` | Muestra la antigüedad del mensaje y el tiempo de procesamiento. La implementación está separada en `src/command/general/ping.go`. |

El ping no es un valor aleatorio: `BOT PROCESS` mide el tiempo real transcurrido desde que el evento entra al handler hasta que se construye la respuesta. `MESSAGE AGE` mide el tiempo desde la marca de tiempo del mensaje hasta su procesamiento. Son métricas distintas y se muestran por separado.

## Configuración opcional

La única variable opcional es:

- `SPIDER_DB_PATH`: ubicación de la base SQLite de sesión. Por defecto `storage/spider.db`.

Consulta `.env.example` para ver el formato. El programa no carga automáticamente archivos `.env`; puedes exportar la variable desde tu terminal.

## Estructura

```text
Spider-MD/
├── main.go
├── src/
│   └── command/
│       └── general/
│           └── ping.go
├── go.mod
├── .env.example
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
