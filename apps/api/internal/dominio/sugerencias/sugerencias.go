// Package sugerencias: las «sugerencias de la casa» del Inicio del panel. Una tarjeta chica, debajo
// de las acciones y de «Para hacer», que sugiere otra app de Grupo Vimo cuando resuelve algo que Tu
// Local Web no hace (planes/promos-cruzadas-produccion-corregido.md). En Tu Local Web hay una sola:
// Caigo para lugares, a las tiendas de gastronomía y bebidas.
//
// Se usa sólo el rubro que cargó la tienda, en esta base: no se consulta a otra app ni a Clerk, y no
// sale ningún dato. Vienen prendidas. Cada una se saca en cualquier plan desde la tarjeta («Ya la uso /
// No me interesa», el retiro gratuito del art. 27 de la Ley 25.326, u «Ocultar por 30 días»); apagarlas
// todas (sugerencias_apagadas, el interruptor de Configuración) es sólo de los planes pagos (pedido de
// Nahuel, 26/11/2026): en Gratis, o en la prueba, el interruptor no está y lo apagado antes no cuenta.
// Todo junto se apaga con SUGERENCIAS_ACTIVAS=false (el valor por defecto del código).
package sugerencias

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nawesan12/mostrador-v2/apps/api/internal/plataforma/limite"
)

type tx interface {
	EnTienda(context.Context, string, func(pgx.Tx) error) error
}

// Sugerencia es lo que leen la web, iOS y Android: una sola fuente para los textos.
type Sugerencia struct {
	ID     string `json:"id"`
	Marca  string `json:"marca"`
	Sello  string `json:"sello"`
	Titulo string `json:"titulo"`
	CTA    string `json:"cta"`
	URL    string `json:"url"`
	// Imagen cuadrada (la fila), y la 2:1 que la web usa desde 768 px. Absolutas, desde la web.
	Imagen string `json:"imagen"`
	Banner string `json:"banner"`
	// Color de la marca sugerida: el fondo de la imagen mientras carga.
	Color string `json:"color"`
}

// Marcas que se pueden sugerir (pedido de Nahuel, 25/11/2026): nunca otra.
var Marcas = []string{"tulocalweb", "tengolibre", "caigo"}

// Dominios a los que puede llevar una sugerencia.
var Dominios = []string{"tulocalweb.com.ar", "tengolibre.com.ar", "caigo.com.ar", "lugares.caigo.com.ar"}

// Catalogo de esta app. Imagen y Banner son caminos de la web: Servicio les pone el sitio adelante.
// Las imágenes llevan la versión en el nombre (se cachean un año): si cambia la foto, cambia el nombre.
var Catalogo = []Sugerencia{{
	ID:    "tlw-caigo",
	Marca: "caigo",
	Sello: "De Grupo Vimo",
	// En una leída: qué gana el local (gente nueva), con qué (sus eventos) y dónde (Caigo). El título
	// entra en 32 caracteres (la anatomía del plan) y el CTA sigue la misma idea. Espacio duro en
	// «tus eventos» para que, si corta, no quede una viuda.
	Titulo: "Sumá gente nueva con tus\u00a0eventos",
	CTA:    "Publicalos en Caigo",
	// El alta del lugar: sin sesión, /registro lleva a /ingresar (Google, Apple o mail; la primera vez
	// crea la cuenta) y vuelve a registrar el lugar. El hook de Caigo guarda el utm antes (caigo_origen).
	URL:    "https://lugares.caigo.com.ar/registro?utm_source=tulocalweb&utm_medium=sugerencia&utm_content=tlw-caigo",
	Imagen: "/sugerencias/caigo-lugares-mini-v1.jpg",
	Banner: "/sugerencias/caigo-lugares-banner-v1.jpg",
	Color:  "#15131C",
}}

// Regla: a qué rubros (ids de packages/contrato/rubros.json) se les muestra cada sugerencia.
type Regla struct {
	Sugerencia string
	Rubros     []string
}

// Reglas en orden: se muestra la primera que aplica (y una sola).
var Reglas = []Regla{
	{Sugerencia: "tlw-caigo", Rubros: []string{"gastronomia", "bebidas"}},
}

// Plazos.
const (
	DiasDeGracia = 14 // la cuenta nueva no ve sugerencias
	DiasOculta   = 30 // «Ocultar por 30 días»
)

