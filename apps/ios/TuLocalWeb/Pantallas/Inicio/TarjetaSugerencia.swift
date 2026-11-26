import SwiftUI
import UIKit

/// La sugerencia con su imagen ya bajada: lo que guarda el Inicio (un struct, no una tupla en @State).
/// Dos son iguales si son la misma sugerencia; la imagen no se compara.
struct SugerenciaLista: Equatable {
    let sugerencia: Sugerencia
    let imagen: UIImage

    static func == (a: SugerenciaLista, b: SugerenciaLista) -> Bool { a.sugerencia == b.sugerencia }
}

/// La sugerencia de la casa del Inicio (docs/laminas/sugerencia.html): otra app de Grupo Vimo según el
/// rubro de la tienda, debajo de las acciones y de «Para hacer hoy». Viene de /v1/panel/sugerencia, que
/// las apps viejas no llaman. Inicio la pide aparte del tablero (sin async let), una vez por tienda, y
/// trae la imagen antes: si no hay sugerencia, si falla o si la imagen no baja, no se dibuja nada. La
/// cruz abre «Ocultar por 30 días», «No mostrarla más» (esta marca, para siempre) y «Apagar las
/// sugerencias» (todas, como el interruptor de Cuenta); al elegir se va en el acto y el pedido sale atrás.
struct TarjetaSugerencia: View {
    var sugerencia: Sugerencia
    var imagen: UIImage
    var paleta: PaletaTienda
    var cerrar: (_ hasta: String) -> Void
    var apagar: () -> Void
    @Environment(Estado.self) private var estado
    @Environment(Navegacion.self) private var nav

    var body: some View {
        ZStack(alignment: .topTrailing) {
            Button(action: abrir) {
                HStack(spacing: 14) {
                    Image(uiImage: imagen)
                        .resizable().scaledToFill()
                        .frame(width: 72, height: 72)
                        .background(Color(hex: PaletaTienda.leer(sugerencia.color ?? "") ?? 0x15131C))
                        .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
                        .overlay(RoundedRectangle(cornerRadius: 16, style: .continuous).strokeBorder(C.linea, lineWidth: 1))
                        .accessibilityHidden(true)
                    VStack(alignment: .leading, spacing: 3) {
                        Text(sugerencia.sello).estilo(.footnoteFuerte).foregroundStyle(C.texto2)
                        Text(Formato.sinViudas(sugerencia.titulo)).estilo(Estilo(tamano: 15, peso: .semibold, relativo: .subheadline))
                            .foregroundStyle(C.texto).fixedSize(horizontal: false, vertical: true)
                        // La flecha es un dibujo: VoiceOver lee sólo el texto (como el ícono de la web).
                        HStack(spacing: 4) {
                            Text(sugerencia.cta).estilo(Estilo(tamano: 14, peso: .bold, relativo: .footnote))
                            Image(systemName: "arrow.right").font(.system(size: 12, weight: .bold)).accessibilityHidden(true)
                        }
                        .foregroundStyle(paleta.tinta)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
                .padding(14).padding(.trailing, 30)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            // Un solo botón, igual que en Android (Role.Button).
            .accessibilityElement(children: .combine)

            Menu {
                Button("Ocultar por 30 días") { cerrar("30d") }
                Button("No mostrarla más") { cerrar("siempre") }
                Button("Apagar las sugerencias") { apagar() }
            } label: {
                Image(systemName: "xmark").font(.system(size: 13, weight: .bold)).foregroundStyle(C.texto3)
                    .frame(width: 44, height: 44).contentShape(Rectangle())
            }
            .accessibilityLabel("Ocultar sugerencia")
            .padding(4)
        }
        .relieve()
        // Se dibujó (con la imagen ya bajada): cuenta la vista, una por tienda y día (el GET no cuenta).
        .task(id: sugerencia.id) { try? await estado.api.hacer("POST", "/v1/panel/sugerencia/\(sugerencia.id)/vista") }
    }

    private func abrir() {
        guard let u = URL(string: sugerencia.url) else { return }
        let id = sugerencia.id
        Task { try? await estado.api.hacer("POST", "/v1/panel/sugerencia/\(id)/clic") }
        nav.web = u
    }
}
