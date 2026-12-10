# tdl-forumclone v0.3.1 (experimental)

[English](README.md) | **Español**

Extensión nativa de TDL para recrear los temas de un supergrupo tipo foro en otro y reenviar sus archivos utilizando la sesión existente de TDL y MTProto. También crea temas individuales y sube archivos locales, creando temas a partir de carpetas. No requiere Telethon ni bot; la clonación remota no descarga archivos. Código fuente original en Go. Usa tdl/extension v0.20.4 y gotd/td v0.140.0.

**Estado:** experimental. La compilación y el funcionamiento inicial de v0.2.0 fueron confirmados por el mantenedor. En v0.3.1 se han superado las 26 pruebas de lógica sin dependencias externas (19 anteriores y 7 nuevas) con Go 1.23.2. La compilación completa y el funcionamiento real de v0.3.1 con Telegram siguen pendientes de verificar. Para compilar se necesita Go 1.25.8 o posterior y acceso a las dependencias. Prueba primero con grupos pequeños y contenido que tengas permiso para copiar.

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
| `--topics-only` | Omite el escaneo y el reenvío. |
| `--all` | Incluye mensajes ordinarios con texto y otros medios. No incluye mensajes de servicio. |
| `--keep-author` | Mantiene la atribución de reenvío cuando Telegram lo permite. Por defecto solicita `DropAuthor`. |
| `--delay 2s` | Pausa mínima entre escrituras. Predeterminado: 1 segundo. El SDK de TDL aporta sus middleware de flood-wait/reintentos. |
| `--batch 50` | Máximo de mensajes ordinarios por petición (1-100); los álbumes se envían juntos. |
| `--state ruta.json` | Ruta personalizada del estado. Mantén la misma entre ejecuciones. |
| `--retry-pending` | Con `--apply`, reintenta un lote pendiente usando los mismos random_id, solo tras revisar el destino. |
| `--accept-pending` | Con `--apply`, marca como enviado un lote pendiente si verificaste manualmente todos sus mensajes. |

**Elige `--all` y `--keep-author` desde la primera ejecución con `--apply`, incluso si empiezas por `--topics-only`.** Estas opciones forman parte del estado para que una reanudación no omita mensajes accidentalmente. Por ejemplo, para copiar texto y mantener la atribución: `tdl forumclone --from 1234567890 --to 9876543210 --all --keep-author --apply`.

## Nuevos modos: creación y subida (v0.2.0)

Los comandos anteriores de clonación siguen funcionando y conservan sus estados. Para los nuevos modos solo necesitas **un** grupo de destino con Temas habilitado. Como en la clonación, sin `--apply` se muestra una vista previa sin escribir en Telegram. Los títulos se buscan por coincidencia exacta y distinguen mayúsculas/minúsculas. Se reutiliza un tema existente de nombre único; si hay varios, la operación se detiene antes de crear o enviar.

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

En modo carpetas, cada subcarpeta inmediata determina un tema; los archivos de niveles más profundos se incluyen en ese mismo tema (Telegram no tiene subtemas anidados). Los archivos directamente dentro de la carpeta raíz van a un tema con el nombre de la raíz, que puedes cambiar con `--root-topic "Archivos sueltos"`. Si ese nombre coincide con una subcarpeta, la operación se detiene para evitar una mezcla accidental. Se crean también las subcarpetas vacías como temas vacíos. `--no-recursive` limita la búsqueda a un nivel dentro de cada tema.

### Opciones nuevas

| Opción | Función |
|---|---|
| `--title` | Título exacto del tema. Obligatorio para `create`; en `upload` se usa como alternativa a `--topic` o `--folders-as-topics`. |
| `--new` | Solo `create`: crear un nuevo tema aunque exista uno de igual nombre. |
| `-p`, `--path` | Ruta local. Repetir para varias rutas; en modo carpetas solo una raíz. |
| `--topic ID` | Subir a un tema existente por ID, sin búsqueda por título. |
| `--folders-as-topics` | Crear/reutilizar un tema por subcarpeta inmediata. |
| `--root-topic` | Título para los archivos sueltos en la raíz. |
| `--no-recursive` | No recorrer subdirectorios dentro de cada tema. |
| `-t`, `--threads` | Hilos de transferencia por archivo (1–32, predeterminado 4). |
| `-l`, `--limit` | Archivos simultáneos (1–8, predeterminado 1 para conservar el orden). |
| `--caption` | Texto plano común para todos los archivos. Predeterminado: vacío. |
| `--photo` | Enviar JPEG/PNG como fotos (Telegram puede recomprimirlas). Por defecto se envían archivos. |
| `--notify` | Activar notificaciones; por defecto se envían en silencio. |
| `--no-progress` | Ocultar las líneas de progreso. |
| `--delay 2s` | Pausa entre creaciones y lotes de subida (predeterminado 1 segundo). |
| `--apply` | Autoriza cambios. |

