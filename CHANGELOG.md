# Changelog

Formato obligatorio (lo valida `scripts/changelog-check.sh` en CI): una sección por versión, de la
más nueva a la más vieja, titulada `## [X.Y.Z] - AAAA-MM-DD`, con dos partes y al menos un ítem en
cada una:

- `### Para todos`: lo que se anuncia en el canal de novedades de Discord (el release con el link
  del instalador y, cuando Microsoft la publica, la Store). Para jugadores, sin tecnicismos.
- `### Técnico`: el detalle real del cambio, para quien mantiene el código. Va, junto con lo de
  arriba, en las notas del GitHub Release.

Al taggear `vX.Y.Z` la versión tiene que estar arriba de todo. La 0.4.0 es el inicio de este
changelog: resume todo lo que hace la app hasta ahí.

## [0.7.1] - 2026-12-23

### Para todos

- Nuevo: el gráfico de daño y sanación por segundo de cada jefe, dentro del juego, en Encuentros. Sale en las peleas que se lean a partir de esta versión y necesita el addon 0.35.1.

### Técnico

- `Fight` suma `Step`, `Dps` y `Hps`: lo que hizo la banda en a lo sumo 60 tramos. Van al final del encabezado de cada pelea en `Combat.lua`, así que un addon anterior los ignora. Lo ya guardado no se vuelve a leer: puede que esos registros ya no estén.

## [0.7.0] - 2026-12-22

### Para todos

- Nuevo: rendimiento en las bandas. La app lee el registro de combate en tu PC y, al terminar cada jefe, puntúa a cada jugador de 0 a 100 contra los de su mismo rol: daño o sanación, tiempo activo, daño evitable (por ahora en Onyxia) y tiempo vivo.
- Se ve en la pestaña nueva «Rendimiento» de la app y dentro del juego, en el addon, con /reload y /rt jugadores. No hace falta ningún otro programa.
- Los puntajes no se suben: quedan en tu PC, se guardan 8 semanas y se pueden apagar cuando quieras.

### Técnico

- Paquete `internal/combat`: parser propio del registro (formato moderno y viejo, nombres con apellido de WoW Forever, mascotas, escudos), puntaje por rol e historial en `combat.json`. `internal/app/combat.go` lo corre cada 20 s, aparte del ciclo de subida, y `addon.WriteCombat` deja `Combat.lua` en la carpeta del addon (lo lee el addon 0.34.0 o superior).
- Panel: pestaña «Rendimiento» (`GET /api/combat`) y ajuste `combat` en `POST /api/settings`. Los atajos de las pestañas pasan a ser 1–6.

## [0.6.5] - 2026-12-06

### Para todos

- Si Windows bloquea la actualización automática (pasa con **Control inteligente de aplicaciones** activado, porque el instalador todavía no está firmado), la app ya no muestra un error técnico: explica qué pasó y ofrece un botón **Instalar desde la Microsoft Store**, que no se bloquea y se actualiza sola. Y no vuelve a intentar sola esa misma versión.

### Técnico

- `blockedByPolicy`: reconoce `syscall.Errno` 4551 (WDAC / Smart App Control) y 1260 (AppLocker / SRP), o el texto del error, al lanzar el instalador. Se recuerda la versión bloqueada (`appBlocked`): la revisión automática no la reintenta y `AppUpdate.blocked` + `storeUrl` hacen que el panel muestre el botón de la Store en lugar de «Actualizar a vX» (también el atajo B). Pruebas en `internal/app/selfupdate_test.go`.

## [0.6.4] - 2026-12-06

### Para todos

- Los eventos de la guild y las inscripciones llegan al juego más rápido: apenas alguien se anota (por Discord, la web o el addon), la app vuelve a bajar la lista en el momento, en vez de esperar hasta 4 minutos. En el juego se ve al entrar o con /reload, y el addon se la pasa a los compañeros de la guild que no tienen la app.

### Técnico

- SSE `/api/uploader/events`: el evento nuevo `plans` (el sitio lo manda, agrupado cada 5 s, cuando cambia una raid o una inscripción) dispara `SyncPlans` al toque. `SyncPlans` corre de a uno (`plansRun`), porque ahora la llaman el latido y el aviso.

## [0.6.3] - 2026-11-01

### Para todos

- Los planes de tus personajes llegan al juego aunque otro programa (el antivirus o el mismo juego) esté mirando el archivo justo en ese momento: la app reintenta en vez de mostrar «Acceso denegado». Si igual no puede, lo avisa una sola vez con un mensaje claro y lo vuelve a intentar sola.

### Técnico

