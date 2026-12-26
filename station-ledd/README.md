# station-ledd

LED-демон станции Max: матрица 25×16 (`fb4`), 72-светодиодное кольцо (`fb5`),
часы, VU-метр, бегущий текст, уведомления и чиби-анимации «слушает / думает / говорит».

## Авторство и источник анимации Шарлотты

Чиби-анимации Шарлотты и базовая LED-логика взяты из проекта
**[lumen-rsg/station-unbounded](https://github.com/lumen-rsg/station-unbounded)**.
Автор проекта — **lumina labs** ([@lumen-rsg](https://github.com/lumen-rsg)).
В этом репозитории код адаптирован под Station Max: добавлены режимы экрана
`charlotte`/`alice`, интеграция `alice_state`, погода от веб-панели, колесо громкости,
SDK-патч громкости и post-boot скрипты.

## Сборка

```bash
./build.sh   # zig cc -target aarch64-linux-musl -static -Os -s ... -o station-ledd
```

Подробное описание режимов, API и установки — в основном [README.md](../README.md), раздел 14.

## Фильтр временной громкости во время ответов Алисы

`src/vol_sync.c` различает реальные изменения `STREAM_MUSIC` и временные изменения
штатного SmartVolume/TTS во время ответа Алисы (`50 → 30 → 50`): внешние изменения
откладываются в состояниях `CONNECTING`/`SPEAKING`, а после ответа ждётся 1 секунда
стабилизации. Если громкость вернулась к прежнему уровню, LED-индикатор не мигает;
реальные изменения (колесо, пульт, голос, панель) применяются и отображаются.

## Режим визуализатора

При воспроизведении музыки (MediaSession/MetaPoll, например Trendy) `render_visualizer`
показывает бегущее название трека на всю ширину верхней строки (25 px) и эквалайзер
в нижних 10 строках. Часы в этом режиме убраны, чтобы не пересекались с названием трека.

## Яндекс Музыка на LED-экране

Когда активна медиасессия `com.yandex.io.sdk`/`com.yandex.tv.music` (state=3),
`meta_poll.c` берёт название и исполнителя из `/data/adb/ledd/now_playing`
(файл пишет Quasar Bridge из `audio_play.metadata.title/subtitle`, fallback для
`description=null, null, null` в MediaSession). Эквалайзер работает из того же
ALSA loopback, что и для Trendy. Переключатель `/data/adb/ledd/yandex_vis`
(1/0, по умолчанию 1) управляется из панели `POST /api/ledd {"yandexVis":true|false}`
и из `/control`; при 0 во время Яндекс Музыки остаются часы, Trendy не затрагивается.