// Estado es lo que hace falta para decidir, sin tocar la base (los tests de las reglas lo arman).
type Estado struct {
	Rol        string
	Mirada     bool // alguien del equipo de Tu Local Web mirando la tienda
	Rubro      string
	CreadaEn   time.Time
	AltaLista  bool // terminó el onboarding
	Productos  bool // tiene al menos un producto
	Apagadas   bool
	Pago       bool // plan pago (Emprende, Crece o Negocio); la prueba de 14 días es Gratis
	Demo       bool
	Cerrada    bool
	Cerradas   map[string]*time.Time // por marca: hasta cuándo (nil: para siempre)
	ActivasEnv bool                  // SUGERENCIAS_ACTIVAS
}

func porID(id string) (Sugerencia, bool) {
	i := slices.IndexFunc(Catalogo, func(s Sugerencia) bool { return s.ID == id })
	if i < 0 {
		return Sugerencia{}, false
	}
	return Catalogo[i], true
}

// Elegir la sugerencia para ese estado, o nil.
func Elegir(e Estado, ahora time.Time) *Sugerencia {
	switch {
	case !e.ActivasEnv, e.Mirada, e.Demo, e.Cerrada, e.Apagadas && e.Pago:
		return nil
	case e.Rol != "duenio" && e.Rol != "admin":
		return nil
	case !e.AltaLista, !e.Productos:
		return nil
	case ahora.Sub(e.CreadaEn) < DiasDeGracia*24*time.Hour:
		return nil
	}
	for _, r := range Reglas {
		if !slices.Contains(r.Rubros, e.Rubro) {
			continue
		}
		s, ok := porID(r.Sugerencia)
		if !ok {
			continue
		}
		if hasta, cerrada := e.Cerradas[s.Marca]; cerrada && (hasta == nil || ahora.Before(*hasta)) {
			continue
		}
		return &s
	}
	return nil
}

// Servicio arma las rutas. Activas es SUGERENCIAS_ACTIVAS; Sitio, la web que sirve las imágenes.
type Servicio struct {
	Pool    tx
	Activas bool
	Sitio   string
	Ahora   func() time.Time
}

func (s *Servicio) ahora() time.Time {
	if s.Ahora != nil {
		return s.Ahora()
	}
	return time.Now()
}

// leer el estado dentro de una transacción ya abierta (EnTienda). Alcanza con saber si hay un
// producto (EXISTS sobre el índice por tienda), no cuántos. Antes borra los «Ocultar por 30 días» ya
// vencidos: no sirven más y no se guardan (art. 4 inc. 7 de la Ley 25.326).
func leer(ctx context.Context, t pgx.Tx, tiendaID string, ahora time.Time) (Estado, error) {
	e := Estado{Cerradas: map[string]*time.Time{}}
	if _, err := t.Exec(ctx, `DELETE FROM sugerencias_cerradas WHERE tienda_id = $1 AND hasta IS NOT NULL AND hasta <= $2`,
		tiendaID, ahora); err != nil {
		return e, err
	}
	if err := t.QueryRow(ctx, `SELECT rubro, creada_en, onboarding_terminado_en IS NOT NULL, sugerencias_apagadas, demo,
			cerrada_en IS NOT NULL, EXISTS (SELECT 1 FROM productos p WHERE p.tienda_id = t.id), plan <> 'gratis'
		FROM tiendas t WHERE id = $1`, tiendaID).
		Scan(&e.Rubro, &e.CreadaEn, &e.AltaLista, &e.Apagadas, &e.Demo, &e.Cerrada, &e.Productos, &e.Pago); err != nil {
		return e, err
	}
	filas, err := t.Query(ctx, `SELECT marca, hasta FROM sugerencias_cerradas WHERE tienda_id = $1`, tiendaID)
	if err != nil {
		return e, err
	}
	defer filas.Close()
	for filas.Next() {
		var m string
		var h *time.Time
		if err := filas.Scan(&m, &h); err != nil {
			return e, err
		}
		e.Cerradas[m] = h
	}
	return e, filas.Err()
}