- `addon.WritePlans`: el reemplazo de `Plans.lua` (temporal + `os.Rename`) reintenta 6 veces con espera creciente (~4 s en total) y, si el archivo quedó de solo lectura, le agrega permiso de escritura. Antes un solo `MoveFileEx` fallido (archivo abierto sin `FILE_SHARE_DELETE` por el antivirus, el indexador o el juego) cortaba con «Acceso denegado» y quedaba hasta el próximo latido.
- `SyncPlans`: el error de cada versión de WoW se anota en la actividad solo cuando cambia (antes se repetía cada 4 min), y el de permisos con un texto para el jugador en vez del error crudo de Windows.

## [0.6.2] - 2026-11-01

### Para todos

- **Ventana con la cara de la app**: la barra de arriba de Windows se reemplaza por una propia, oscura y con los botones de minimizar, maximizar y cerrar en dorado. Se arrastra para mover la ventana, con doble clic se maximiza o restaura, y cerrar sigue dejando la app en la bandeja.
- La barra de pestañas ya no muestra una barra de desplazamiento al costado.

### Técnico

- `internal/window`: la ventana sigue siendo `WS_OVERLAPPEDWINDOW` (acople, animaciones, bordes para redimensionar) pero se subclasea su wndproc para que `WM_NCCALCSIZE` le devuelva el alto del título al contenido (maximizada, se descuenta `SM_CYSIZEFRAME + SM_CXPADDEDBORDER` para que no se corte arriba). El panel pide las acciones con `rtWin(min|max|close|drag|resize-top|resize-topleft|resize-topright)` (vía `Dispatch`; arrastrar y el borde de arriba son `WM_NCLBUTTONDOWN` con `HTCAPTION`/`HTTOP…`; cerrar es `WM_CLOSE`, como la × nativa) y consulta `rtWinMaximized()` para el ícono de maximizar/restaurar.
- Panel: `#titlebar` solo aparece si existe `rtWin` (en el navegador queda igual). El arrastre empieza al mover el mouse 3 px, para que el doble clic llegue. Pestañas: la línea inferior pasa a ser un fondo y se saca el `margin-bottom:-1px` de la activa, que hacía desbordar 1 px la barra y mostraba un scroll vertical en WebView2; `overflow-y:hidden` y scroll horizontal sin barra. Barra de desplazamiento de la página en los colores de la app (`scrollbar-color`).

## [0.6.1] - 2026-11-01

### Para todos

- **Addon: «Buscar actualización» e «Instalar» por separado**: buscar te dice si tenés la última («Tenés la última (v0.4.1)») o si hay una nueva, e «Instalar» la instala en tus versiones de WoW. Mientras trabaja se ve «Buscando…» o «Instalando…» y al final el resultado.
- **«Instalar y actualizar el addon solo»**: con el interruptor prendido, la app instala el addon y lo mantiene al día sin que toques nada (al prenderlo, busca en el momento).
- **«Buscar actualización» de la app**: ahora se nota el click y se ve que está buscando; al terminar dice si estás al día o si hay una versión nueva, con el botón para actualizar.
- Los botones 🧩 y 🔄 de arriba también muestran que están trabajando y avisan el resultado con un cartel.

### Técnico

- Addon: `CheckAddon(force)` se separa en `StartAddonCheck` (`POST /api/addon/check`, solo consulta `latest.json`) y `StartAddonInstall` (`POST /api/addon/install`, instala la versión encontrada en las versiones de WoW habilitadas que no la tienen). Los dos corren en segundo plano y la respuesta ya trae la operación en curso; `CheckAddon()` queda para la revisión automática (al abrir, cada 6 h, al aceptar y al prender el interruptor) e instala solo con `addonAutoUpdate`. El estado va en `status.addon` (`busy` checking|installing, `result` uptodate|available|installed|error, `error`, `at`, `pending`); una operación a la vez.
- App: `StartAppCheck(install)` reemplaza a `CheckApp(true)`: `POST /api/app/check` solo busca (antes «Buscar» también instalaba si encontraba algo) y `POST /api/app/update` busca e instala. `appUpdate` suma `checking`, `checkedAt` y `error`.
- Panel: el botón se deshabilita con un spinner al menos 800 ms (aunque la respuesta sea instantánea) y consulta el estado cada 400 ms hasta que termina; los íconos de la barra giran y, si el pedido vino de la barra o de otra pestaña, el resultado sale en un cartel.

## [0.6.0] - 2026-10-29

### Para todos

- **Tus planes llegan solos al juego**: los personajes del Planificador de personajes de la web que vinculaste a uno real se copian al addon (al abrir la app y cada pocos minutos). En el juego, **/reload** y **/rt plan** para ver la ruta de profesión, los talentos y el Legado contra tu avance.

### Técnico

