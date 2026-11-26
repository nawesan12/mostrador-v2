package sugerencias

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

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
		e, err := Leer(r.Context(), s.Pool, id)
		if err != nil {
			// Callar antes que romper el Inicio: sin sugerencia.
			slog.Warn("sugerencias: no se pudo leer", "error", err)
			escribir(w, res)
			return
		}
		e.Rol, e.Mirada, e.ActivasEnv = ses.Rol, ses.Mirada, s.Activas
		ahora := s.ahora()
		if g := Elegir(e, ahora); g != nil {
			c := *g
			c.Imagen, c.Banner = absoluta(s.Sitio, c.Imagen), absoluta(s.Sitio, c.Banner)
			res.Sugerencia = &c
			if err := Sumar(r.Context(), s.Pool, id, c.ID, 1, 0, ahora); err != nil {
				slog.Warn("sugerencias: no se sumó la vista", "error", err)
			}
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
	mux.HandleFunc("POST /v1/panel/sugerencia/{id}/clic", con(func(w http.ResponseWriter, r *http.Request, id string) {
		ses, _ := cuentas.SesionDe(r)
		err := Clic(r.Context(), s.Pool, id, r.PathValue("id"), Sesion{Rol: ses.Rol, Mirada: ses.Mirada}, s.Activas, s.ahora())
		switch {
		case errors.Is(err, ErrNoExiste):
			problema.Escribir(w, problema.NoEncontrado("Esa sugerencia no existe."))
		case err != nil:
			problema.Escribir(w, problema.Interno())
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	type ajuste struct {
		Activas *bool `json:"activas"`
	}
	mux.HandleFunc("GET /v1/panel/sugerencias/ajuste", con(func(w http.ResponseWriter, r *http.Request, id string) {
		v, err := Prendidas(r.Context(), s.Pool, id)
		if err != nil {
			problema.Escribir(w, problema.Interno())
			return
		}
		escribir(w, ajuste{Activas: &v})
	}))
	mux.HandleFunc("PUT /v1/panel/sugerencias/ajuste", con(func(w http.ResponseWriter, r *http.Request, id string) {
		var b ajuste
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&b) != nil || b.Activas == nil {
			problema.Escribir(w, problema.Invalido("Falta si van prendidas."))
			return
		}
		if err := Prender(r.Context(), s.Pool, id, *b.Activas); err != nil {
			problema.Escribir(w, problema.Interno())
			return
		}
		escribir(w, b)
	}))
}
