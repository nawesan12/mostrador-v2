package sugerencias

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/nawesan12/mostrador-v2/apps/api/internal/dominio/cuentas"
	"github.com/nawesan12/mostrador-v2/apps/api/internal/plataforma/problema"
)

func escribir(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

// Rutas del panel. GET responde siempre 200: {"sugerencia": null} o la sugerencia. Cerrar, el clic y
// el interruptor de Ajustes piden el permiso «tienda» (dueña y administración; roles.Rutas).
func (s *Servicio) Rutas(mux *http.ServeMux) {
	con := func(h func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			id := cuentas.TiendaDe(r)
			if id == "" {
				problema.Escribir(w, problema.SinSesion())
				return
			}
			h(w, r, id)
		}
	}
	mux.HandleFunc("GET /v1/panel/sugerencia", con(func(w http.ResponseWriter, r *http.Request, id string) {
		var res struct {
			Sugerencia *Sugerencia `json:"sugerencia"`
		}
		ses, _ := cuentas.SesionDe(r)
		if !s.Activas || ses.Mirada || (ses.Rol != "duenio" && ses.Rol != "admin") {
			escribir(w, res)
			return
		}
		g, err := Mostrar(r.Context(), s.Pool, id, Sesion{Rol: ses.Rol, Mirada: ses.Mirada}, s.Activas, s.ahora())
		if err != nil {
			// Callar antes que romper el Inicio: sin sugerencia.
			slog.Warn("sugerencias: no se pudo leer", "error", err)
		}
		if g != nil {
			c := *g
			c.Imagen, c.Banner = absoluta(s.Sitio, c.Imagen), absoluta(s.Sitio, c.Banner)
			res.Sugerencia = &c
		}
		escribir(w, res)
	}))
	mux.HandleFunc("POST /v1/panel/sugerencia/{id}/cerrar", con(func(w http.ResponseWriter, r *http.Request, id string) {
		var b struct {
			Hasta string `json:"hasta"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&b) != nil {
			problema.Escribir(w, problema.Invalido("Falta hasta cuándo: «30d» o «siempre»."))
			return
		}
		err := Cerrar(r.Context(), s.Pool, id, r.PathValue("id"), b.Hasta, s.ahora())
		switch {
		case errors.Is(err, ErrNoExiste):
			problema.Escribir(w, problema.NoEncontrado("Esa sugerencia no existe."))
		case errors.Is(err, ErrInvalido):
			problema.Escribir(w, problema.Invalido("Falta hasta cuándo: «30d» o «siempre»."))
		case err != nil:
			problema.Escribir(w, problema.Interno())
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	contar := func(f func(context.Context, tx, string, string, Sesion, bool, time.Time) error) http.HandlerFunc {
		return con(func(w http.ResponseWriter, r *http.Request, id string) {
			ses, _ := cuentas.SesionDe(r)
			err := f(r.Context(), s.Pool, id, r.PathValue("id"), Sesion{Rol: ses.Rol, Mirada: ses.Mirada}, s.Activas, s.ahora())
			switch {
			case errors.Is(err, ErrNoExiste):
				problema.Escribir(w, problema.NoEncontrado("Esa sugerencia no existe."))
			case err != nil:
				problema.Escribir(w, problema.Interno())
			default:
				w.WriteHeader(http.StatusNoContent)
			}
		})
	}
	mux.HandleFunc("POST /v1/panel/sugerencia/{id}/clic", contar(Clic))
	mux.HandleFunc("POST /v1/panel/sugerencia/{id}/vista", contar(Vista))
	type ajuste struct {
		Activas *bool `json:"activas"`
	}
	// El interruptor existe sólo para quien puede ver la tarjeta: con SUGERENCIAS_ACTIVAS=false, para
	// el equipo mirando la tienda, para quien no es dueña ni administración y para los rubros sin
	// ninguna regla, GET responde {"activas": null} (las tres plataformas esconden el renglón) y PUT, 409.
	// Sin plan pago, GET también responde null y PUT, 403 (sugerencias_plan_pago): las sugerencias vienen
	// prendidas y sólo se apagan todas con un plan pago; cada una se saca gratis desde la tarjeta.
	sinAjuste := func(r *http.Request) bool {
		ses, _ := cuentas.SesionDe(r)
		return !s.Activas || ses.Mirada || (ses.Rol != "duenio" && ses.Rol != "admin")
	}
	mux.HandleFunc("GET /v1/panel/sugerencias/ajuste", con(func(w http.ResponseWriter, r *http.Request, id string) {
		if sinAjuste(r) {
			escribir(w, ajuste{})
			return
		}
		v, err := Prendidas(r.Context(), s.Pool, id)
		if err != nil && !errors.Is(err, ErrSinPlanPago) {
			problema.Escribir(w, problema.Interno())
			return
		}
		escribir(w, ajuste{Activas: v})
	}))
	mux.HandleFunc("PUT /v1/panel/sugerencias/ajuste", con(func(w http.ResponseWriter, r *http.Request, id string) {
		var b ajuste
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&b) != nil || b.Activas == nil {
			problema.Escribir(w, problema.Invalido("Falta si van prendidas."))
			return
		}
		sinSugerencias := problema.Conflicto("sin_sugerencias", "Esta tienda no tiene sugerencias.")
		if sinAjuste(r) {
			problema.Escribir(w, sinSugerencias)
			return
		}
		if v, err := Prendidas(r.Context(), s.Pool, id); errors.Is(err, ErrSinPlanPago) {
			problema.Escribir(w, ProblemaSinPlanPago())
			return
		} else if err != nil {
			problema.Escribir(w, problema.Interno())
			return
		} else if v == nil {
			problema.Escribir(w, sinSugerencias)
			return
		}
		if err := Prender(r.Context(), s.Pool, id, *b.Activas); err != nil {
			problema.Escribir(w, problema.Interno())
			return
		}
		escribir(w, b)
	}))
}

// ProblemaSinPlanPago: el PUT del interruptor en Gratis o en la prueba (403).
func ProblemaSinPlanPago() *problema.Problema {
	p := problema.SinPermiso("Apagar todas las sugerencias viene con los planes pagos. Cada una la podés sacar desde la tarjeta, con «Ya la uso / No me interesa».")
	p.Codigo, p.Titulo = "sugerencias_plan_pago", "Hace falta un plan pago"
	return p
}