- `SyncPlans`: `GET /api/uploader/plans` (Plans.lua armado por el sitio) al arrancar y con el latido de 4 min; `addon.WritePlans` lo deja en `AddOns/RebirthTrack/Plans.lua` de cada versión de WoW habilitada que tenga el addon, solo si cambió (escritura atómica). Tras reinstalar el addon (que reemplaza la carpeta) se vuelve a escribir. Un sitio sin el endpoint (404) se ignora.

## [0.5.5] - 2026-10-26

### Para todos

- En «Mis PCs» de la web, la PC aparece en línea (punto verde) mientras la app esté prendida, aunque no estés en una banda ni haya nada nuevo que subir.

### Técnico

- Latido: `refreshConfig` (`GET /api/uploader/config`) cada 4 min desde el bucle principal, independiente de la frecuencia de subida. Antes solo se hablaba con el sitio al arrancar o al subir algo, y `lastSeenAt` (la web marca en línea con < 10 min) quedaba viejo. De paso, los cambios de config del sitio llegan sin reiniciar la app.

## [0.5.4] - 2026-10-25

### Para todos

- **Lo subido, a la vista**: en Actividad, el botón «Lo subido» muestra todo lo que esta PC mandó a la web, separado por tipo (registros de combate con cada lote, y cada tipo de archivo del juego con sus versiones). Con «Ver» se abre exactamente lo que recibió el sitio: las líneas del registro o el archivo, y lo que el sitio tomó de él.

### Técnico

- Panel: selector «Registro / Lo subido» en `#activitySec` y visor modal (Esc o clic afuera para cerrar). Datos del sitio (≥ 0.8.10) vía `GET /api/uploads` y `GET /api/uploads/data?kind=batch|file&id=` del panel → `api.Uploads` / `api.UploadData` (`/api/uploader/uploads…`), pasados tal cual. Se consulta al abrir la vista o con «Actualizar», no en el refresco de 3 s. El límite de lectura de respuestas del sitio sube de 1 a 8 MB (el contenido llega a 1 MB de texto).

## [0.5.3] - 2026-10-25

### Para todos

- **La actividad se ve siempre**: el registro de lo que va haciendo la app queda abajo de todo en cualquier pestaña, no solo en Inicio.
- **Configuraciones en un solo lugar**: la pestaña «World of Warcraft» pasa a llamarse «Configuraciones» y junta las opciones de la app (inicio con Windows y actualización) con las de World of Warcraft (carpeta, versiones y addon). La pestaña «Cuenta y app» queda como «Cuenta».
- **La ventana abre del tamaño justo**: la primera vez ocupa el alto disponible de la pantalla para que entre todo lo que hay que leer y aceptar, y en pantallas chicas o con zoom de Windows ya no queda cortada ni con la barra de título afuera.

### Técnico

- Panel (`internal/ui/index.html`): `#activitySec` sale de la pestaña `home` y va al final de `main` (con alto máximo y scroll); `#appSec` pasa de `cfg` a `wow`, arriba de `#wow`. Los ids de pestaña y los atajos 1–5 no cambian.
- Ventana (`internal/window/window_windows.go`, `placeWindow`): sin tamaño guardado abre de 1120 × hasta 1280 (lo que mide la vista de la primera vez, ~1220) achicado al área útil del monitor (`GetMonitorInfoW`, sin la barra de tareas) y centrada ahí. Antes era fija de 1120×780 y centrada con `SM_CYSCREEN` en aritmética sin signo: en pantallas de menos de 780 de alto lógico (ej. 1080p al 150 %) quedaba con la barra de título fuera de la pantalla. La posición guardada y el mínimo (900×620) también se ajustan al área útil. La app no declara DPI, así que todo va en unidades lógicas.

## [0.5.2] - 2026-10-25

### Para todos

- **Te enterás al toque si desvinculás la PC desde la web**: la app se abre sola y te avisa que la desvincularon (y cuándo). Si la PC estaba apagada, te avisa apenas arranca.

### Técnico

- La app mantiene abierto el stream de avisos del sitio (`GET /api/uploader/events`, SSE, sitio ≥ 0.8.9) mientras está vinculada: con `revoked` (o un 401 al reconectar) borra el token, guarda `UnlinkedAt` y llama a `OnUnlinked` (abre el panel). Antes solo se enteraba cuando intentaba subir algo y el sitio le contestaba 401. Reconecta sola: 5 s después de un corte, con espera creciente hasta 2 min si falla, 10 min si el sitio no tiene el endpoint; si pasan 90 s sin ping, da la conexión por colgada.
- Un 401 solo desvincula si sigue siendo el token con el que se preguntó (no el de una vinculación posterior). El panel muestra «Desvinculada» y la fecha hasta que se vuelve a vincular; desvincular a mano no deja el aviso.

