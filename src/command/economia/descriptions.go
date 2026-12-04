package economia

import "strings"

func DescriptionFor(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "balance", "bal", "wallet", "dinero":
		return "Consulta tu dinero disponible, banco, total y nivel."
	case "banco", "bank":
		return "Muestra el estado de tu cuenta bancaria."
	case "deposit", "depositar":
		return "Deposita dinero de tu wallet al banco. Uso: .depositar <cantidad|all>."
	case "withdraw", "retirar":
		return "Retira dinero del banco a tu wallet. Uso: .retirar <cantidad|all>."
	case "pay", "transferir":
		return "Envía dinero a otro usuario. Uso: .pay <número> <cantidad>."
	case "prestamo", "préstamo", "loan", "prestamos":
		return "Solicita un préstamo, consulta tu deuda o realiza abonos. Uso: .prestamo <cantidad> [1d|7d|15d|1m]."
	case "daily":
		return "Reclama tu recompensa diaria."
	case "work", "trabajar":
		return "Trabaja para ganar dinero y experiencia."
	case "beg", "mendigar":
		return "Pide una pequeña cantidad de dinero."
	case "crime":
		return "Intenta cometer un delito con riesgo de perder dinero."
	case "rob", "robar":
		return "Intenta robar dinero con riesgo de ser descubierto."
	case "slut":
		return "Realiza una actividad aleatoria para ganar una recompensa."
	case "hunt", "cazar":
		return "Caza para conseguir una recompensa."
	case "minar", "mine":
		return "Mina recursos y gana dinero."
	case "pescar", "fish":
		return "Pesca para obtener una recompensa."
	case "dig", "excavar":
		return "Excava para encontrar recompensas."
	case "talar":
		return "Tala árboles para ganar dinero."
	case "explorar":
		return "Explora y consigue recompensas."
	case "allw", "workall":
		return "Realiza una jornada de trabajo con recompensa mayor."
	case "slots":
		return "Juega a las tragamonedas con una apuesta."
	case "coinflip":
		return "Apuesta al lanzamiento de una moneda."
	case "dice":
		return "Apuesta en un juego de dados."
	case "shop", "tienda":
		return "Consulta los artículos disponibles en la tienda."
	case "buy", "comprar":
		return "Compra artículos para tu inventario. Uso: .buy <artículo> [cantidad]."
	case "sell", "vender":
		return "Vende artículos de tu inventario."
	case "inv", "mochila":
		return "Consulta los artículos que tienes guardados."
	case "perfil":
		return "Muestra tu perfil, saldo, nivel y experiencia."
	case "top":
		return "Muestra el ranking de experiencia."
	case "baltop":
		return "Muestra el ranking de riqueza."
	case "achievements", "logros":
		return "Consulta tus logros desbloqueados."
	case "missions", "misiones":
		return "Consulta tus misiones y objetivos."
	case "streak":
		return "Consulta tu racha de actividad."
	case "coleccion":
		return "Consulta tu colección."
	case "setbio":
		return "Actualiza la biografía de tu perfil."
	case "setcumple":
		return "Configura tu fecha de cumpleaños."
	case "setedad":
		return "Configura la edad mostrada en tu perfil."
	case "setfoto":
		return "Configura la imagen de tu perfil."
	case "titulos":
		return "Consulta tus títulos disponibles."
	case "unlock", "unlocks":
		return "Consulta los elementos que puedes desbloquear."
	case "use", "usar":
		return "Usa un artículo de tu inventario."
	case "masmorra":
		return "Entra al sistema de mazmorras."
	default:
		return "Comando disponible en Spider-MD."
	}
}