Se usa el cliente del SDK de TDL, su pool de conexiones y el uploader de gotd con bloques de 512 KiB, sin iniciar un segundo proceso TDL ni otra sesión. Detecta el MIME y, cuando se puede leer el contenedor MP4, adjunta resolución/duración y marca el vídeo como reproducible en streaming. No convierte los archivos. No reproduce todas las funciones de `tdl up`: no hay expresiones de captions, miniaturas personalizadas, álbumes de archivos locales ni borrado tras subir. Las restricciones de tamaño, permisos y Premium las aplica Telegram.

**La subida local no tiene todavía un registro persistente de archivos enviados.** Si repites `upload`, reutiliza los temas, pero volverá a subir los archivos. Si falla o se cancela, comprueba los mensajes ya enviados antes de repetir con los archivos restantes. Los registros de clonación anteriores no cambian. Las subidas se detienen tras el primer lote con errores; las que ya estuvieran en curso pueden haber terminado. No se eliminan archivos locales ni temas. El recorrido rechaza archivos vacíos, enlaces simbólicos y rutas inválidas. No ejecutes simultáneamente otra instancia de clonación/subida contra el mismo grupo. Si una ejecución de creación/subida muere dejando un directorio `local-<cuenta>-<grupo>.lock` en los datos de la extensión, elimina únicamente ese directorio después de comprobar que no hay otro proceso activo.

Para probar, crea un grupo privado de prueba, un tema vacío y dos subcarpetas con archivos pequeños. Revisa la vista previa, ejecuta con `--apply`, verifica los temas e ID, y comprueba el contenido recibido. Prueba después `--topic`, `--photo` y un vídeo MP4. No pruebes inicialmente con toda una colección.

## Reenvío de canales a temas (v0.3.0+)

