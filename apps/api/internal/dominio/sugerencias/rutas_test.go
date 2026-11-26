package sugerencias_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nawesan12/mostrador-v2/apps/api/internal/dominio/cuentas"
	"github.com/nawesan12/mostrador-v2/apps/api/internal/dominio/listas"
	"github.com/nawesan12/mostrador-v2/apps/api/internal/dominio/sugerencias"
	"github.com/nawesan12/mostrador-v2/apps/api/internal/plataforma/correo"
	"github.com/nawesan12/mostrador-v2/apps/api/internal/plataforma/db/pruebadb"
)

var ctx = context.Background()

// De punta a punta por HTTP, con una sesión de verdad: los casos del plan.
func TestSugerenciaDePuntaAPunta(t *testing.T) {
	b := pruebadb.Nueva(t)
	cs := &cuentas.Servicio{Pool: b.App, Correo: &correo.Memoria{}, Sitio: "https://tulocalweb.test"}
	ses, err := cs.Registrar(ctx, cuentas.Alta{Nombre: "Valeria", Tienda: "Bodegón", Email: "vale@bodegon.com", Clave: "clave-larga-1"},
		cuentas.Cliente{IP: "190.2.3.4"})
	if err != nil {
		t.Fatal(err)
	}
	id := ses.TiendaID
	admin, err := pgx.Connect(ctx, b.AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	sql := func(q string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}

	ahora := time.Now()
	s := &sugerencias.Servicio{Pool: b.App, Activas: true, Sitio: "https://tulocalweb.test", Ahora: func() time.Time { return ahora }}
	mux := http.NewServeMux()
	s.Rutas(mux)
	h := cs.Autenticar(mux)
	pedir := func(metodo, ruta, cuerpo string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(metodo, ruta, strings.NewReader(cuerpo))
		r.Header.Set("Authorization", "Bearer "+ses.Token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	ver := func() *sugerencias.Sugerencia {
		t.Helper()
		w := pedir("GET", "/v1/panel/sugerencia", "")
		if w.Code != 200 {
			t.Fatalf("GET: %d %s", w.Code, w.Body)
		}
		var res struct{ Sugerencia *sugerencias.Sugerencia }
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		return res.Sugerencia
	}

	// Recién creada, vacía y con el alta sin terminar: nada.
	sql(`UPDATE tiendas SET rubro = 'gastronomia' WHERE id = $1`, id)
	if ver() != nil {
		t.Fatal("una cuenta recién creada la ve")
	}
	sql(`UPDATE tiendas SET creada_en = now() - interval '60 days', onboarding_terminado_en = now() WHERE id = $1`, id)
	if ver() != nil {
		t.Fatal("una cuenta vacía la ve")
	}
	stock := 5
	if _, err := listas.Guardar(ctx, b.App, id, "", listas.Editable{Nombre: "Empanada", Precio: 1500, Stock: &stock}); err != nil {
		t.Fatal(err)
	}
	g := ver()
	if g == nil || g.ID != "tlw-caigo" || g.Imagen != "https://tulocalweb.test/sugerencias/caigo-lugares-mini-v1.jpg" {
		t.Fatalf("gastronomía: %+v", g)
	}

	// Moda no; bebidas sí.
	sql(`UPDATE tiendas SET rubro = 'moda' WHERE id = $1`, id)
	if ver() != nil {
		t.Fatal("moda la ve")
	}
	sql(`UPDATE tiendas SET rubro = 'bebidas' WHERE id = $1`, id)
	if ver() == nil {
		t.Fatal("bebidas no la ve")
	}

	// Alta sin terminar.
	sql(`UPDATE tiendas SET onboarding_terminado_en = NULL WHERE id = $1`, id)
	if ver() != nil {
		t.Fatal("con el alta sin terminar la ve")
	}
	sql(`UPDATE tiendas SET onboarding_terminado_en = now() WHERE id = $1`, id)

	// Ocultar 30 días: no vuelve hasta pasado el plazo.
	if w := pedir("POST", "/v1/panel/sugerencia/tlw-caigo/cerrar", `{"hasta":"30d"}`); w.Code != 204 {
		t.Fatalf("cerrar: %d %s", w.Code, w.Body)
	}
	if ver() != nil {
		t.Fatal("cerrada, volvió enseguida")
	}
	ahora = ahora.Add(29 * 24 * time.Hour)
	if ver() != nil {
		t.Fatal("volvió a los 29 días")
	}
	ahora = ahora.Add(2 * 24 * time.Hour)
	if ver() == nil {
		t.Fatal("no volvió a los 31 días")
	}

	// «Ya la uso»: para siempre.
	if w := pedir("POST", "/v1/panel/sugerencia/tlw-caigo/cerrar", `{"hasta":"siempre"}`); w.Code != 204 {
		t.Fatalf("siempre: %d", w.Code)
	}
	ahora = ahora.Add(400 * 24 * time.Hour)
	if ver() != nil {
		t.Fatal("«Ya la uso» volvió")
	}
	// Un «30d» que llega después (otra pestaña, otro teléfono) no lo degrada.
	if w := pedir("POST", "/v1/panel/sugerencia/tlw-caigo/cerrar", `{"hasta":"30d"}`); w.Code != 204 {
		t.Fatalf("30d después de siempre: %d", w.Code)
	}
	ahora = ahora.Add(31 * 24 * time.Hour)
	if ver() != nil {
		t.Fatal("un «30d» posterior pisó el «Ya la uso»")
	}
	// Con todo el catálogo cerrado para siempre, el interruptor se ve apagado (no promete lo que no
	// pasa) y prenderlo es la forma de deshacer el «Ya la uso».
	ajuste := func() string {
		t.Helper()
		return pedir("GET", "/v1/panel/sugerencias/ajuste", "").Body.String()
	}
	if a := ajuste(); !strings.Contains(a, `"activas":false`) {
		t.Fatalf("con «Ya la uso» el interruptor dice: %s", a)
	}
	if w := pedir("PUT", "/v1/panel/sugerencias/ajuste", `{"activas":true}`); w.Code != 200 {
		t.Fatalf("prender: %d %s", w.Code, w.Body)
	}
	if ver() == nil || !strings.Contains(ajuste(), `"activas":true`) {
		t.Fatal("prender el interruptor no deshizo el «Ya la uso»")
	}
	// Un PUT que deja prendido lo que ya estaba prendido no borra un «Ocultar por 30 días».
	pedir("POST", "/v1/panel/sugerencia/tlw-caigo/cerrar", `{"hasta":"30d"}`)
	pedir("PUT", "/v1/panel/sugerencias/ajuste", `{"activas":true}`)
	if ver() != nil {
		t.Fatal("un PUT sin cambio borró el cierre de 30 días")
	}
	sql(`DELETE FROM sugerencias_cerradas WHERE tienda_id = $1`, id)

	// Errores de cierre.
	if w := pedir("POST", "/v1/panel/sugerencia/otra/cerrar", `{"hasta":"30d"}`); w.Code != 404 {
		t.Fatalf("otra: %d", w.Code)
	}
	if w := pedir("POST", "/v1/panel/sugerencia/tlw-caigo/cerrar", `{"hasta":"mañana"}`); w.Code != 400 {
		t.Fatalf("hasta inválido: %d", w.Code)
	}

	// El interruptor de Ajustes.
	if w := pedir("PUT", "/v1/panel/sugerencias/ajuste", `{"activas":false}`); w.Code != 200 {
		t.Fatalf("apagar: %d %s", w.Code, w.Body)
	}
	if w := pedir("GET", "/v1/panel/sugerencias/ajuste", ""); !strings.Contains(w.Body.String(), `"activas":false`) {
		t.Fatalf("ajuste: %s", w.Body)
	}
	if ver() != nil {
		t.Fatal("apagada en Ajustes la ve")
	}
	pedir("PUT", "/v1/panel/sugerencias/ajuste", `{"activas":true}`)
	if ver() == nil {
		t.Fatal("prendida de nuevo no la ve")
	}

	// El clic suma; mostradas y clics quedan sin tienda ni persona.
	if w := pedir("POST", "/v1/panel/sugerencia/tlw-caigo/clic", ``); w.Code != 204 {
		t.Fatalf("clic: %d", w.Code)
	}
	var mostradas, clics int
	if err := admin.QueryRow(ctx, `SELECT sum(mostradas), sum(clics) FROM app.sugerencias_metricas WHERE sugerencia_id = 'tlw-caigo'`).
		Scan(&mostradas, &clics); err != nil || mostradas < 4 || clics != 1 {
		t.Fatalf("métricas: %d mostradas, %d clics (%v)", mostradas, clics, err)
	}

	// Un empleado: null.
	sql(`UPDATE auth.membresias SET rol = 'ventas' WHERE tienda_id = $1`, id)
	if ver() != nil {
		t.Fatal("un empleado la ve")
	}
	sql(`UPDATE auth.membresias SET rol = 'admin' WHERE tienda_id = $1`, id)
	if ver() == nil {
		t.Fatal("administración no la ve")
	}

	// SUGERENCIAS_ACTIVAS=false: nada.
	s.Activas = false
	if ver() != nil {
		t.Fatal("apagadas en el servidor y se ve")
	}

	// Sin sesión: 401.
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/v1/panel/sugerencia", nil))
	if w.Code != 401 {
		t.Fatalf("sin sesión: %d", w.Code)
	}

	// Se borra con la tienda (la purga de las cuentas cerradas).
	if w := pedir("POST", "/v1/panel/sugerencia/tlw-caigo/cerrar", `{"hasta":"siempre"}`); w.Code != 204 {
		t.Fatal(w.Code)
	}
	sql(`UPDATE tiendas SET cerrada_en = now() - interval '100 days' WHERE id = $1`, id)
	var borrada bool
	if err := b.App.EnTx(ctx, func(t pgx.Tx) error {
		return t.QueryRow(ctx, `SELECT app.purgar_tienda($1, 90)`, id).Scan(&borrada)
	}); err != nil || !borrada {
		t.Fatalf("purga: %v %v", borrada, err)
	}
	var quedan int
	_ = admin.QueryRow(ctx, `SELECT count(*) FROM sugerencias_cerradas WHERE tienda_id = $1`, id).Scan(&quedan)
	if quedan != 0 {
		t.Fatalf("quedaron %d cierres de una tienda borrada", quedan)
	}
}
