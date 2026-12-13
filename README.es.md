# tdl-forumclone v0.3.5 (experimental)

[English](README.md) | **Español**

[![Licencia: AGPL v3](https://img.shields.io/badge/License-AGPL--3.0-blue.svg)](LICENSE)

**Extensión independiente de [TDL (iyear/tdl)](https://github.com/iyear/tdl)** · [Documentación de TDL](https://docs.iyear.me/tdl/) · [Guía de extensiones](https://docs.iyear.me/tdl/guide/extensions/)

Extensión nativa de [TDL](https://github.com/iyear/tdl) para recrear los temas de un supergrupo tipo foro en otro y reenviar sus archivos utilizando la sesión existente de TDL y MTProto. También crea temas individuales y sube archivos locales directamente a canales y grupos con o sin temas, o crea temas a partir de carpetas. También permite reenviar canales y temas concretos a otros temas, incluso dentro del mismo foro, en orden cronológico o alfabético natural. No requiere Telethon ni bot; la clonación remota no descarga archivos. Código fuente original en Go. Usa tdl/extension v0.20.4 y gotd/td v0.140.0.

**Estado:** experimental. El mantenedor informa de un uso satisfactorio hasta la v0.3.5. La v0.3.5 sincroniza nombres e iconos, ajusta la división a 4.000/2.000 MiB y sustituye los directorios de bloqueo por bloqueos nativos del sistema operativo. Las pruebas locales han pasado en Linux; las pruebas locales para Windows x64 se han compilado de forma cruzada, pero no se han ejecutado en Windows. El entorno de desarrollo original no verificó de forma independiente la compilación completa ni todas las operaciones reales en Telegram. Para compilar se necesita Go 1.25.8 o posterior y acceso a las dependencias.

## Instalar desde GitHub Releases (Windows x64)

Una vez publicada una release pública compatible, puedes instalarla mediante el gestor nativo de extensiones de TDL (sustituye `OWNER` por el propietario del repositorio en GitHub):

```powershell
tdl extension install OWNER/tdl-forumclone
tdl forumclone --help
```

Para actualizar posteriormente una extensión instalada desde GitHub:

```powershell
tdl extension upgrade forumclone
```

Como alternativa, descarga `tdl-forumclone-windows-amd64.exe` desde Releases de este repositorio, renómbralo a `tdl-forumclone.exe` y ejecuta `tdl extension install --force .\tdl-forumclone.exe`. Para instalar desde una release no necesitas Go. Si el repositorio es privado, necesitarás un `GITHUB_TOKEN` adecuado, como indica la [guía de extensiones de TDL](https://docs.iyear.me/tdl/guide/extensions/). Si todavía no hay una release compatible, compila desde el código fuente como se explica a continuación.

## Compilar e instalar (Windows 10/11 x64)

Instala Go 1.25.8 o posterior (https://go.dev/dl/) y TDL (con una sesión ya autenticada). Abre PowerShell en esta carpeta:

```powershell
powershell -ExecutionPolicy Bypass -File .\build-windows.ps1
tdl extension install --force .\tdl-forumclone.exe
tdl extension list
tdl forumclone --help
```

También puedes usar `go mod tidy`, `go test ./...` y `go build -trimpath -o tdl-forumclone.exe .` manualmente. El workflow de GitHub Actions incluido compila para Windows x64 y publica el EXE como artefacto cuando se suba el contenido de esta carpeta a un repositorio propio.

## Uso

Necesitas dos supergrupos existentes con Temas habilitado, presentes en los diálogos de la misma cuenta. Para crear temas necesitas los permisos correspondientes; para reenviar necesitas permiso de envío. Usa los ID numéricos de `tdl chat ls` (también se aceptan los ID con prefijo `-100`). Los números siguientes son ejemplos ficticios.

```powershell
# Vista previa de temas, sin escribir en Telegram.
tdl forumclone --from 1234567890 --to 9876543210 --topics-only
# Vista previa de temas y recuento de archivos (escanea el historial).
tdl forumclone --from 1234567890 --to 9876543210
# Crear solo los temas, incluyendo los vacíos.
tdl forumclone --from 1234567890 --to 9876543210 --topics-only --apply
# Crear temas pendientes y reenviar fotos/documentos (incluye vídeos, audio, etc.).
tdl forumclone --from 1234567890 --to 9876543210 --apply
# Repetir el último comando para copiar solo los mensajes nuevos.
```

Para otra sesión, utiliza `tdl -n mi_sesion forumclone ...` (las opciones globales van antes de la extensión). No ejecutes dos procesos contra el mismo destino simultáneamente.

### Opciones

| Opción | Función |
|---|---|
| `--apply` | Autoriza cambios. Sin ella no crea temas ni envía mensajes. |
| `--topics-only` | Crea temas pendientes y sincroniza nombres y emojis existentes, sin escanear ni reenviar mensajes. |
| `--no-sync-names` | Conserva los nombres de los temas existentes en destino; los nuevos siguen copiando el nombre original. |
| `--no-sync-icons` | Conserva los iconos de los temas existentes en destino; los nuevos siguen copiando el icono original. |
| `--all` | Incluye mensajes ordinarios con texto y otros medios. No incluye mensajes de servicio. |
| `--keep-author` | Mantiene la atribución de reenvío cuando Telegram lo permite. Por defecto solicita `DropAuthor`. |
| `--delay 2s` | Pausa mínima entre escrituras. Predeterminado: 1 segundo. El SDK de TDL aporta sus middleware de flood-wait/reintentos. |
| `--batch 50` | Máximo de mensajes ordinarios por petición (1-100); los álbumes se envían juntos. |
| `--state ruta.json` | Ruta personalizada del estado. Mantén la misma entre ejecuciones. |
| `--retry-pending` | Con `--apply`, reintenta un lote pendiente usando los mismos random_id, solo tras revisar el destino. |
| `--accept-pending` | Con `--apply`, marca como enviado un lote pendiente si verificaste manualmente todos sus mensajes. |

**Elige `--all` y `--keep-author` desde la primera ejecución con `--apply`, incluso si empiezas por `--topics-only`.** Estas opciones forman parte del estado para que una reanudación no omita mensajes accidentalmente. Por ejemplo, para copiar texto y mantener la atribución: `tdl forumclone --from 1234567890 --to 9876543210 --all --keep-author --apply`.

### Sincronización incremental de nombres e iconos (v0.3.5)

La clonación completa compara en cada ejecución los nombres y los ID de emojis personalizados de los temas ya vinculados, incluso si no hay mensajes nuevos. Solo modifica los campos distintos mediante el ID de destino existente; puede cambiar el nombre y el emoji en una sola petición. Si el origen no tiene emoji personalizado, recupera el icono predeterminado. El origen prevalece sobre los cambios manuales en destino salvo que se desactive la sincronización. Los JSON de estado existentes siguen siendo compatibles y editar un tema no provoca reenvíos duplicados.

```powershell
# Previsualizar cambios de nombres, iconos y temas pendientes, sin escanear mensajes.
tdl forumclone --from 1234567890 --to 9876543210 --topics-only
# Crear temas pendientes y sincronizar nombres e iconos sin reenviar mensajes.
tdl forumclone --from 1234567890 --to 9876543210 --topics-only --apply
# Clonación incremental normal, incluyendo nombres e iconos.
tdl forumclone --from 1234567890 --to 9876543210 --apply
# Mantener los nombres e iconos actuales de destino (opciones independientes).
tdl forumclone --from 1234567890 --to 9876543210 --no-sync-names --no-sync-icons --apply
```

Mantén las opciones originales `--all`, `--keep-author` y `--state`, si las utilizaste. General (ID 1) puede renombrarse si aparece en ambos listados, pero no se edita su icono. La API [editForumTopic](https://core.telegram.org/method/messages.editForumTopic) no permite modificar el color predeterminado: se avisa de las diferencias sin detener la clonación. No se sincroniza la foto de perfil del grupo. La edición requiere permisos y algunos emojis requieren Premium. Si falla una edición, se detiene con un error explícito (excepto `TOPIC_NOT_MODIFIED`, que es inocuo); puedes repetir con `--no-sync-names` o `--no-sync-icons` para omitir el cambio correspondiente. Esta función se aplica a la clonación completa, no a los subcomandos `forward` o `upload`.

### Recuperación automática de bloqueos (v0.3.5)

Todos los modos de escritura utilizan bloqueos exclusivos nativos del sistema operativo, compartidos por cuenta y destino, además de un bloqueo específico del estado JSON para reenvíos. El sistema operativo libera el bloqueo al cerrar el proceso, incluso si se interrumpe. El archivo regular `.lock` permanece intencionadamente en disco: su existencia no significa que haya una transferencia activa. **No borres estos archivos**, especialmente mientras haya un proceso en ejecución. Si otro proceso posee el bloqueo, la extensión devuelve un error. La recuperación de bloqueos no resuelve lotes pendientes ni añade reanudación a las subidas locales.

Las versiones anteriores usaban directorios `.lock` sin información sobre su propietario. Si queda un directorio antiguo, cierra todos los procesos antiguos de TDL/ForumClone y elimina únicamente ese directorio una vez. No ejecutes distintas versiones simultáneamente. No borres los JSON de progreso para solucionar un bloqueo. Bloqueos nativos en Windows (LockFileEx), Linux, macOS y los BSD compatibles (flock); utiliza un sistema de archivos local.

## Nuevos modos: creación y subida (v0.2.0)

Los comandos anteriores de clonación siguen funcionando y conservan sus estados. `create` y las opciones de temas requieren un supergrupo tipo foro. `upload` sin opciones de tema también admite canales, grupos convencionales y supergrupos sin temas. En un foro utiliza General (ID 1) si está disponible y abierto. Como en la clonación, sin `--apply` se muestra una vista previa sin escribir en Telegram. Los títulos se buscan por coincidencia exacta y distinguen mayúsculas/minúsculas. Se reutiliza un tema existente de nombre único; si hay varios, la operación se detiene antes de crear o enviar.

```powershell
# Crear un tema individual y mostrar su ID; si ya existe, mostrar el ID existente.
tdl forumclone create -c 9876543210 --title "Documentales" --apply
# Crear otro tema aunque ya exista uno con el mismo título.
tdl forumclone create -c 9876543210 --title "Documentales" --new --apply
# Crear o reutilizar un tema, y subir un archivo.
tdl forumclone upload -c 9876543210 --title "Documentales" -p "D:\Videos\documental.mp4" --apply
# Subir todo el contenido de una carpeta (incluye subcarpetas).
tdl forumclone upload -c 9876543210 --title "Documentales" -p "D:\Videos" --apply
# Elegir un tema inequívocamente por su ID; 1 es General.
tdl forumclone upload -c 9876543210 --topic 150 -p "D:\Videos" --apply
# Un tema por cada subcarpeta inmediata, incluso si está vacía.
tdl forumclone upload -c 9876543210 -p "D:\Coleccion" --folders-as-topics
# Revisar la vista previa y ejecutar.
tdl forumclone upload -c 9876543210 -p "D:\Coleccion" --folders-as-topics --apply
# Varias rutas y subida paralela con ocho hilos por archivo, dos archivos simultáneos.
tdl -n mi_sesion forumclone upload -c 9876543210 --title "Videos" -p "D:\Videos" -p "E:\Otros" -t 8 -l 2 --apply
```

### Subida directa a canales y grupos (v0.3.3)

Omite `--title`, `--topic` y `--folders-as-topics` para subir directamente a un canal, grupo convencional o supergrupo. Utiliza el ID numérico positivo de `tdl chat ls` (también se admite el prefijo `-100` de canal). El destino debe aparecer en los diálogos de la cuenta y debes tener permisos de publicación. En un foro se selecciona General. Las opciones de temas siguen requiriendo un foro; en grupos sin temas o canales no se crea ninguno. No se admiten chats privados con usuarios.

```powershell
# Premium: divide automáticamente a 4.000 MiB si es necesario.
tdl forumclone upload -c 9876543210 -p "D:\Archivos" --apply
# Sin Premium: divide a 2.000 MiB.
tdl forumclone upload -c 9876543210 -p "D:\Archivos" --split-size 2 --apply
# Vista previa sin enviar.
tdl forumclone upload -c 9876543210 -p "D:\Archivos" --split-size 2
```

Se conservan todos los parámetros de subida, clasificación multimedia, orden, división, descripciones e hilos. No se crea un tema ni se añade un ID de respuesta en los destinos sin temas. La clonación y el reenvío remoto mantienen sus restricciones anteriores.

### Carpetas como temas

En modo carpetas, cada subcarpeta inmediata determina un tema; los archivos de niveles más profundos se incluyen en ese mismo tema (Telegram no tiene subtemas anidados). Los archivos directamente dentro de la carpeta raíz van a un tema con el nombre de la raíz, que puedes cambiar con `--root-topic "Archivos sueltos"`. Si ese nombre coincide con una subcarpeta, la operación se detiene para evitar una mezcla accidental. Se crean también las subcarpetas vacías como temas vacíos. `--no-recursive` limita la búsqueda a un nivel dentro de cada tema.

### Opciones nuevas

| Opción | Función |
|---|---|
| `--title` | Título exacto del tema. Obligatorio para `create`; en `upload` es opcional, como alternativa a `--topic` o `--folders-as-topics`; omite las tres para subida directa. |
| `--new` | Solo `create`: crear un nuevo tema aunque exista uno de igual nombre. |
| `-p`, `--path` | Ruta local. Repetir para varias rutas; en modo carpetas solo una raíz. |
| `--topic ID` | Subir a un tema existente por ID, sin búsqueda por título. |
| `--folders-as-topics` | Crear/reutilizar un tema por subcarpeta inmediata. |
| `--root-topic` | Título para los archivos sueltos en la raíz. |
| `--no-recursive` | No recorrer subdirectorios dentro de cada tema. |
| `-t`, `--threads` | Hilos de transferencia por archivo (1–32, predeterminado 4). |
| `-l`, `--limit` | Archivos simultáneos (1–8, predeterminado 1 para conservar el orden). |
| `--split-size 2` / `--split-size 4` | Tamaño máximo del archivo o parte: 4.000 MiB (4, predeterminado) o 2.000 MiB (2, sin Premium). Los archivos que no superen el límite se mantienen intactos. |
| `--caption` | Texto plano común para todos los archivos. Predeterminado: vacío. |
| `--photo` | Enviar JPEG/PNG como fotos (Telegram puede recomprimirlas). Por defecto se envían archivos. |
| `--video` | Modo estricto: valida todos los vídeos antes de crear temas o subirlos. Usa FFprobe si está disponible; si no, el analizador MP4 integrado. |
| `--document` | Fuerza el envío como documento genérico. Incompatible con `--video`, `--photo` y `--ffprobe`. |
| `--ffprobe` | Usa FFprobe para los posibles vídeos; requiere `ffprobe` en PATH. Sin `--video`, los fallos de análisis se envían como documentos. |
| `--notify` | Activar notificaciones; por defecto se envían en silencio. |
| `--no-progress` | Ocultar las líneas de progreso. |
| `--delay 2s` | Pausa entre creaciones y lotes de subida (predeterminado 1 segundo). |
| `--apply` | Autoriza cambios. |

### Modos de vídeo y documento (v0.3.2)

```powershell
# Subir vídeos en modo estricto, con metadatos de FFprobe y sin recodificar.
tdl forumclone upload -c 9876543210 --title "Videos" -p "D:\Videos" --video --ffprobe -l 1 -t 8 --apply
# Carpeta mixta: vídeos reconocidos como vídeos, resto como documentos.
tdl forumclone upload -c 9876543210 --topic 150 -p "D:\Coleccion" --ffprobe --apply
# Forzar todos los archivos como documentos.
tdl forumclone upload -c 9876543210 --topic 150 -p "D:\Videos" --document --apply
```

Comprueba la instalación con `ffprobe -version`. FFprobe no se incluye en el ejecutable y solo es obligatorio si se indica `--ffprobe`. Con `--video` todos los archivos seleccionados deben tener metadatos válidos de vídeo, con duración y dimensiones positivas. No se consideran vídeos las carátulas. Si hay archivos que no son vídeos, la validación falla antes de crear temas o iniciar subidas. Omite `--apply` para simular (en modo estricto también se analizan los archivos). Para carpetas mixtas utiliza `--ffprobe`, opcionalmente junto con `--photo` para JPEG/PNG. Se seleccionan posibles vídeos por MIME detectado o extensiones habituales; si el análisis falla en modo mixto, se muestra un aviso y se fuerza el envío como documento. El tiempo máximo de análisis es de 60 segundos por archivo.

Se envían los atributos MTProto de vídeo con la duración, resolución y MIME reales; se solicita el tratamiento como vídeo en lugar de GIF para los vídeos sin audio. `--document` activa `force_file` y omite los atributos de vídeo. Con FFprobe, un MP4 solo se marca como apto para streaming si el átomo `moov` precede a los datos multimedia, una comprobación conservadora que no garantiza la reproducción. Sin los nuevos parámetros se mantiene el comportamiento MP4 anterior. No se recodifica, remultiplexa ni modifica ningún archivo local. Telegram decide la clasificación definitiva y puede generar versiones adicionales en el servidor; la reproducción depende del contenedor y los códecs. MP4 con H.264/AAC y faststart es la opción más compatible. MKV, WebM y otros formatos no tienen garantizada la reproducción integrada. Estos parámetros afectan únicamente al modo local `upload`, no a `tdl up` ni al reenvío en el servidor.

### División binaria automática (v0.3.3)

```powershell
# Premium: dividir automáticamente archivos de más de 4.194.304.000 bytes (predeterminado).
tdl forumclone upload -c 9876543210 --title "Archivo" -p "D:\Archivos" --apply
# Sin Premium: dividir archivos de más de 2.097.152.000 bytes.
tdl forumclone upload -c 9876543210 --title "Archivo" -p "D:\Archivos" --split-size 2 --apply
# Vista previa del número de partes, sin subir archivos ni crear temas.
tdl forumclone upload -c 9876543210 --title "Archivo" -p "D:\Archivos" --split-size 2
```

Solo se admiten los valores `2` y `4`: 2 significa 2.000 MiB (2.097.152.000 bytes) y 4 significa 4.000 MiB (4.194.304.000 bytes). Corresponden a 4.000 u 8.000 bloques de 512 KiB, respectivamente, según la configuración estándar de Telegram. Indica `2` expresamente si la cuenta no tiene Premium: la extensión no detecta ni cambia automáticamente el límite según la suscripción. Telegram sigue aplicando las restricciones de la cuenta. Con `--split-size 4`, un archivo `pelicula.mp4` de 9.500.000.000 bytes se envía como `pelicula.mp4.001` y `pelicula.mp4.002` (4.194.304.000 bytes cada una) y `pelicula.mp4.003` (1.111.392.000 bytes). Un archivo que mida exactamente el límite se envía sin dividir, con su nombre original; no se generan partes finales vacías. Funciona con cualquier tipo de archivo, incluyendo comprimidos, ISO y documentos.

Cada parte es un rango de bytes consecutivos que se lee directamente del original y se envía a través del uploader habitual. No se recodifica, comprime, modifica el original ni se generan archivos temporales. Las partes se envían como documentos genéricos (`application/octet-stream`, `force_file`), no como vídeos o fotos independientes, incluso con `--video`, `--photo` o `--ffprobe`. El modo estricto `--video` sigue validando el vídeo original antes de iniciar las subidas; para carpetas mixtas utiliza el modo predeterminado o `--ffprobe`. Los archivos sin dividir conservan su tratamiento multimedia habitual. Los parámetros de descripción, notificaciones e hilos se aplican a cada parte.

El valor predeterminado `-l 1` conserva el orden lexicográfico existente de las rutas. Incluso con `-l` mayor que 1, cada archivo dividido actúa como barrera: terminan primero las subidas anteriores, se envían y confirman todas las partes consecutivamente y no se inician los archivos posteriores hasta terminar. Se aplica `--delay` entre partes y lotes. Los archivos ordinarios de un lote concurrente pueden seguir finalizando fuera de orden. La vista previa muestra el número de originales y de subidas resultantes. Solo afecta a `upload` local, incluida la subida directa a canales/grupos y `--folders-as-topics`; el reenvío no cambia.

Para recuperar el original, descarga todas las partes en una carpeta y concaténalas en orden numérico. Por ejemplo, desde el **Símbolo del sistema (CMD)**, no PowerShell:

```cmd
copy /b "pelicula.mp4.001"+"pelicula.mp4.002"+"pelicula.mp4.003" "pelicula.mp4"
```

También puedes usar la función Combinar archivos de 7-Zip (selecciona `.001`). Se conservan todos los bytes del original; puedes comparar SHA-256. Si una parte falla o se cancela, se detiene ese archivo y los lotes posteriores. Las partes confirmadas permanecen en Telegram. La subida local sigue sin tener estado persistente: repetir un archivo dividido interrumpido empieza de nuevo en `.001` y puede duplicar partes ya publicadas. No hay archivos temporales que limpiar.

### Implementación y limitaciones de subida local

Se usa el cliente del SDK de TDL, su pool de conexiones y el uploader de gotd con bloques de 512 KiB, sin iniciar un segundo proceso TDL ni otra sesión. Detecta el MIME y, cuando se puede leer el contenedor MP4, adjunta resolución/duración y marca el vídeo como reproducible en streaming. No convierte los archivos. No reproduce todas las funciones de `tdl up`: no hay expresiones de captions, miniaturas personalizadas, álbumes de archivos locales ni borrado tras subir. Los archivos que superen el límite se dividen automáticamente como se explica arriba; las restricciones de tamaño, permisos y Premium las sigue aplicando Telegram.

**La subida local no tiene todavía un registro persistente de archivos enviados.** Si repites `upload`, reutiliza los temas, pero volverá a subir los archivos. Si falla o se cancela, comprueba los mensajes ya enviados antes de repetir con los archivos restantes. Los registros de clonación anteriores no cambian. Las subidas se detienen tras el primer lote con errores; las que ya estuvieran en curso pueden haber terminado. No se eliminan archivos locales ni temas. El recorrido rechaza archivos vacíos, enlaces simbólicos y rutas inválidas. No ejecutes simultáneamente otra instancia de clonación/subida contra el mismo grupo. El sistema operativo libera los bloqueos al cerrar el proceso; consulta Recuperación automática de bloqueos para los directorios antiguos.

Para probar, crea un grupo privado de prueba, un tema vacío y dos subcarpetas con archivos pequeños. Revisa la vista previa, ejecuta con `--apply`, verifica los temas e ID, y comprueba el contenido recibido. Prueba después `--topic`, `--photo` y un vídeo MP4. No pruebes inicialmente con toda una colección.

## Reenvío de canales y temas a temas

El subcomando `forward` migra un canal convencional, supergrupo sin temas o un tema concreto de un foro a un tema de un supergrupo de destino con Temas habilitado. Ambos deben aparecer en los diálogos de la cuenta autenticada. Para un foro de origen debes indicar `--from-topic ID` (1 = General); para migrar todos sus temas utiliza el modo de clonación anterior. Se aceptan los ID numéricos de chat de `tdl chat ls`, incluido el prefijo `-100`. Los ID de tema son ID de mensaje positivos. Origen y destino pueden ser el mismo foro si los ID de tema son diferentes.

```powershell
# Vista previa y listado de archivos, sin crear ni reenviar nada.
tdl forumclone forward --from 1234567890 --to 9876543210 --title "Mi canal" --list
# Crear o reutilizar el tema y reenviar los archivos.
tdl forumclone forward --from 1234567890 --to 9876543210 --title "Mi canal" --apply
# Usar automáticamente el nombre del canal de origen.
tdl forumclone forward --from 1234567890 --to 9876543210 --auto-title --apply
# Migrar varios canales a temas separados, uno detrás de otro.
tdl forumclone forward --from 111111111 --from 222222222 --to 9876543210 --auto-title --apply
# Reenviar a un tema existente por ID (1 = General).
tdl forumclone forward --from 1234567890 --to 9876543210 --topic 150 --apply
# Seleccionar MP4 y MKV de al menos 100 MiB, listarlos y reenviarlos.
tdl forumclone forward --from 1234567890 --to 9876543210 --title "Videos" --filter "mp4,mkv" --min-size 104857600 --list --apply
# Incluir texto y conservar la atribución original; mantener estas opciones al reanudar.
tdl forumclone forward --from 1234567890 --to 9876543210 --title "Archivo" --all --keep-author --apply
# Reenviar archivos que empiezan por "fiesta", sin distinguir mayúsculas.
tdl forumclone forward --from 1234567890 --to 9876543210 --title "Fiestas" --match "fiesta*" --apply
# Simular varios patrones, excluyendo previews y tráilers.
tdl forumclone forward --from 1234567890 --to 9876543210 --title "Selección" --match "fiesta*.mp4" --match "viaje*.mkv" --exclude "*preview*" --exclude "*trailer*" --list-all
# Inventariar todo el historial aunque ya haya archivos reenviados.
tdl forumclone forward --from 1234567890 --to 9876543210 --title "Mi canal" --list-all
# Vista previa de los archivos del tema 42 en orden natural de nombre.
tdl forumclone forward --from 1234567890 --from-topic 42 --to 9876543210 --title "Fiestas" --match "fiesta*" --sort name --list-all
# Crear/reutilizar el tema y reenviar los archivos en ese orden.
tdl forumclone forward --from 1234567890 --from-topic 42 --to 9876543210 --title "Fiestas" --match "fiesta*" --sort name --apply
# Reenviar entre temas distintos del mismo grupo.
tdl forumclone forward --from 1234567890 --from-topic 42 --to 1234567890 --topic 150 --sort date --apply
# Usar el nombre del tema original en otro foro.
tdl forumclone forward --from 1234567890 --from-topic 42 --to 9876543210 --auto-title --apply
```

### Opciones de reenvío

| Opción | Función |
|---|---|
| `--from ID` | Canal o supergrupo de origen; repetible con orígenes sin temas. |
| `--from-topic ID` | Seleccionar un tema del foro de origen (1 = General). Solo admite un origen. |
| `--sort date`, `--sort name` | Orden de publicación original (predeterminado) u orden alfabético natural por nombre. |
| `--to ID` | Grupo de destino con temas habilitados. |
| `--title TITULO` | Crear o reutilizar un tema cuyo nombre coincida exactamente (distingue mayúsculas). |
| `--auto-title` | Usar el nombre de cada canal o del tema seleccionado; obligatorio con varios orígenes. Rechaza nombres de origen duplicados. |
| `--topic ID` | Elegir un tema existente por ID, en lugar del nombre. |
| `--new` | Crear un tema separado la primera vez, aunque ya exista uno con el mismo título; al repetir se reanuda el mismo tema. |
| `--list` | Mostrar ID de mensaje, tamaño en bytes, tipo y nombre antes del envío. También puede combinarse con `--apply`. Empieza después del punto de control guardado. |
| `--list-all` | Inventariar todo el historial coincidente, ignorando el punto de control; no admite `--apply`. |
| `--filter EXT,EXT` | Extensiones de archivo separadas por comas, sin distinguir mayúsculas (punto inicial opcional). |
| `--match PATRON` | Incluir nombres que coincidan con al menos un patrón (repetible, sin distinguir mayúsculas). |
| `--exclude PATRON` | Excluir nombres que coincidan con cualquier patrón (repetible, sin distinguir mayúsculas; prevalece sobre la inclusión). |
| `--min-size BYTES`, `--max-size BYTES` | Límites inclusivos en bytes; cero desactiva el límite correspondiente. Los tamaños desconocidos se excluyen si hay un límite activo. |
| `--all` | Incluir texto y otros mensajes ordinarios; incompatible con filtros de archivos. |
| `--keep-author` | Conservar la atribución del reenvío; por defecto se elimina. |
| `--batch N` | Mensajes ordinarios por petición en modo date (1–100, predeterminado 50). En modo name se envían individualmente; ningún modo divide álbumes por este límite. |
| `--delay 2s` | Pausa entre escrituras (predeterminado 1 s). |
| `--state FILE` | JSON de progreso personalizado, solo con un origen. |
| `--retry-pending`, `--accept-pending` | Resolver un lote ambiguo tras verificarlo manualmente; solo un origen, requiere `--apply`. |
| `--apply` | Ejecutar la creación y el reenvío. Sin él no se escribe en Telegram. |

Escoge exactamente una de `--title`, `--auto-title` o `--topic`. Con varios orígenes se procesan uno por uno, cada uno con su propio estado. Usa nombres diferentes o `--new` si no quieres reutilizar temas existentes. Se detiene si los temas de origen y destino coinciden, un título es ambiguo, falta un tema mapeado, está cerrado o el origen prohíbe reenviar. Dentro del mismo grupo, exige `--from-topic` y un tema de destino diferente. No se admite `--from-topic` con varios orígenes. Si falla un canal, los anteriores pueden haber terminado ya.

Se seleccionan fotos y documentos de Telegram (vídeos, audio, comprimidos, etc.), sin descargar los archivos. Las fotos reciben un nombre sintético `.jpg` y tamaño desconocido (`-1`); los documentos sin nombre reciben un nombre sintético sin extensión. Los filtros por extensión no deducen el nombre a partir del MIME. Los filtros seleccionan mensajes individualmente, así que un álbum parcialmente coincidente puede quedar reducido a sus elementos seleccionados. Los álbumes seleccionados completos se reenvían juntos, manteniendo el orden interno ascendente de ID de mensaje, incluso al ordenar por nombre. El reenvío nativo conserva los pies de foto. Con `--all`, Telegram puede rechazar ciertos tipos de mensaje. No se evaden restricciones de contenido protegido. El escaneo conserva metadatos en memoria, no los archivos.

### Comodines en nombres de archivo (v0.3.1)

Los patrones se aplican al nombre completo mostrado en el inventario, no a las descripciones ni a rutas. `*` coincide con cero o más caracteres, `?` con uno y `[0-9]` con un rango de caracteres. Usa `fiesta*` para un prefijo, `*fiesta*` para una subcadena, `*.mp4` para un sufijo y `fiesta*.mp4` para combinar ambos. Entrecomilla los patrones en PowerShell/CMD. Para indicar varios, repite el parámetro: las comas son caracteres literales, no separadores. Basta con cumplir uno de los patrones de inclusión; las exclusiones prevalecen y también deben cumplirse los filtros de extensión y tamaño. Si no se indica `--match`, todos los nombres son candidatos antes de aplicar exclusiones y otros filtros. La barra inversa escapa el siguiente carácter del patrón. Los patrones se validan antes de conectar con Telegram. Los nombres sintéticos de fotos y documentos son los mismos que muestra el inventario.

Los registros de reenvío de v0.3.0 son compatibles si no se añaden comodines. El orden, los patrones duplicados y las diferencias de mayúsculas no cambian el ámbito del registro; cambiar el conjunto de patrones sí lo hace. Si existe un registro, se rechazan los patrones diferentes para no omitir archivos ni producir duplicados al reanudar. Para otra selección, utiliza un tema de destino diferente (y un estado nuevo si es necesario); no reutilices un registro anterior ni lo borres para reanudar.

### Orden de publicación

`--sort date` (predeterminado) usa los ID de mensaje ascendentes, es decir, el orden original de publicación. `--sort name` ordena por nombre de archivo sin distinguir mayúsculas y compara las secuencias de dígitos ASCII por su valor numérico: `fiesta2.mp4` antes de `fiesta10.mp4`. Se ignoran los ceros iniciales al comparar números; los empates se resuelven por ID ascendente. No es una ordenación lingüística específica de un idioma. Los mensajes de texto sin nombre van después de los archivos. Los álbumes se mantienen juntos, se sitúan según su menor nombre natural seleccionado y mantienen su orden interno original. Un álbum con nombres dispares puede ser una excepción al orden alfabético estricto de archivos individuales.

El modo name envía cada mensaje ordinario en una petición independiente confirmada, o un álbum seleccionado en una única petición. Así se evita que una reordenación de ID del servidor altere el orden de publicación, aunque puede ser más lento, especialmente con la pausa `--delay` predeterminada de un segundo. `--list` y `--list-all` muestran el orden de envío previsto. Las ejecuciones incrementales añaden archivos nuevos ordenados, sin poder insertarlos entre mensajes ya publicados. Al iniciar una pasada por nombre se fija un límite superior de ID; los mensajes posteriores se reservan para la siguiente ejecución. Reanuda con `--sort name` hasta finalizar esa pasada. Evita editar o borrar archivos o publicar álbumes concurrentemente mientras realizas una copia que requiera consistencia.

### Progreso y recuperación del reenvío

Repite **exactamente** el mismo origen, `--from-topic` (si procede), destino, selector de tema, `--new`, `--all`, `--keep-author` y filtros al reanudar. Mantén `--sort` durante una pasada por nombre o un lote pendiente. Puedes cambiar el orden de los siguientes mensajes nuevos una vez finalizada. Por defecto se usa `forward-<cuenta>-<origen>-<destino>-<hash-selector>.json` en los datos de la extensión. Si se indica un tema de origen, su ID forma parte del ámbito y del hash del selector; los registros de canales anteriores siguen siendo compatibles. Se recuerda el ID real del tema de destino, incluso si cambia de nombre. No cambies de `--title` a `--topic`, no alternes `--new` ni borres el JSON al reanudar: un selector o estado personalizado nuevo puede iniciar otra migración y duplicar mensajes. Cambiar filtros o atribución con el mismo estado se rechaza. Si quieres realizar deliberadamente otra migración, usa otro destino y estado.

El JSON contiene `target_topic`, `last_message`, `seed`, `creating_topic` y `pending_batch`. Antes de enviar se guarda el lote pendiente. En modo date el punto de control avanza al confirmar Telegram todos sus ID. En modo name, `name_window` guarda el límite superior de ID y `name_done` registra los ID confirmados individualmente para no omitir mensajes más antiguos al enviar primero ID altos; al terminar la pasada se limpian estos campos y avanza `last_message`. No edites estos campos para reanudar. Si la respuesta fue ambigua, comprueba el destino. Si llegaron todos, repite el comando original de un solo origen con `--accept-pending --apply`; si no llegó ninguno, con `--retry-pending --apply`. Un lote parcialmente entregado requiere reconciliación manual: no se presupone deduplicación indefinida.

Si `creating_topic` es `true`, haz copia del JSON y comprueba el destino. Si se creó el tema, introduce su ID confirmado en `target_topic` y cambia `creating_topic` a `false`; si confirmas que no se creó, cambia solo `creating_topic` a `false` y repite. No cambies `seed`. Consulta Recuperación automática de bloqueos para los directorios `.lock` antiguos; no elimines los archivos regulares de bloqueo. No ejecutes clone/upload/forward simultáneamente contra el mismo grupo. La primera ejecución puede crear un tema vacío si no hay archivos coincidentes. Las siguientes añaden solo ID nuevos (ordenados dentro de cada ejecución); no sincronizan ediciones ni borrados. En canales grandes el escaneo inicial puede tardar.

## Estado y recuperación

La extensión imprime la ruta del JSON de progreso. Por defecto, lo guarda en el directorio de datos de la extensión y lo identifica por cuenta y los ID de origen/destino. No contiene archivos ni claves de sesión. El mapa `topics` asocia el ID de cada tema original con su ID nuevo. No se reutilizan temas de igual nombre automáticamente: pueden ser temas diferentes. General se mapea al ID 1. Si se borró un tema mapeado, la extensión se detiene; no crea un reemplazo que pueda omitir archivos anteriores.

La marca `last_message` avanza únicamente después de recibir confirmación de los identificadores de todo el lote. Se guarda un lote pendiente **antes** de enviarlo. Si hubo una interrupción o respuesta ambigua, no se reenvía automáticamente para evitar duplicados. Comprueba los ID originales del lote en `pending_batch.ids` y el tema de destino. Si se enviaron todos, usa `--accept-pending --apply`; si no se enviaron, `--retry-pending --apply`. Si se enviaron algunos, verifica y resuelve manualmente antes de continuar; Telegram no garantiza deduplicación indefinida. No borres el estado para reanudar.

Si `creating_topic` no es cero, hubo un fallo o interrupción durante la creación. Cierra la extensión, haz copia del JSON y comprueba el destino. Si el tema ya se creó, añade al mapa `topics` la pareja ID origen:ID destino y cambia `creating_topic` a 0. Si confirmaste que no se creó, cambia solo `creating_topic` a 0 y vuelve a ejecutar. Si se perdió la respuesta, no adivines el ID. Consulta Recuperación automática de bloqueos para los directorios `.lock` antiguos.

## Diseño y límites

- Enumera temas con paginación, crea en orden de ID original e intenta conservar nombre, color y emoji personalizado (Telegram puede exigir Premium para ciertos iconos). En las ejecuciones incrementales sincroniza los nombres y emojis personalizados existentes por defecto; no puede editar el color predeterminado. Si Telegram rechaza un emoji, se detiene en vez de cambiarlo silenciosamente.
- General puede sincronizar su nombre de tema, pero conserva su icono y demás configuración. No replica fijados, orden visual por actividad, permisos, miembros, estados cerrados/ocultos ni ajustes del grupo. No copia mensajes de servicio ni mantiene respuestas enlazadas al mensaje original, reacciones, fechas de envío originales, ediciones ni borrados posteriores.
- Lee el historial global en páginas, clasifica los mensajes por cabecera de tema, conserva ID ascendente y agrupa álbumes. Si detecta un tema desconocido o un álbum intercalado, se detiene antes de enviar en vez de adivinar. La vista previa muestra el recuento total y temas, pero no garantiza que el servidor acepte cada reenvío. Usa un origen estable durante la migración inicial; una publicación de álbum concurrente podría quedar dividida entre ejecuciones. Usa grupos pequeños para probar General, varios temas, mensajes con respuesta y un álbum que atraviese el límite de página.
- El modo archivos incluye fotos y documentos de Telegram (vídeo, voz, audio, archivos normales, etc.). No incluye vistas previas de enlaces ni todos los tipos de contenido especial. Usa `--all` para intentar reenviar otros mensajes ordinarios. No hay conversión ni fallback de descarga/subida. Si hay contenido protegido, el programa se detiene; no intenta evadir las restricciones.
- El historial puede tardar en escanearse; se mantienen en memoria ID de mensajes seleccionados y un conjunto de ID vistos, no archivos. No es un replicador en tiempo real; ejecuciones posteriores solo añaden mensajes nuevos según el ID de origen.
- No ejecutar de manera simultánea con otro cliente que use la misma sesión de TDL; Telegram puede invalidar sesiones duplicadas. El código no solicita ni imprime credenciales.

## Prueba funcional recomendada

1. Crea dos grupos privados de prueba con Temas habilitado.
2. En origen crea dos temas (uno vacío) y añade una foto en General, un documento con descripción y un álbum en otro tema.
3. Ejecuta vista previa, comprueba los nombres/ID y ejecuta `--apply`.
4. Comprueba destinos, archivos y álbumes. Repite el comando y comprueba que no hay duplicados.
5. Añade otro documento y repite. Confirma que solo se añade ese documento.

Referencias de API: https://docs.iyear.me/tdl/guide/extensions/ ; https://github.com/iyear/tdl-extension-template ; https://core.telegram.org/api/forum ; https://core.telegram.org/method/messages.forwardMessages ; https://github.com/gotd/td/tree/v0.140.0/tg .

## Créditos y licencia

ForumClone es una extensión independiente desarrollada por la comunidad; no es un producto oficial ni una bifurcación de TDL. Gracias a [iyear](https://github.com/iyear) y a los [colaboradores de TDL](https://github.com/iyear/tdl) por el programa y su SDK de extensiones, y a los [colaboradores de gotd](https://github.com/gotd/td) por la biblioteca MTProto.

ForumClone se distribuye bajo la [GNU Affero General Public License, versión 3 (AGPL-3.0)](LICENSE), en consonancia con la licencia del SDK de TDL. Los componentes de terceros conservan sus propias licencias y avisos de copyright. Al redistribuir binarios, proporciona el código fuente correspondiente a esa compilación, incluidos los fuentes de dependencias aplicables, scripts de compilación y avisos de licencia, conforme a sus licencias. El software se proporciona sin garantía.