El subcomando `forward` migra un canal convencional o supergrupo sin temas a un tema de un supergrupo de destino con Temas habilitado. Ambos deben aparecer en los diálogos de la cuenta autenticada. Para orígenes que ya tengan temas, utiliza el modo de clonación anterior. Se aceptan los ID numéricos de `tdl chat ls`, incluido el prefijo `-100`.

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
```

### Opciones de reenvío

| Opción | Función |
|---|---|
| `--from ID` | Canal o supergrupo sin temas de origen; repetible. |
| `--to ID` | Grupo de destino con temas habilitados. |
| `--title TITULO` | Crear o reutilizar un tema cuyo nombre coincida exactamente (distingue mayúsculas). |
| `--auto-title` | Usar el nombre de cada canal; obligatorio con varios orígenes. Rechaza nombres de origen duplicados. |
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
| `--batch N` | Mensajes ordinarios por petición (1–100, predeterminado 50); no divide álbumes por este límite. |
| `--delay 2s` | Pausa entre escrituras (predeterminado 1 s). |
| `--state FILE` | JSON de progreso personalizado, solo con un origen. |
| `--retry-pending`, `--accept-pending` | Resolver un lote ambiguo tras verificarlo manualmente; solo un origen, requiere `--apply`. |
| `--apply` | Ejecutar la creación y el reenvío. Sin él no se escribe en Telegram. |

Escoge exactamente una de `--title`, `--auto-title` o `--topic`. Con varios orígenes se procesan uno por uno, cada uno con su propio estado. Usa nombres diferentes o `--new` si no quieres reutilizar temas existentes. Se detiene si origen y destino coinciden, un título es ambiguo, falta un tema mapeado, está cerrado o el origen prohíbe reenviar. Si falla un canal, los anteriores pueden haber terminado ya.

Se seleccionan fotos y documentos de Telegram (vídeos, audio, comprimidos, etc.), sin descargar los archivos. Las fotos reciben un nombre sintético `.jpg` y tamaño desconocido (`-1`); los documentos sin nombre reciben un nombre sintético sin extensión. Los filtros por extensión no deducen el nombre a partir del MIME. Los filtros seleccionan mensajes individualmente, así que un álbum parcialmente coincidente puede quedar reducido a sus elementos seleccionados. Sin filtros, los álbumes seleccionados completos se reenvían juntos, en orden ascendente de ID de mensaje. El reenvío nativo conserva los pies de foto. Con `--all`, Telegram puede rechazar ciertos tipos de mensaje. No se evaden restricciones de contenido protegido. El escaneo conserva metadatos en memoria, no los archivos.

### Comodines en nombres de archivo (v0.3.1)

Los patrones se aplican al nombre completo mostrado en el inventario, no a las descripciones ni a rutas. `*` coincide con cero o más caracteres, `?` con uno y `[0-9]` con un rango de caracteres. Usa `fiesta*` para un prefijo, `*fiesta*` para una subcadena, `*.mp4` para un sufijo y `fiesta*.mp4` para combinar ambos. Entrecomilla los patrones en PowerShell/CMD. Para indicar varios, repite el parámetro: las comas son caracteres literales, no separadores. Basta con cumplir uno de los patrones de inclusión; las exclusiones prevalecen y también deben cumplirse los filtros de extensión y tamaño. Si no se indica `--match`, todos los nombres son candidatos antes de aplicar exclusiones y otros filtros. La barra inversa escapa el siguiente carácter del patrón. Los patrones se validan antes de conectar con Telegram. Los nombres sintéticos de fotos y documentos son los mismos que muestra el inventario.

Los registros de reenvío de v0.3.0 son compatibles si no se añaden comodines. El orden, los patrones duplicados y las diferencias de mayúsculas no cambian el ámbito del registro; cambiar el conjunto de patrones sí lo hace. Si existe un registro, se rechazan los patrones diferentes para no omitir archivos ni producir duplicados al reanudar. Para otra selección, utiliza un tema de destino diferente (y un estado nuevo si es necesario); no reutilices un registro anterior ni lo borres para reanudar.

### Progreso y recuperación del reenvío

Repite **exactamente** el mismo origen, destino, selector de tema, `--new`, `--all`, `--keep-author` y filtros al reanudar. Por defecto se usa `forward-<cuenta>-<origen>-<destino>-<hash-selector>.json` en los datos de la extensión. Se recuerda el ID real del tema de destino, incluso si cambia de nombre. No cambies de `--title` a `--topic`, no alternes `--new` ni borres el JSON al reanudar: un selector o estado personalizado nuevo puede iniciar otra migración y duplicar mensajes. Cambiar filtros o atribución con el mismo estado se rechaza. Si quieres realizar deliberadamente otra migración, usa otro destino y estado.

El JSON contiene `target_topic`, `last_message`, `seed`, `creating_topic` y `pending_batch`. Antes de enviar se guarda el lote pendiente; el punto de control avanza al confirmar Telegram todos sus ID. Si la respuesta fue ambigua, comprueba el destino. Si llegaron todos, repite el comando original de un solo origen con `--accept-pending --apply`; si no llegó ninguno, con `--retry-pending --apply`. Un lote parcialmente entregado requiere reconciliación manual: no se presupone deduplicación indefinida.

Si `creating_topic` es `true`, haz copia del JSON y comprueba el destino. Si se creó el tema, introduce su ID confirmado en `target_topic` y cambia `creating_topic` a `false`; si confirmas que no se creó, cambia solo `creating_topic` a `false` y repite. No cambies `seed`. Borra directorios `.lock` residuales únicamente si no hay procesos activos. No ejecutes clone/upload/forward simultáneamente contra el mismo grupo. La primera ejecución puede crear un tema vacío si no hay archivos coincidentes. Las siguientes añaden solo ID nuevos; no sincronizan ediciones ni borrados. En canales grandes el escaneo inicial puede tardar.

## Estado y recuperación

La extensión imprime la ruta del JSON de progreso. Por defecto, lo guarda en el directorio de datos de la extensión y lo identifica por cuenta y los ID de origen/destino. No contiene archivos ni claves de sesión. El mapa `topics` asocia el ID de cada tema original con su ID nuevo. No se reutilizan temas de igual nombre automáticamente: pueden ser temas diferentes. General se mapea al ID 1. Si se borró un tema mapeado, la extensión se detiene; no crea un reemplazo que pueda omitir archivos anteriores.

La marca `last_message` avanza únicamente después de recibir confirmación de los identificadores de todo el lote. Se guarda un lote pendiente **antes** de enviarlo. Si hubo una interrupción o respuesta ambigua, no se reenvía automáticamente para evitar duplicados. Comprueba los ID originales del lote en `pending_batch.ids` y el tema de destino. Si se enviaron todos, usa `--accept-pending --apply`; si no se enviaron, `--retry-pending --apply`. Si se enviaron algunos, verifica y resuelve manualmente antes de continuar; Telegram no garantiza deduplicación indefinida. No borres el estado para reanudar.

Si `creating_topic` no es cero, hubo un fallo o interrupción durante la creación. Cierra la extensión, haz copia del JSON y comprueba el destino. Si el tema ya se creó, añade al mapa `topics` la pareja ID origen:ID destino y cambia `creating_topic` a 0. Si confirmaste que no se creó, cambia solo `creating_topic` a 0 y vuelve a ejecutar. Si se perdió la respuesta, no adivines el ID. Si el proceso murió sin liberar su directorio `.lock`, elimina únicamente ese directorio cuando hayas confirmado que no hay otro proceso activo.

## Diseño y límites

- Enumera temas con paginación, crea en orden de ID original e intenta conservar nombre, color y emoji personalizado (Telegram puede exigir Premium para ciertos iconos). Si Telegram rechaza un emoji, se detiene en vez de cambiarlo silenciosamente.
- General conserva el nombre/configuración que tenga en destino. No replica fijados, orden visual por actividad, permisos, miembros, estados cerrados/ocultos ni ajustes del grupo. No copia mensajes de servicio ni mantiene respuestas enlazadas al mensaje original, reacciones, fechas de envío originales, ediciones ni borrados posteriores.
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
