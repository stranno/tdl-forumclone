# tdl-forumclone v0.1.0 (experimental)

Extensión nativa de TDL para recrear los temas de un supergrupo tipo foro en otro y reenviar sus archivos utilizando la sesión existente de TDL y MTProto. No requiere Telethon, bot ni descargar archivos. Código fuente original en Go. Usa tdl/extension v0.20.4 y gotd/td v0.140.0.

**Estado:** prototipo. Las pruebas unitarias independientes de red se han ejecutado. La compilación completa y las llamadas a Telegram no se han probado en el entorno de creación: no dispone de dependencias descargables ni acceso a Telegram. Verifica primero en dos grupos de prueba que administres y con contenido que tengas permiso para copiar.

## Compilar e instalar (Windows 10/11 x64)

Instala Go 1.25.8 o posterior (https://go.dev/dl/) y TDL (con una sesión ya autenticada). Abre PowerShell en esta carpeta:

```powershell
powershell -ExecutionPolicy Bypass -File .\build-windows.ps1
tdl extension install --force .\tdl-forumclone.exe
tdl extension list
tdl forumclone --help
```

También puedes usar `go mod tidy`, `go test ./...` y `go build -trimpath -o tdl-forumclone.exe .` manualmente. El workflow de GitHub Actions incluido compila para Windows x64 y publica el EXE como artefacto cuando se suba el contenido de esta carpeta a un repositorio propio. No se ha publicado ningún repositorio desde aquí.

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
