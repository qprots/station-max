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