// Mostrar elige la sugerencia de la tienda. No cuenta la vista: la cuenta Vista, que la web y las apps
// mandan recién cuando la tarjeta quedó dibujada (con la imagen ya bajada).
func Mostrar(ctx context.Context, pool tx, tiendaID string, ses Sesion, activas bool, ahora time.Time) (*Sugerencia, error) {
	if !activas || ses.Mirada {
		return nil, nil
	}
	var g *Sugerencia
	err := pool.EnTienda(ctx, tiendaID, func(t pgx.Tx) error {
		e, err := leer(ctx, t, tiendaID, ahora)
		if err != nil {
			return err
		}
		e.Rol, e.Mirada, e.ActivasEnv = ses.Rol, ses.Mirada, activas
		g = Elegir(e, ahora)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return g, nil
}

// ErrNoExiste: esa sugerencia no está en el catálogo.
var ErrNoExiste = errors.New("sugerencias: no existe")

// Cerrar la sugerencia: «30d» la oculta 30 días; «siempre», para siempre («Ya la uso»).
func Cerrar(ctx context.Context, pool tx, tiendaID, id, hasta string, ahora time.Time) error {
	s, ok := porID(id)
	if !ok {
		return ErrNoExiste
	}
	var h *time.Time
	switch hasta {
	case "30d":
		v := ahora.Add(DiasOculta * 24 * time.Hour)
		h = &v
	case "siempre":
	default:
		return ErrInvalido
	}
	// Un «Ya la uso» no se degrada: un «30d» que llega después (otra pestaña, otro teléfono, la tarjeta
	// todavía en pantalla) no lo pisa. Es el retiro del art. 27; sólo lo deshace prender el interruptor.
	return pool.EnTienda(ctx, tiendaID, func(t pgx.Tx) error {
		_, err := t.Exec(ctx, `INSERT INTO sugerencias_cerradas (tienda_id, marca, hasta) VALUES ($1, $2, $3)
			ON CONFLICT (tienda_id, marca) DO UPDATE SET hasta = EXCLUDED.hasta, creada_en = now()
			WHERE sugerencias_cerradas.hasta IS NOT NULL`, tiendaID, s.Marca, h)
		return err
	})
}

// ErrInvalido: «hasta» no es «30d» ni «siempre».
var ErrInvalido = errors.New("sugerencias: hasta inválido")

// marcasDelCatalogo: las marcas que esta app puede sugerir (para el estado del interruptor).
func marcasDelCatalogo() []string {
	var m []string
	for _, s := range Catalogo {
		if !slices.Contains(m, s.Marca) {
			m = append(m, s.Marca)
		}
	}
	return m
}

// prendidas: el interruptor de Ajustes tal como lo ve la dueña. Está prendido si no lo apagó y queda
// alguna marca del catálogo sin un «Ya la uso»: si cerró para siempre todo lo que hay, aparece apagado
// (y prenderlo es la forma de deshacerlo).
func prendidas(ctx context.Context, t pgx.Tx, tiendaID string) (bool, error) {
	var v bool
	err := t.QueryRow(ctx, `SELECT NOT t.sugerencias_apagadas AND EXISTS (
			SELECT 1 FROM unnest($2::text[]) m(marca) WHERE NOT EXISTS (
				SELECT 1 FROM sugerencias_cerradas c WHERE c.tienda_id = t.id AND c.marca = m.marca AND c.hasta IS NULL))
		FROM tiendas t WHERE t.id = $1`, tiendaID, marcasDelCatalogo()).Scan(&v)
	return v, err
}

// Aplica dice si alguna regla le sugiere algo a ese rubro: si no, el interruptor no se muestra.
func Aplica(rubro string) bool {
	return slices.ContainsFunc(Reglas, func(r Regla) bool { return slices.Contains(r.Rubros, rubro) })
}

// ErrSinPlanPago: el interruptor es de los planes pagos (Gratis y la prueba no lo tienen).
var ErrSinPlanPago = errors.New("sugerencias: el interruptor viene con los planes pagos")

// Prendidas dice si el interruptor «Sugerencias» está prendido, o nil si a esa tienda no le toca
// ninguna (su rubro no está en Reglas, o es la demo): así no se muestra un interruptor que promete
// algo que nunca aparece. Sin plan pago, nil y ErrSinPlanPago (el interruptor tampoco se muestra).
func Prendidas(ctx context.Context, pool tx, tiendaID string) (*bool, error) {
	var v *bool
	err := pool.EnTienda(ctx, tiendaID, func(t pgx.Tx) error {
		var rubro string
		var demo, pago bool
		if err := t.QueryRow(ctx, `SELECT rubro, demo, plan <> 'gratis' FROM tiendas WHERE id = $1`, tiendaID).
			Scan(&rubro, &demo, &pago); err != nil {
			return err
		}
		if demo || !Aplica(rubro) {
			return nil
		}
		if !pago {
			return ErrSinPlanPago
		}
		p, err := prendidas(ctx, t, tiendaID)
		v = &p
		return err
	})
	return v, err
}

// Prender o apagar las sugerencias de la tienda. Pasar de apagado a prendido es un pedido explícito de
// volver a verlas: borra los cierres («Ocultar por 30 días» y «Ya la uso»), en la misma transacción.
// Un PUT que deja prendido lo que ya estaba prendido no borra nada (una pestaña vieja no deshace un
// «Ya la uso» recién tocado en otro lado).
func Prender(ctx context.Context, pool tx, tiendaID string, activas bool) error {
	return pool.EnTienda(ctx, tiendaID, func(t pgx.Tx) error {
		antes, err := prendidas(ctx, t, tiendaID)
		if err != nil {
			return err
		}
		if _, err := t.Exec(ctx, `UPDATE tiendas SET sugerencias_apagadas = $2 WHERE id = $1`, tiendaID, !activas); err != nil {
			return err
		}
		if activas && !antes {
			_, err = t.Exec(ctx, `DELETE FROM sugerencias_cerradas WHERE tienda_id = $1`, tiendaID)
		}
		return err
	})
}

// Zona: el día de las métricas es el de Argentina.
var Zona = func() *time.Location {
	if z, err := time.LoadLocation("America/Argentina/Buenos_Aires"); err == nil {
		return z
	}
	return time.FixedZone("ART", -3*3600)
}()

// sumar una vez mostrada o un clic al contador del día (sin tienda ni persona).
func sumar(ctx context.Context, t pgx.Tx, id string, mostradas, clics int, ahora time.Time) error {
	dia := ahora.In(Zona).Format("2006-01-02")
	_, err := t.Exec(ctx, `INSERT INTO app.sugerencias_metricas (dia, sugerencia_id, mostradas, clics) VALUES ($1, $2, $3, $4)
		ON CONFLICT (dia, sugerencia_id) DO UPDATE SET mostradas = app.sugerencias_metricas.mostradas + EXCLUDED.mostradas,
			clics = app.sugerencias_metricas.clics + EXCLUDED.clics`, dia, id, mostradas, clics)
	return err
}

// UnaVezCada: cada tienda cuenta como mucho una vista y un clic por sugerencia en esta ventana. Es la
// definición única de las métricas para web, iOS y Android: «tiendas que la vieron» y «tiendas que
// tocaron» por día, así el CTR no depende de cuántas veces se recarga el Inicio ni se infla en bucle.
const UnaVezCada = 24 * time.Hour

// contarUnaVez suma la vista o el clic si la tienda no lo sumó en la ventana (auth.intentos, una fila
// por tienda, sugerencia y tipo: la clave se reusa, no crece por día).
func contarUnaVez(ctx context.Context, t pgx.Tx, tiendaID, id string, clic bool, ahora time.Time) error {
	tipo, mostradas, clics := "vista", 1, 0
	if clic {
		tipo, mostradas, clics = "clic", 0, 1
	}
	ok, err := limite.Permitido(ctx, t, "sugerencia:"+tipo+":"+id+":"+tiendaID, 1, UnaVezCada)
	if err != nil || !ok {
		return err
	}
	return sumar(ctx, t, id, mostradas, clics, ahora)
}

// Sesion: lo que sale de la sesión para decidir (no está en la base).
type Sesion struct {
	Rol    string
	Mirada bool
}

// Clic suma un clic sólo si esa tienda, con esa sesión, hoy ve justo esa sugerencia: con la función
// apagada, mirando como equipo, con otro rubro o con la tarjeta cerrada no escribe nada. Una vez por
// tienda y ventana (UnaVezCada).
func Clic(ctx context.Context, pool tx, tiendaID, id string, ses Sesion, activas bool, ahora time.Time) error {
	return contarSiLaVe(ctx, pool, tiendaID, id, ses, activas, true, ahora)
}

// Vista suma una vez mostrada, con las mismas condiciones que Clic. La mandan la web (al cargar la
// imagen) y las apps (al aparecer la tarjeta): una recarga del Inicio o una imagen que no bajó no
// cuentan.
func Vista(ctx context.Context, pool tx, tiendaID, id string, ses Sesion, activas bool, ahora time.Time) error {
	return contarSiLaVe(ctx, pool, tiendaID, id, ses, activas, false, ahora)
}

func contarSiLaVe(ctx context.Context, pool tx, tiendaID, id string, ses Sesion, activas, clic bool, ahora time.Time) error {
	if _, ok := porID(id); !ok {
		return ErrNoExiste
	}
	if !activas || ses.Mirada {
		return nil
	}
	return pool.EnTienda(ctx, tiendaID, func(t pgx.Tx) error {
		e, err := leer(ctx, t, tiendaID, ahora)
		if err != nil {
			return err
		}
		e.Rol, e.Mirada, e.ActivasEnv = ses.Rol, ses.Mirada, activas
		if g := Elegir(e, ahora); g == nil || g.ID != id {
			return nil
		}
		return contarUnaVez(ctx, t, tiendaID, id, clic, ahora)
	})
}

// absoluta le pone el sitio a un camino de la web.
func absoluta(sitio, camino string) string {
	if camino == "" || strings.HasPrefix(camino, "https://") {
		return camino
	}
	return strings.TrimRight(sitio, "/") + camino
}
