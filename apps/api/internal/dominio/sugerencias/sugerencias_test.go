package sugerencias

import (
	"encoding/json"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

var ahora = time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)

// lista: una tienda de gastronomía de dos meses, con productos, el alta terminada y la dueña.
func lista() Estado {
	return Estado{Rol: "duenio", Rubro: "gastronomia", CreadaEn: ahora.AddDate(0, -2, 0), AltaLista: true,
		Productos: true, ActivasEnv: true, Cerradas: map[string]*time.Time{}}
}

func TestReglas(t *testing.T) {
	hace := func(d time.Duration) *time.Time { v := ahora.Add(d); return &v }
	casos := []struct {
		nombre string
		cambio func(*Estado)
		ve     bool
	}{
		{"gastronomía la ve", func(*Estado) {}, true},
		{"bebidas la ve", func(e *Estado) { e.Rubro = "bebidas" }, true},
		{"administración la ve", func(e *Estado) { e.Rol = "admin" }, true},
		{"moda no", func(e *Estado) { e.Rubro = "moda" }, false},
		{"servicios no (TLW no sugiere Tengo Libre)", func(e *Estado) { e.Rubro = "servicios" }, false},
		{"cuenta de 13 días no", func(e *Estado) { e.CreadaEn = ahora.AddDate(0, 0, -13) }, false},
		{"cuenta de 14 días sí", func(e *Estado) { e.CreadaEn = ahora.AddDate(0, 0, -14) }, true},
		{"cuenta vacía no", func(e *Estado) { e.Productos = false }, false},
		{"alta sin terminar no", func(e *Estado) { e.AltaLista = false }, false},
		{"cerrada hace 10 días no", func(e *Estado) { e.Cerradas["caigo"] = hace(20 * 24 * time.Hour) }, false},
		{"cerrada que ya venció sí", func(e *Estado) { e.Cerradas["caigo"] = hace(-time.Hour) }, true},
		{"«Ya la uso» no", func(e *Estado) { e.Cerradas["caigo"] = nil }, false},
		{"cerrada otra marca sí", func(e *Estado) { e.Cerradas["tengolibre"] = nil }, true},
		{"apagadas en Configuración con plan pago no", func(e *Estado) { e.Apagadas, e.Pago = true, true }, false},
		// En Gratis (o en la prueba) el interruptor no existe: lo apagado antes de bajar de plan no cuenta.
		{"apagadas en Gratis sí", func(e *Estado) { e.Apagadas = true }, true},
		{"«Ya la uso» en Gratis no", func(e *Estado) { e.Cerradas["caigo"] = nil; e.Pago = false }, false},
		{"empleado de ventas no", func(e *Estado) { e.Rol = "ventas" }, false},
		{"empleado del local no", func(e *Estado) { e.Rol = "local" }, false},
		{"equipo de TLW mirando no", func(e *Estado) { e.Mirada = true }, false},
		{"tienda demo no", func(e *Estado) { e.Demo = true }, false},
		{"tienda cerrada no", func(e *Estado) { e.Cerrada = true }, false},
		{"SUGERENCIAS_ACTIVAS=false no", func(e *Estado) { e.ActivasEnv = false }, false},
	}
	for _, c := range casos {
		e := lista()
		c.cambio(&e)
		got := Elegir(e, ahora)
		if (got != nil) != c.ve {
			t.Errorf("%s: sugerencia=%v, quería que se vea=%v", c.nombre, got, c.ve)
		}
		if got != nil && got.Marca != "caigo" {
			t.Errorf("%s: sugirió %q", c.nombre, got.Marca)
		}
	}
}

// Cada regla usa ids reales de packages/contrato/rubros.json y apunta a una sugerencia del catálogo.
func TestReglasConIdsReales(t *testing.T) {
	b, err := os.ReadFile("../../../../../packages/contrato/rubros.json")
	if err != nil {
		t.Fatal(err)
	}
	var rubros []struct{ ID string }
	if err := json.Unmarshal(b, &rubros); err != nil {
		t.Fatal(err)
	}
	for _, r := range Reglas {
		if _, ok := porID(r.Sugerencia); !ok {
			t.Errorf("la regla apunta a %q, que no está en el catálogo", r.Sugerencia)
		}
		for _, id := range r.Rubros {
			if !slices.ContainsFunc(rubros, func(x struct{ ID string }) bool { return x.ID == id }) {
				t.Errorf("rubro %q no existe en rubros.json", id)
			}
		}
	}
}