## [0.5.1] - 2026-10-24

### Para todos

- **Sin casilla «Enviar mi balance»**: el addon ya no anota el balance, las bolsas ni el banco de nadie (de oro e inventario, solo los de la guild), así que la casilla no hace falta.

### Técnico

- Fuera `state.NoBalance`, `StripBalance`, `X-Balance` y la escritura de `AppSettings.lua`; la pasada de relevamientos borra el `AppSettings.lua` que dejó la v0.5.0 en la carpeta del addon (el addon 0.3.2 ya no lo carga).

## [0.5.0] - 2026-10-23

### Para todos

- **Enviar mi balance**: casilla nueva en «Qué se releva». Activada, el addon anota el balance de tus personajes y la app lo sube; si la desactivás, el addon deja de anotarlo, la app no lo manda y el sitio borra el que tenía. El balance del banco de la guild se manda igual.

### Técnico

- `state.NoBalance` (casilla desactivada). La app escribe `Interface/AddOns/RebirthTrack/AppSettings.lua` (`RebirthTrackApp = { balance = … }`) en cada versión con el addon instalado: al cambiar la casilla, al instalar el addon y en cada pasada de relevamientos si cambió. El addon (v0.3.1) solo anota `mo1` con `balance = true`.
- Con la casilla desactivada, `StripBalance` saca las líneas `mo1` del archivo antes de subirlo (por si el juego todavía no recargó el addon), y cada subida manda `X-Balance: on|off`; el sitio (v0.5.1) solo acepta el balance con `on`.

## [0.4.0] - 2026-10-22

### Para todos

- **Tus bandas y mazmorras, solas en la web**: la app lee los registros de combate que escribe WoW y sube solo lo que pasa adentro de bandas y mazmorras. Nada de mundo abierto, JcJ ni chat.
- **El addon siempre al día**: instala y actualiza el addon Rebirth Track en las versiones de WoW que elijas.
- **Guild y vínculos sin esfuerzo**: lo que anota el addon (la lista de la guild, los personajes que pediste vincular y los grupos de banda) llega solo al sitio.
- **Mejoras sin actualizar la app**: qué datos del juego se recolectan lo decide el sitio con una lista firmada, así que sumar información nueva ya no necesita una versión de la app. Siempre ves en el panel qué se releva.
- **Todas las versiones de WoW**: Retail, WoW Forever, Classic Anniversary, Classic y Classic Era; encuentra la carpeta sola.
- **Registros anteriores**: podés importar las bandas que jugaste antes de instalarla.
- **Cómoda y a tu ritmo**: vive en la bandeja, tiene su propio panel con pasos para empezar, elegís cada cuánto sube y la podés pausar cuando quieras.
- **Se actualiza sola** con el instalador; desde la Microsoft Store, se actualiza desde la Store.
- **Al día y más segura**: todos sus componentes actualizados a las últimas versiones.
- **Tu privacidad primero**: no lee ni sube nada hasta que aceptás y vinculás la PC con tu Discord; en la web ves y borrás todo lo que subió.

### Técnico

- Go para Windows (`fyne.io/systray`), panel local en `127.0.0.1:47812` con clave por ejecución y chequeo de `Host`, en ventana WebView2 o el navegador. Instalador NSIS por usuario (se autoactualiza desde GitHub Releases) y MSIX para la Microsoft Store; build en Docker y firma Authenticode enchufable.
- Lectura incremental de `Logs\WoWCombatLog*.txt` con filtro de bandas y mazmorras en la PC (listas de dificultades y mapas desde `/api/uploader/config`); lotes gzip idempotentes por secuencia y reanudación exacta por offset.
- Vinculación tipo device code con token por PC cifrado con DPAPI; estado en `%APPDATA%\RebirthTrack`.
- Relevamientos remotos (`internal/scans`): manifiesto firmado con Ed25519 desde `/api/uploader/scans` con ETag y caché local; rutas relativas validadas (sin `..`, solo `.lua`/`.txt`, sin seguir enlaces), topes de tamaño y cantidad; sube cada archivo cuando cambia su SHA-256. Nunca ejecuta nada de lo que baja.
- Dependencias al día: Go 1.27.3, `godbus/dbus` 5.2.4, imágenes base `golang:1.27-trixie` y `debian:trixie-slim` (OpenJDK 21 para jsign 7.6, el 17 ya no está en trixie).
- CI: build y tests en cada push; con el tag `vX.Y.Z` arma el GitHub Release con las notas de este changelog, lo anuncia en Discord (token OIDC de GitHub contra `/api/internal/releases`) y manda el MSIX a certificación con `msstore`. Un workflow programado anuncia la versión de la Store cuando Microsoft la publica.