// Sólo marcas permitidas, y Tu Local Web nunca se sugiere a sí misma ni a Tengo Libre.
func TestCatalogoSoloMarcasPermitidas(t *testing.T) {
	if !slices.Equal(Marcas, []string{"tulocalweb", "tengolibre", "caigo"}) {
		t.Fatalf("la lista de marcas cambió: %v (sólo Tu Local Web, Tengo Libre y Caigo)", Marcas)
	}
	for _, s := range Catalogo {
		if !slices.Contains(Marcas, s.Marca) {
			t.Errorf("%s: marca %q no permitida", s.ID, s.Marca)
		}
		if s.Marca == "tulocalweb" || s.Marca == "tengolibre" {
			t.Errorf("%s: Tu Local Web no sugiere %q", s.ID, s.Marca)
		}
		if s.Sello != "De Grupo Vimo" {
			t.Errorf("%s: sello %q", s.ID, s.Sello)
		}
		if n := len([]rune(s.Titulo)); n == 0 || n > 32 {
			t.Errorf("%s: el título tiene %d caracteres (hasta 32)", s.ID, n)
		}
		if s.CTA == "" || !strings.HasPrefix(s.Imagen, "/sugerencias/") || !strings.HasPrefix(s.Banner, "/sugerencias/") {
			t.Errorf("%s: falta el CTA o las imágenes", s.ID)
		}
	}
}

// Cada URL va a un dominio de la lista blanca, por https, y no lleva más que los utm (nunca ref, que
// en Tu Local Web es el código de partner).
func TestCatalogoURLs(t *testing.T) {
	for _, s := range Catalogo {
		if err := urlValida(s); err != "" {
			t.Errorf("%s: %s", s.ID, err)
		}
	}
	malas := []Sugerencia{
		{ID: "x", URL: "https://otramas.com.ar/?utm_source=tulocalweb&utm_medium=sugerencia&utm_content=x"},
		{ID: "x", URL: "http://lugares.caigo.com.ar/?utm_source=tulocalweb&utm_medium=sugerencia&utm_content=x"},
		{ID: "x", URL: "https://lugares.caigo.com.ar/?utm_source=tulocalweb&utm_medium=sugerencia&utm_content=x&ref=abc"},
		{ID: "x", URL: "https://caigo.com.ar.malo.com/?utm_source=tulocalweb&utm_medium=sugerencia&utm_content=x"},
		{ID: "x", URL: "https://lugares.caigo.com.ar/?utm_source=tengolibre&utm_medium=sugerencia&utm_content=x"},
	}
	for _, s := range malas {
		if urlValida(s) == "" {
			t.Errorf("aceptó %s", s.URL)
		}
	}
}

func urlValida(s Sugerencia) string {
	u, err := url.Parse(s.URL)
	if err != nil || u.Scheme != "https" || !slices.Contains(Dominios, u.Hostname()) {
		return "dominio fuera de la lista blanca: " + s.URL
	}
	q := u.Query()
	for k := range q {
		if !slices.Contains([]string{"utm_source", "utm_medium", "utm_content"}, k) {
			return "parámetro de más: " + k
		}
	}
	if q.Get("utm_source") != "tulocalweb" || q.Get("utm_medium") != "sugerencia" || q.Get("utm_content") != s.ID {
		return "utm incompletos: " + u.RawQuery
	}
	return ""
}

func TestAbsoluta(t *testing.T) {
	if got := absoluta("https://tulocalweb.com.ar/", "/sugerencias/a.jpg"); got != "https://tulocalweb.com.ar/sugerencias/a.jpg" {
		t.Fatal(got)
	}
}
