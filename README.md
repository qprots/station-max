# Yandex Station Max (YNDX-0008 / YNDX-00052 / YNDX-00053)
## Complete Guide: Downgrade, GPU Root Exploit, Persistence, TV Apps & Quasar Voice Bridge

<p align="left">
  <a href="https://t.me/YaMaxR00t" target="_blank">
    <img src="https://img.shields.io/badge/Telegram-Чат_сообщества_YaMaxR00t-2CA5E0?style=for-the-badge&logo=telegram&logoColor=white" alt="Telegram Chat">
  </a>
</p>

> [!TIP]
> 💬 **Telegram-сообщество проекта:** Помощь в установке, обсуждение рута, свежие прошивки и модули для Станции Макс — присоединяйтесь: **[t.me/YaMaxR00t](https://t.me/YaMaxR00t)** (@YaMaxR00t)

Готовый автономный комплекс для превращения **Яндекс Станции Макс** в открытую мультимедийную систему на Android TV с постоянным Root-доступом, SSH (порт 2222), **музыкой без цензуры (FkCensorData + автоматический fallback на SoundCloud)**, голосовым управлением **SmartTube** (YouTube без рекламы), каталогами **Zona**, **LazyMedia Deluxe**, **LAMPA**, AirPlay 2, Spotify Connect, **веб-панелью управления**, **LED-экраном с анимациями**, **BLE-пультом Xiaomi RC**, **калибровкой звука SY6045S**, **HDMI-звуком** и мгновенным переключением потоков.

---

## 1. Возможности комплекса

* 🎵 **Музыка без цензуры и fallback на SoundCloud:** Полный обход ограничений Яндекс Музыки прямо на уровне голосового моста:
  * **Цензуры больше нет ([`F_ckCensor`](https://github.com/S4YN3X/F_ckCensor) / [`FkCensorData`](https://github.com/fcensor-data/FkCensorData)):** Мост использует наработки проекта [`F_ckCensor`](https://github.com/S4YN3X/F_ckCensor), синхронизируется с открытой базой [`FkCensorData`](https://github.com/fcensor-data/FkCensorData) (2300+ треков) и в реальном времени подменяет зацензуренные, заблокированные и удалённые треки/альбомы на оригинальные версии через локальный HTTP-прокси `/fkc-audio/` (MP3 / FLAC / AAC).
  * **Автоматический fallback на SoundCloud:** Если трека нет ни в Яндекс Музыке, ни в базе `FkCensorData` (Алиса отказала, вернула пустой поиск `open_search`, либо Яндекс подставил *другой* трек вместо запрошенного — срабатывает проверка совпадения названия/артиста), мост автоматически находит нужный трек на **SoundCloud** и запускает поток через `/sc-audio/` (progressive MP3 / fMP4 HLS).
  * **Прямой запуск и очередь:** Голосовая команда *«Алиса, включи на саундклауде ...»* сразу ищет трек на SoundCloud, а команды *«дальше»* / *«следующий трек»* и *«назад»* / *«предыдущий трек»* листают найденную очередь. Поиск и проверка несоответствия понимают транслитерацию имён (например, «Майкла Джексона» ↔ Michael Jackson) и не подменяют корректный ответ Яндекса кликбейтом.
* 🔓 **Полноценный Root и персистентность:** Снятие ограничений через уязвимость видеоядра Mali GPU (`esc-flip`), постоянный Root-демон `rootd` и Dropbear SSH (порт 2222), автоматически стартующие при перезагрузке колонки.
* 🛡️ **100% безопасность dm-verity:** Никаких опасных правок в `/system`, `/vendor` или `/boot`. Все модификации изолированы в свободном разделе `/odm` и `/data`.
* 📺 **SmartTube Voice Bridge:** Мгновенный отклик на голосовые команды плеера (< 70 мс) на чистом Go:
  * **Zero TTS:** Быстрые команды («пауза», «продолжи», «дальше», «назад», «домой») выполняются абсолютно беззвучно без навязчивых реплик Алисы.
  * **Плавный старт видео:** При команде *«Включи на ютубе ...»* Алиса сначала проговаривает фразу, и только затем запускается воспроизведение.
* 🎬 **Каталоги фильмов и сериалов:** Голосовой запуск **Zona TV** (*«открой зону»*), **LazyMedia Deluxe** (*«открой медиа»*) и **LAMPA** (*«открой лампу» / «запусти LAMPA»*; команда *«включи лампу»* остаётся для умного дома).
* 🎧 **Голосовые тренды Trendy (PromoDJ):** Команды *«Алиса, включи тренды техно / драм / басс / транс …»* запускают нужный жанр в приложении [Trendy](https://github.com/kostya4000/Trendy) с первого трека через `VoiceCommandReceiver`; когда Trendy активен, голосовые *«дальше / назад / пауза / стоп / продолжи / играй»* управляют его плеером. APK приложения — `apps/Trendy-1.9.1.apk` (`com.promodj.trendy`).
* 🔄 **Однокнопочный переключатель потоков (`station-stream`):** Мгновенный переход между Quasar Bridge и официальным облаком Яндекса без перезагрузки колонки.
* ⚡ **Автономный мост прямо на Станции (Standalone On-Device):** Возможность запуска Quasar Bridge непосредственно на ARM64-процессоре Станции Макс без внешнего сервера (`./scripts/deploy_standalone.sh`). Подробное руководство см. в [QUASAR_GUIDE.md](QUASAR_GUIDE.md).
* 📊 **Кастомный Neofetch Станции Макс:** Системная утилита в `/odm/bin/neofetch` со стилизованной ASCII-графикой Станции Макс, часами реального времени и выводом характеристик (SoC Amlogic S905X2, GPU Mali-G31 MP2, YaOS_X / Android 9).
* 🧠 **Модульная нейросетевая подсистема (Multi-LLM & Горячие промты):** Полная независимость от конкретного провайдера нейросетей. Подключение любых моделей через OpenAI-совместимый API (Grok, ChatGPT, Claude, Gemini, DeepSeek, локальные Ollama / vLLM):
  * **Режим умного ассистента (*«Алиса, подскажи ...»*):** Структурированные ответы с поддержкой follow-up диалога (кольцо станции продолжает слушать уточнения).
  * **Режим альтернативной персоны (*«Алиса, слышь ...»*):** Дерзкий, саркастичный собеседник (по умолчанию настроен на Grok-4.5 roast persona).
  * **OpenCode Go / Gemini / другие провайдеры в веб-панели:** В разделе «LLM и API» для ассистента и персоны можно выбрать провайдера из списка — **OpenCode Go, Google Gemini (OpenAI-совместимый API), Gemini через локальный прокси `:20128`, OpenAI, xAI Grok, DeepSeek, OpenRouter (Claude/Gemini/GPT), Ollama, LM Studio/vLLM или другой OpenAI-совместимый endpoint**. При смене провайдера Base URL, модель, API тип и `chat_parameters` подставляются автоматически; для OpenCode Go (`/inference/go/v1`) мост и панель отправляют `User-Agent` и `x-opencode-session`, поддерживаются `chat_parameters` (например `reasoning_effort: none`) и раздельные лимиты токенов для ассистента и персоны.
  * **Горячая смена системных промтов:** Промты вынесены в отдельные текстовые файлы (`configs/quasar-bridge/prompts/`), которые перечитываются на каждый запрос без перезапуска моста.
  * **Детекция шепота и адаптивный TTS:** Мост определяет, когда пользователь говорит шепотом, и автоматически переключает синтез речи в режим шепота (`whisper`) либо нужную эмоцию (`evil`, `neutral`).
* 🎵 **AirPlay 2 и Spotify Connect:** Полноценный нативный ресивер **Apple AirPlay 2** (`shairport-sync` 5.6.2 + `nqptp` 1.2.9 PTP multiroom sync, Android NSD mDNS, двухсторонний мост громкости) и фоновый демон `librespot`.
* 🎧 **Голосовое управление Spotify TV:** Host-side контроллер ([`spotify/`](spotify/README.md)) приглушает Spotify на время прослушивания и ответа ассистента, возобновляет музыку только если паузу поставил он сам и пользователь не сказал «выключи», и исполняет команды «пауза / продолжи / следующий / предыдущий / включи в Spotify …» без путаницы с Яндекс Музыкой.
* 🖥️ **Веб-панель управления (`station-panel`):** Автономная панель на Go (`http://<STATION_IP>:8080`) с входом по паролю (логин `admin`, пароль по умолчанию `alisa` — смените после первого входа), светлой/тёмной темой с автоопределением по системной теме или ручным выбором. Разделы «Обзор/Ресурсы», «Пульт», «Пульт Bluetooth», «Приложения», «Поток», «LED-экран», «Звук через HDMI», «Коррекция звука», «LLM и API», «Конфиг моста», «Промпты», «Логи», «Система» и JSON API для автоматизации.
* 💡 **LED-экран, кольцо и анимации (`station-ledd`):** Собственный статический ARM64-демон для матрицы 25×16 (`fb4`), 72-светодиодного кольца (`fb5`), автояркости по датчику LTR-308ALS, VU-метра через ALSA loopback, часов (классические / аквариум / перекидные / погода), бегущего текста, уведомлений и анимаций «слушает / думает / говорит» поверх голосовых фаз штатной Алисы (без установленного голосового ассистента).
* 🎛️ **Пульт Xiaomi RC по BLE-HID (`station-blehid`):** GATT-мост без сопряжения Android: сканирование HID-сервиса `0x1812`, инъекция клавиш через `InputManager`, подавление окна SMP-сопряжения, настраиваемая карта кнопок, watchdog перезапуска BLE-сканирования и уровень заряда пульта (Battery Level `0x2A19`) в панели.
* 🔊 **Общий микрофон и звук:** LD_PRELOAD-шим `pdm_shim` для одновременного захвата микрофона несколькими `AudioRecord`-клиентами, патч `ServicesIosdk` (приватный mmap LED-фреймбуферов) для сохранения `VolumeCapability`/громкости в LED-режиме, HDMI-роутинг через `HdmiCtl`, аппаратная 7-полосная коррекция динамиков Silergy SY6045S (`station-roomcal`) с калибровкой по 7 микрофонам из веб-панели.
* 🛰️ **Fakequasar на роутере (Go):** Локальный sync/OTA-block сервер для Keenetic/Entware: отдаёт станции Max локальный sync (`ws://127.0.0.1:8443/uni.ws`), блокирует OTA-пути и умеет переключать режим `bridge`/`yandex` по admin-API с токеном (используется веб-панелью).
* 🤖 **Telegram Control Bot (`station-bot`):** Полноценное дистанционное управление Станцией Макс и Quasar Bridge через Telegram: статус устройства, регулировка громкости и эквалайзера, переключение потоков (Bridge/Яндекс), управление LED-экраном, контроль ТВ-плееров (SmartTube/Zona/LazyMedia), просмотр и переключение моделей LLM на лету.
* 🌐 **YaRTC VPN Exit:** Превращение Станции Макс в персональный VPN/SOCKS5-выход для Android-телефона через звонок Алисы (~13–18 Мбит/с без правки `/system`; 1 станция = 1 активное устройство одновременно). Подробнее — в [YARTC.md](YARTC.md).

---

## 2. Поддерживаемые устройства

| Модель | Кодовое имя | SoC | Архитектура | ОС |
|---|---|---|---|---|
| **Яндекс Станция Макс** | `YNDX-0008` | Amlogic S905X2 | arm64-v8a | Android TV 9 (Pie) |
| **Яндекс Станция Макс с Zigbee** | `YNDX-00052` | Amlogic S905X2 | arm64-v8a | Android TV 9 (Pie) |
| **Яндекс Станция Макс с Zigbee** | `YNDX-00053` | Amlogic S905X2 | arm64-v8a | Android TV 9 (Pie) |

> [!NOTE]
> Модели **YNDX-00052** и **YNDX-00053** (версии со встроенным Zigbee) имеют полностью идентичную аппаратную платформу (Amlogic S905X2, Mali-G31 MP2, 2 ГБ LPDDR4) и поддерживают одинаковый стек эксплойта, персистентности и прошивок.

### Поддерживаемые сборки прошивки и оффсеты ядра

| Сборка (`ro.build.display.id`) | Модель | Смещение `selinux_enforcing` (PA) | Описание |
|---|---|---|---|
| `PPR1.180610.011.5000000921` (`5000000921`) | `YNDX-00052`, `YNDX-00053`, `YNDX-0008` | `0x291352c` | Основная проверенная прошивка (рекомендуемый даунгрейд с открытым сетевым ADB) |
| `PPR1.180610.011.20201111` (`20201111`) | `YNDX-0008` (Base Max) | `0x2a5052c` | Релизная заводская прошивка первой ревизии Станции Макс (ноябрь 2020 г.) |

> [!TIP]
> Скрипты `scripts/03_exploit_root.sh` и `/odm/bin/fix-enforce.sh` автоматически считывают `ro.build.display.id` и выбирают корректное смещение (`0x291352c` или `0x2a5052c`).

---

## 3. Архитектура системы

```mermaid
flowchart TD
    subgraph StationMax ["Яндекс Станция Макс (Android TV 9)"]
        Boot[Init Boot] --> Mali["fix-enforce.sh (Mali GPU esc-flip @ 0x291352c)"]
        Mali --> Permissive["SELinux: Permissive (enforce=0)"]
        Permissive --> Dropbear["Dropbear SSH (:2222) + rootd"]
        Permissive --> BindEtc["mount --bind /data/dropbear/etc /system/etc"]
        
        VoiceCmd([Голосовая команда]) --> IO["com.yandex.io.sdk (UniProxy WS)"]
        Apps["TV Apps (SmartTube, Zona, LazyMedia)"]
    end

    subgraph Server ["Сервер / Роутер в локальной сети"]
        DNS["dnsmasq (quasar.yandex.net -> SERVER_IP)"]
        Nginx["Fakequasar Nginx (:443, :80)"]
        Bridge["Quasar Bridge (:8443)"]
        StreamSwitch["station-stream (bridge <-> yandex)"]
    end

    IO -- "ws://SERVER_IP:8443/uni.ws" --> Bridge
    Bridge -- "ADB keyevents / Intents" --> Apps
    Bridge -- "Штатные команды / Музыка" --> YandexCloud[Официальное облако Яндекса]
    Bridge -- "Обход цензуры (/fkc-audio)" --> FkCensor[База FkCensorData]
    Bridge -- "Если не нашлось (/sc-audio)" --> SoundCloud[SoundCloud API v2 / CDN]
    Bridge -- "Триггеры 'подскажи' / 'слышь'" --> LLM[OpenAI-совместимый LLM API: Grok / ChatGPT / Claude / Gemini / Ollama]
    LLM -.-> Prompts["Горячие промты (prompts/podskazhi.txt, slysh.txt)"]
    LLM -.-> LLMCfg["Изолированный конфиг моделей (llm.json)"]
```

---

## 4. Структура репозитория

```
station_max/
├── README.md                           # Эта подробная инструкция
├── AGENT.md                            # Операционный регламент для ИИ-агентов
├── airplay2/                           # Исходники и сборка нативного AirPlay 2
│   ├── src/                            # Shairport-Sync 5.6.2 & NQPTP 1.2.9 PTP
│   ├── android/                        # Android NSD Service & Java Volume Bridge
│   ├── device/                         # Скрипты жизненного цикла (start, stop, boot)
│   ├── tools/                          # airplayctl.py, build.py, package.py
│   ├── release/                        # Автономный релизный бандл (payload.tar, release.json)
│   └── install.py                      # Автономный установщик на устройство
├── apps/                               # Проверенные APK для Android TV
│   ├── SmartTube_beta_32.70_arm64-v8a.apk
│   ├── zona_3.0.77.apk
│   ├── lazycatsoftware.lmd-3.470.apk
│   ├── lampa_v1.14.1.apk               # LAMPA (top.rootu.lampa)
│   └── Trendy-1.9.1.apk                # Trendy / PromoDJ (com.promodj.trendy)
├── binaries/                           # Нативные бинарники arm64
│   ├── airplay2/                       # Бинарники AirPlay 2 (ya-shairport, ya-nqptp, ...)
│   ├── permissive                      # Эксплойт Mali GPU (esc-flip)
│   ├── rootd                           # Демон выполнения root-команд (v4)
│   ├── dropbearmulti                   # Dropbear SSH + SCP + keygen
│   ├── audiosink                       # ALSA вывод звука
│   └── librespot                       # Spotify Connect receiver
├── certs/                              # Каталог для TLS-сертификатов (добавляются пользователем)
│   └── README.md                       # Инструкция по получению/созданию сертификатов
├── configs/
│   ├── dnsmasq/station_max.conf        # DNS перенаправление quasar.yandex.net
│   ├── nginx/quasar.conf               # Конфиг Nginx для fakequasar
│   ├── nginx/real_sync_info.json       # Ответ синхронизации с авто-включением ADB
│   ├── odm/                            # Скрипты автозапуска и сервисы для /odm
│   │   ├── fix-enforce.sh
│   │   ├── start-dropbear.sh           # + audio-share, SDK patch, ledd, panel, roomcal, BLE
│   │   ├── start-airplay2.sh
│   │   ├── start-quasar.sh
│   │   ├── adbd-watchdog.sh            # + ota_guard и логи /data/root
│   │   ├── su
│   │   ├── enforce-watchdog.sh
│   │   ├── rootd.rc
│   │   ├── zz-adbd.rc
│   │   └── zz-permissive.rc
│   ├── quasar-bridge/                  # Конфигурация моста, LLM и промтов
│   │   ├── config.json                 # Маршрутизация команд моста
│   │   ├── llm.json                    # Независимый конфиг моделей и API-ключей
│   │   ├── llm_backup.json             # Резервный профиль LLM
│   │   ├── prompts/                    # Системные промты (горячая перезагрузка)
│   │   │   ├── podskazhi.txt           # Промт ассистента для «подскажи»
│   │   │   └── slysh.txt               # Промт роаст-персоны для «слышь»
│   │   ├── quasar-bridge.service
│   │   └── smarttube_mcp.py
│   └── station-bot/                    # Конфигурация Telegram Control Bot
│       ├── bot.env.example             # Пример файла окружения (.env)
│       └── station-bot.service         # Systemd unit для автозапуска бота
├── quasar-bridge-patches/              # Исходники расширений Quasar Bridge (Go)
│   ├── cmd/quasar-bridge/
│   ├── internal/bridge/                # SoundCloud, LAMPA, TTS pacing, промты, FkCensor...
│   └── internal/llm/                   # OpenCode/OpenAI клиент с service headers
├── station-panel/                      # Веб-панель управления (Go, :8080)
│   ├── main.go, player.go, index.html, *.go # API, UI, плеер, метрики, LED, BLE, roomcal, HDMI, погода
│   ├── start-panel.sh
│   └── station-panel-arm64             # Готовый ARM64-бинарник
├── station-ledd/                       # LED-матрица/кольцо/VU/часы/анимации (C, ARM64)
│   ├── include/, src/, build.sh
│   ├── station-ledd                    # Готовый статический бинарник
│   ├── 10-ledd.sh
│   ├── 05-sdk-patch.sh
│   └── patch-servicesiosdk.py          # Патчер ServicesIosdk.apk (без изменения /system)
├── station-blehid/                     # BLE-HID мост Xiaomi RC
│   ├── BleHidDaemon.java, blehiddaemon.dex
│   └── start-blehid.sh
├── station-audio-share/                # Общий захват микрофона (PDM/TDM/loopback)
│   ├── pdm_shim.c, libpdm_shim.so
│   ├── audio_policy_configuration.xml
│   ├── audio_hal_wrap.sh, audio-share-init.sh
├── station-hdmi/                       # HDMI-звук
│   ├── HdmiCtl.java, hdmictl.dex
├── station-roomcal/                    # Калибровка SY6045S и sweep-плеер
│   ├── station_roomcal.c, station-roomcal
│   ├── 20-roomcal.sh
│   └── sweepplayer/{SweepPlayer.java,sweepplayer.dex}
├── station-su/                         # Экспериментальный su/overlay (отключён)
├── router-fakequasar/                  # Sync/OTA-block сервер для роутера (Go)
│   ├── main.go, go.mod, sync.json
│   ├── S99fakequasar
│   ├── fakequasar-arm64
│   └── README.md                       # Сборка/установка; сертификаты и CA не входят
├── ssh/README.md                       # Как сгенерировать свой SSH-ключ (ключи не коммитятся)
├── station-bot/                        # Telegram Control Bot на чистом Go
│   ├── main.go                         # Точка входа, флаги (-env, -check)
│   ├── config.go                       # Парсер .env и валидация
│   ├── tg_client.go                    # Telegram Bot API HTTP-клиент
│   ├── tg_ui.go                        # Интерактивное инлайн-меню и обработчики
│   ├── station_ops.go                  # Операции с колонкой (SSH, ADB, MediaDaemon)
│   ├── bridge_config.go                # Управление конфигом моста и LLM
│   └── protobuf_userconfig.go          # Чтение/запись protobuf user_config.dat
└── scripts/
    ├── full_deploy.sh                  # Единый интерактивный мастер-установщик
    ├── 00_setup_host.sh                # Шаг 0: Подготовка хоста (Debian/Ubuntu + macOS)
    ├── 01_setup_server.sh              # Шаг 1: Настройка Fakequasar Nginx + Dnsmasq
    ├── 02_trigger_downgrade.sh         # Шаг 2: Безопасный даунгрейд до 5000000921
    ├── 03_exploit_root.sh              # Шаг 3: Эксплойт Mali, Root & SSH
    ├── 04_install_apps.sh              # Шаг 4: Установка SmartTube, Zona, LazyMedia
    ├── 05_deploy_bridge.sh             # Шаг 5: Сборка моста и переключение потока
    ├── update.sh                       # Дифференциальный апдейтер (--bridge, --station, --airplay)
    └── station-stream.py               # Однокнопочный переключатель потоков
```

---

## 5. Быстрый старт: автоматическая установка

> [!IMPORTANT]
> ### ⚠️ Обязательные компоненты (добавляются пользователем)
> В репозитории **полностью отсутствуют** любые проприетарные бинарники и приватные ключи:
> 1. **Официальный образ прошивки `5000000921.zip`:** скачайте самостоятельно из профильных тем сообщества (4PDA, Telegram) и поместите в `/opt/fakequasar/ota/5000000921.zip`.
> 2. **TLS-сертификаты Fakequasar:** поместите приватный ключ `quasar-all.key` и цепочку `fullchain_with_root.pem` в каталог `certs/` (подробнее см. [certs/README.md](certs/README.md)).

На новом хосте (Debian/Ubuntu) сначала установите зависимости хоста:

```bash
./scripts/00_setup_host.sh
```

Запустите мастер-скрипт и следуйте подсказкам:

```bash
cd scripts
./full_deploy.sh [STATION_IP] [SERVER_IP]
```

Скрипт пошагово предложит выполнить этапы:
1. Настройку Fakequasar Nginx и DNSMasq на сервере.
2. Даунгрейд прошивки (если колонка ещё не на `5000000921`).
3. Эксплойт видеоядра Mali, установку персистентного Root и SSH на порт 2222.
4. Установку приложений (SmartTube, Zona, LazyMedia) и исправление прав каталогов.
5. Сборку и запуск Quasar Bridge и переключение голосового потока.

---

## 6. Пошаговое руководство

### Шаг 1: Настройка сервера Fakequasar и DNSMasq

> [!IMPORTANT]
> **Сертификаты для Fakequasar добавляются пользователем:**
> Приватные ключи и TLS-сертификаты для эмуляции `quasar.yandex.net` не входят в репозиторий в целях соблюдения авторских прав и политик безопасности. Перед запуском шага 1 поместите в каталог `certs/` файлы:
> - `certs/fullchain_with_root.pem` (цепочка сертификатов)
> - `certs/quasar-all.key` (приватный ключ)
> (Их можно извлечь из дампов сообщества на 4PDA/Telegram либо сгенерировать собственный CA). Подробнее см. [certs/README.md](certs/README.md).

На сервере или роутере в локальной сети:
```bash
./scripts/01_setup_server.sh <SERVER_IP>
```
*(Если аргумент не передан, скрипт автоматически определит IP текущего хоста или запросит ввод)*

Скрипт:
* Создает `/opt/fakequasar/certs` и копирует ваши сертификаты из `certs/`.
* Настраивает `real_sync_info.json` с авто-активацией ADB (`remoteActivation: true`), отключённым `updatesV4Api` и включёнными быстрыми командами (`enabledCommandSpotters`).
* Разворачивает Nginx-конфиг для эмуляции серверов Яндекса (`quasar.yandex.net`), блокировки OTA (`/check_updates`, `/tv/api/v4/updates`, `/allow_update`, `/confirm_update`, `/ota/`) и отбрасывания прямых IP-запросов (`default_server` / `ssl_reject_handshake on`).
* Настраивает `dnsmasq` для перенаправления доменов на ваш сервер.

### Шаг 2: Безопасный даунгрейд до 5000000921

> [!IMPORTANT]
> **Официальная прошивка 5000000921.zip:**
> Бинарные образы оригинальных прошивок Яндекса защищены авторским правом и не распространяются через GitHub. Файл прошивки `5000000921.zip` необходимо найти самостоятельно (в профильных темах 4PDA или Telegram-каналах энтузиастов) и положить в `/opt/fakequasar/ota/5000000921.zip` на сервере.

Колонка должна находиться на уязвимой сборке `5000000921`.
Поместите файл `5000000921.zip` в `/opt/fakequasar/ota/` и выполните:
```bash
./scripts/02_trigger_downgrade.sh <SERVER_IP> <STATION_IP>
```
Колонка скачает прошивку, перезагрузится в Recovery, установит сборку `5000000921` и вернется в рабочий режим.

### Шаг 3: Получение Root и установка Dropbear SSH

**Важное примечание**: если у вас не срабатывает эксплойт, попробуйте выждать три минуты. Это даст заполниться видеопамяти и позволит эксплойту сработать.
Выполните эксплойт видеоядра:
```bash
./scripts/03_exploit_root.sh <STATION_IP>
```
Что делает скрипт:
1. Загружает `permissive` в `/data/local/tmp/`.
2. Определяет версию прошивки (`5000000921` или `20201111`) и вызывает `permissive esc-flip <OFFSET> 1 0` (`0x291352c` либо `0x2a5052c`), инвертируя байт `selinux_enforcing` в памяти ядра Linux.
3. Монтирует свободный раздел `/odm` в режим чтения-записи (`rw`).
4. Копирует `rootd`, `dropbearmulti` и скрипты в `/odm/bin/` и `/odm/etc/init/`.
5. Настраивает файл автозапуска `/data/local/tmp/cmdin`.
6. Генерирует ключи хоста Dropbear и импортирует ваш `~/.ssh/id_*.pub` (при отсутствии ключа генерирует новый ed25519).
7. Стартует SSH на порту `2222`.

Проверка:
```bash
ssh -p 2222 root@<STATION_IP> "id; getenforce"
# Должно вернуть: uid=0(root) gid=0(root) / Permissive
```

### Шаг 4: Установка ТВ-приложений

Установите приложения и примените критические исправления прав:
```bash
./scripts/04_install_apps.sh <STATION_IP>
```
> [!IMPORTANT]
> **Критическое исправление прав каталогов:**
> При монтировании `/data/dropbear/etc` поверх `/system/etc` нельзя сбрасывать права через `chmod 644 /data/dropbear/etc/*`. Скрипт гарантирует `755` на всех директориях (`find -type d -exec chmod 755 {} +`), предотвращая зависание приложений на сером экране и сбои доверенных сертификатов.

### Шаг 5: Сборка и деплой Quasar Bridge (Локально или Удаленно)

Quasar Bridge поддерживает два варианта реализации (подробное сравнение и инструкцию см. в [QUASAR_GUIDE.md](QUASAR_GUIDE.md)):

#### Вариант А: Автономно на самой Станции (Standalone On-Device — Рекомендуется)
Не требует внешних серверов или ПК. Мост запускается прямо на процессоре Станции:
```bash
./scripts/deploy_standalone.sh <STATION_IP>
```
Скрипт автоматически собирает `/data/dropbear/etc/ssl/certs/ca-certificates.crt` для проверки TLS-сертификатов в Go и добавляет `/odm/bin/start-quasar.sh &` в `/data/local/tmp/cmdin` для автозапуска после перезагрузки.
*Для отката обратно на внешний сервер:* `./scripts/rollback_standalone.sh <STATION_IP> <SERVER_IP>`

#### Вариант Б: На внешнем сервере (External Server Mode)
Разверните мост на целевом Linux-сервере (локально или через SSH):
```bash
# Локально на сервере:
./scripts/05_deploy_bridge.sh localhost <STATION_IP> <SERVER_IP>

# Удаленно по SSH на сервер/роутер:
./scripts/05_deploy_bridge.sh <SERVER_USER@SERVER_IP> <STATION_IP> <SERVER_IP>
```
Скрипт перенесет исходники Go, скомпилирует бинарник `quasar-bridge` (или установит готовый из `binaries/quasar-bridge`), настроит службы `systemd` (`quasar-bridge.service` и `adb-station.service`) и вызовет `station-stream bridge` для переключения Станции на удаленный мост.

---

## 7. Голосовое управление

### Воспроизведение YouTube (SmartTube)
| Команда | Действие | Реакция Алисы |
|---|---|---|
| *«Включи на ютубе Кино»* | Поиск и автовоспроизведение в SmartTube | *«Включаю «Кино» на YouTube.»* |
| *«Открой ютуб»* / *«Запусти smarttube»* | Открытие главного экрана SmartTube | *«Открываю YouTube.»* |
| *«Пауза»* / *«На паузу»* | `input keyevent 127` | *Без звука (Zero TTS)* |
| *«Продолжи»* / *«Сними с паузы»* | `input keyevent 126` | *Без звука (Zero TTS)* |
| *«Дальше»* / *«Следующее видео»* | `input keyevent 87` | *Без звука (Zero TTS)* |
| *«Назад»* / *«Предыдущее»* | `input keyevent 88` | *Без звука (Zero TTS)* |
| *«Сначала»* / *«Начни сначала»* | Двойной `keyevent 88` | *Без звука (Zero TTS)* |
| *«Перемотай на 2 минуты вперед»* | Серия `input keyevent 90` | *Без звука (Zero TTS)* |
| *«Перемотай назад»* | Серия `input keyevent 89` | *Без звука (Zero TTS)* |
| *«Стоп»* / *«Хватит»* / *«Закрой ютуб»* | `keyevent 127; am force-stop org.smarttube.beta; keyevent 3` | *Без звука (Zero TTS)* |
| *«Что сейчас играет?»* | Чтение метаданных `dumpsys media_session` | *«Сейчас играет: «...».»* |

### ТВ-каталоги и системная навигация
| Команда | Действие | Реакция Алисы |
|---|---|---|
| *«Открой зону»* / *«Включи зону»* | Пауза плеера + запуск `mobi.zona` | *«Открываю Зону.»* |
| *«Открой медиа»* / *«Запусти медиа»* | Пауза плеера + запуск `lazycatsoftware.lmd` | *«Открываю медиа.»* |
| *«Домой»* / *«Главный экран»* | `keyevent 127; keyevent 3` | *Без звука (Zero TTS)* |

### Музыка без цензуры и SoundCloud Fallback
Цензуры в Яндекс Музыке больше нет: все голосовые музыкальные запросы автоматически проходят через двухуровневый движок на базе проекта [`F_ckCensor`](https://github.com/S4YN3X/F_ckCensor) (`FkCensorData`) + `SoundCloud`:

| Сценарий | Как работает | Источник аудио |
|---|---|---|
| **Зацензуренный трек в Яндекс Музыке** | `RewriteAliceResponse` перехватывает `audio_play` / `audio_play_prefetch`, находит ID в `FkCensorData` и подменяет URL на `/fkc-audio/<id>.<ext>`, удаляя `decode_key` / шифрование | `FkCensorData` (MP3 / FLAC / AAC) |
| **Удалённый трек / альбом (отказ Яндекса)** | Если Алиса отвечает отказом, мост ищет запрос в локальном индексе `FkCensorData` (треки и альбомы) и сразу запускает воспроизведение без TTS-паузы | `FkCensorData` (`/fkc-audio/`) |
| **Трек не найден ни в Яндексе, ни в `FkCensorData`** | При отказе Алисы или пустом ответе `open_search` мост автоматически ищет трек на SoundCloud (с поддержкой транслита Ru↔Lat и фильтрацией ремиксов/сниппетов) | `SoundCloud` (`/sc-audio/`, MP3 / fMP4) |
| **Яндекс включил не тот трек (Mismatch Guard)** | Если `metadata.title` ответа Яндекса не совпадает с токенами запроса (например, *«Sid & Nancy»* вместо *«Государство»*), мост перехватывает поток и включает точное совпадение с SoundCloud | `SoundCloud` (`/sc-audio/`) |
| **Прямой голосовой поиск на SoundCloud** | Команда *«Алиса, включи на саундклауде \<трек\>»* (или `soundcloud`) сразу ищет и включает поток с SoundCloud, минуя облако Яндекса | `SoundCloud` (`/sc-audio/`) |
| **Навигация по очереди** | *«Дальше»*, *«Следующий трек»*, *«Назад»*, *«Предыдущий трек»* переключают треки внутри активной очереди `FkCensorData` или `SoundCloud` | Текущая очередь |

> [!TIP]
> **Оба модуля работают из коробки без ручной настройки** (для удалённого режима моста на внешнем сервере можно указать `"fkcensor": { "base_url": "http://<SERVER_IP>:8443" }` или `QUASAR_FKCENSOR_BASE_URL` / `assistant_tools.music_base_url`; в Standalone-режиме используется `http://127.0.0.1:8443`). При необходимости модули отключаются флагами `fkcensor.disabled` / `soundcloud.disabled` или переменными `QUASAR_FKCENSOR_DISABLED=1` / `QUASAR_SOUNDCLOUD_DISABLED=1`. Статус виден в `GET /healthz` (`fkcensor_tracks`, `soundcloud_enabled`).

### Мульти-LLM и персоны (Нейросетевой модуль)
| Команда | Действие | Реакция Алисы | Описание |
|---|---|---|---|
| *«Алиса, подскажи [вопрос]»* | Запрос к ассистентской LLM (`assistant_*`) | Обычный голос | Структурированный развернутый ответ по промту `prompts/podskazhi.txt`. Кольцо станции продолжает светиться для уточняющих вопросов (follow-up диалог). |
| *«Алиса, слышь [фраза]»* | Запрос к роаст-персоне (`llm_*`) | Саркастичный / дерзкий | Острый, саркастичный ответ по промту `prompts/slysh.txt` (по умолчанию настроен Grok-4.5). |
| *Шёпот («...»)* | Авто-детекция тихого голоса | Шёпот (`whisper`) | Мост распознает шёпот пользователя и автоматически переключает синтез речи в режим шепота без изменения громкости. |

---

## 8. Настройка независимой LLM-подсистемы и промтов

Интеграция с нейросетями в Quasar Bridge полностью модульная и независима от кода:
1. **Любой OpenAI-совместимый эндпоинт:** OpenCode Go, Google Gemini (через официальный OpenAI-совместимый endpoint или локальный прокси), xAI (Grok), OpenAI (GPT-4o), Anthropic Claude (через proxy/OpenRouter), DeepSeek или локальные серверы (Ollama, vLLM, LM Studio).
2. **Раздельные профили моделей:** Для разных голосовых триггеров можно настраивать независимые модели, лимиты токенов и эндпоинты в `configs/quasar-bridge/llm.json`.
3. **Выбор провайдера в веб-панели:** в разделе «LLM и API» у блоков «Ассистент» и «Персона» есть выпадающий список «Провайдер». При выборе OpenCode Go, Google Gemini, Gemini через локальный прокси `:20128`, OpenAI, xAI Grok, DeepSeek, OpenRouter, Ollama, LM Studio/vLLM или «Другой» автоматически заполняются Base URL, модель, API тип и `chat_parameters`; остаётся вставить API-ключ и нажать «Сохранить llm.json». Ключ синхронизируется между блоками только при одинаковом провайдере. После загрузки конфига провайдер определяется по Base URL.
4. **Горячая смена системных промтов:** Тексты промтов читаются с диска при каждом голосовом запросе. Любые правки файлов вступают в силу мгновенно без рестарта службы моста.

### 8.1 Конфигурация `llm.json`
Файл `/opt/quasar-bridge/llm.json` на сервере:
```json
{
  "assistant_base_url": "https://api.openai.com/v1",
  "assistant_model": "gpt-4o",
  "assistant_api": "chat_completions",
  "assistant_api_key": "YOUR_API_KEY",
  "assistant_chat_parameters": {
    "reasoning_effort": "low"
  },
  "assistant_max_output_tokens": 4096,

  "llm_base_url": "https://api.x.ai/v1",
  "llm_model": "grok-4.5",
  "llm_api": "chat_completions",
  "llm_api_key": "YOUR_API_KEY",
  "llm_chat_parameters": {
    "reasoning_effort": "low"
  },
  "llm_max_output_tokens": 400
}
```

* `assistant_*` — параметры для триггера *«Алиса, подскажи ...»* (умный помощник, развернутые ответы, follow-up режим диалога).
* `llm_*` — параметры для триггера *«Алиса, слышь ...»* (роаст-персона, короткие хлесткие реплики).

### 8.2 Редактирование системных промтов (Hot-Reload)
В каталоге `/opt/quasar-bridge/prompts/`:
* `podskazhi.txt` — системный промт помощника: точность, четкость, естественная устная речь без списков со звездочками.
* `slysh.txt` — характер роаст-персоны: сарказм, ирония, дерзость.

> [!TIP]
> **Промты обновляются на лету:**
> Отредактируйте файл `prompts/slysh.txt` или `prompts/podskazhi.txt` прямо на сервере — следующая же голосовая реплика будет сгенерирована по обновленному промту без перезапуска демона.

### 8.3 Тестирование из терминала (`test-llm-stream.py`)
В репозитории есть готовая утилита для проверки подключения к LLM и калибровки промтов:
```bash
# Проверить режим ассистента:
python3 scripts/test-llm-stream.py --prompt podskazhi "Как работает фотосинтез?"

# Проверить роаст-персону Grok:
python3 scripts/test-llm-stream.py --prompt slysh "Ты кто такая вообще?"

# Переопределить модель на лету:
python3 scripts/test-llm-stream.py --model gpt-4o-mini "Привет"
```

---

## 9. Telegram Control Bot: Дистанционное управление Станцией

В состав комплекса входит полноценный Telegram-бот на чистом Go для удаленного мониторинга, управления воспроизведением, регулировки подсветки, звука и переключения параметров моста и LLM.

### 9.1 Основные возможности
* 📊 **Мониторинг Станции:** Проверка доступности портов (SSH :2222, ADB :5555, MediaDaemon :4545, Bridge :8443), текущий PID процесса `com.yandex.io.sdk`, режим монтирования `/odm`.
* 📺 **Медиа и ТВ:** Управление запущенным плеером (SmartTube, Zona, LazyMedia): Пауза / Возобновить, перемотка вперед/назад, следующий/предыдущий трек, получение названия и текущего таймкода видео.
* 🔊 **Аудио и Эквалайзер:** Регулировка громкости музыки (0–100%) и будильника, переключение пресетов эквалайзера станции.
* 💡 **LED-экран:** Изменение яркости дисплея (`/dev/fb4` и `led_brightness`) в реальном времени, стили отображения времени, выключение экрана.
* 🔄 **Потоки и Quasar Bridge:** Переключение потока одной кнопкой (Bridge <-> Яндекс Облако), выбор активной модели LLM из списка, включение/выключение правил маршрутизации.
* 🔒 **Безопасность (Whitelist):** Строгий доступ только для указанных пользователей (`TELEGRAM_ALLOWED_USERS`). При первом запуске неавторизованный пользователь получает свой numeric ID, который достаточно скопировать в конфиг.

### 9.2 Развертывание бота
Скрипт `update.sh` автоматически собирает и настраивает бота на сервере:
```bash
./scripts/update.sh --bot
```
Либо вручную:
```bash
# 1. Собрать бинарник:
cd station-bot
go build -o /opt/quasar-bridge/bin/station-bot .

# 2. Создать директорию и скопировать конфиг:
sudo mkdir -p /opt/station-bot
sudo cp configs/station-bot/bot.env.example /opt/station-bot/bot.env
sudo chmod 600 /opt/station-bot/bot.env

# 3. Установить systemd unit:
sudo cp configs/station-bot/station-bot.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable station-bot
```

### 9.3 Настройка `/opt/station-bot/bot.env`
```bash
# Токен от @BotFather:
TELEGRAM_BOT_TOKEN=123456789:ABCdefGHIjklMNOpqrSTUvwxyz

# Разрешенные ID пользователей через запятую:
TELEGRAM_ALLOWED_USERS=123456789

# IP адрес Станции:
STATION_IP=192.168.1.50
STATION_SSH_PORT=2222
STATION_SSH_USER=root
STATION_ADB_PORT=5555
STATION_MEDIA_PORT=4545

# Параметры Quasar Bridge:
BRIDGE_CONFIG_PATH=/opt/quasar-bridge/config.json
BRIDGE_BIN_PATH=/opt/quasar-bridge/bin/quasar-bridge
BRIDGE_HEALTH_URL=http://127.0.0.1:8443/healthz
BRIDGE_SERVER_IP=192.168.1.1
STREAM_SCRIPT_PATH=/usr/local/bin/station-stream
```

### 9.4 Запуск и диагностика
```bash
# Тестовая проверка всех подключений без запуска бота:
/opt/quasar-bridge/bin/station-bot -env /opt/station-bot/bot.env -check

# Перезапуск службы:
sudo systemctl restart station-bot

# Просмотр логов:
sudo journalctl -u station-bot -f
```

---

## 10. Дифференциальная система обновлений (`update.sh`)

Если вы внесли изменения в код Go, скрипты на Станции или обновили APK, **не требуется повторно запускать полный деплой или перепрошивать колонку**.

Используйте быстрый дифференциальный апдейтер:

```bash
# Обновить всё сразу (Bridge + Station scripts + Configs + Bot):
./update.sh <SSH_HOST> <STATION_IP>

# Обновить только Quasar Bridge (перенос патчей Go, пересборка, рестарт службы):
./update.sh --bridge

# Собрать и обновить Telegram Control Bot (station-bot):
./update.sh --bot

# Обновить только скрипты на Станции (odm / fix-enforce / dropbear / права 755):
./update.sh --station

# Обновить/переустановить только ТВ-приложения (SmartTube, Zona, LazyMedia):
./update.sh --apps

# Обновить и развернуть нативный стек Apple AirPlay 2:
./update.sh --airplay
```

> [!TIP]
> При первом запуске скрипт сохраняет целевой сервер и IP Станции в локальный `.station_env`. При последующих вызовах можно просто вводить `./update.sh` или `./update.sh -b` без повторного ввода адресов!

---

## 11. Apple AirPlay 2: Нативная интеграция

Комплекс включает полностью независимый, нативный стек **Apple AirPlay 2** с поддержкой:
* **PTP синхронизации (IEEE 1588 / NQPTP):** Точная синхронизация тактовых частот до микросекунд для мультирумного воспроизведения совместно с другими устройствами Apple (HomePod, Apple TV, Mac).
* **Многопоточности и буферизованного аудио (Buffered Audio):** Бесшовное воспроизведение тяжелых аудиопотоков без заиканий и рассинхрона видео.
* **Нативного Android NSD (Network Service Discovery):** Фоновый Java-сервис объявляет колонку в mDNS локальной сети (`Яндекс станция Макс` как `_airplay._tcp` и `_raop._tcp`).
* **Двухстороннего моста громкости (Volume Bridge):** Изменение громкости на iPhone/iPad/Mac немедленно меняет системную громкость Android TV Станции и наоборот.
* **Приоритета голоса:** При обращении к Алисе воспроизведение AirPlay плавно приглушается.

### Управление AirPlay 2:
```bash
# Статус сервисов (supervisor, nqptp, shairport):
python3 airplay2/tools/airplayctl.py status --root su --yes

# Развертывание / обновление стека:
./scripts/update.sh --airplay

# Локальная проверка видимости в mDNS с Mac:
dns-sd -B _airplay._tcp local
```

Подробная документация по архитектуре, сборке и устранению неполадок доступна в [AIRPLAY2.md](AIRPLAY2.md).

---

## 12. Однокнопочный переключатель потоков (`station-stream`)

Утилита установлена в `/usr/local/bin/station-stream` на сервере:

### 1. Проверить текущий статус:
```bash
station-stream status <STATION_IP>
```
Выведет активные параметры `uniProxyUrl`, `uniProxyQuicUrl` и текущее подключение к порту 8443.

### 2. Переключить на Quasar Bridge:
```bash
station-stream bridge <STATION_IP> <SERVER_IP>
```
* Переписывает `uniProxyUrl = "ws://<SERVER_IP>:8443/uni.ws"`.
* Очищает `uniProxyQuicUrl` (блокирует UDP-обход).
* Корректирует `user_config.dat` с сохранением байтового выравнивания.
* Мягко перезапускает процесс `com.yandex.io.sdk`.

### 3. Вернуть на официальный Яндекс:
```bash
station-stream yandex <STATION_IP>
```
Мгновенно восстанавливает `wss://uniproxy.alice.yandex.net/uni.ws` и оригинальные настройки.

---

## 13. Веб-панель управления (`station-panel`)

Автономная веб-панель на Go работает прямо на станции и управляет всеми новыми сервисами.

* **URL:** `http://<STATION_IP>:8080`
* **Логин:** `admin`
* **Пароль по умолчанию:** `alisa` (задаётся в `station-panel/main.go`; смените его в разделе «Система → Пароль веб-панели» после первого входа)
* **Сессии:** cookie на 24 часа, с галочкой «Запомнить меня на этом устройстве» — 180 дней; хранятся в `/data/station-panel/sessions.json`. Для `curl` также поддерживается HTTP Basic (`admin:<password>`).
* **Файлы:** исходники и готовый бинарник — в `station-panel/`, скрипт запуска — `station-panel/start-panel.sh`, данные — `/data/station-panel/` (`config.json`, `sessions.json`, `weather.json`, `weather_location.json`, `led_auto`), лог — `/data/station-panel/panel.log`.
* **Темы оформления:** в шапке панели есть переключатель **«Тема: авто / светлая / тёмная»**. Режим **авто** следует `prefers-color-scheme` браузера/ОС и реагирует на смену системной темы на лету; ручной выбор сохраняется в `localStorage` (`station-theme`) и применяется до отрисовки страницы, без мигания. Графики метрик и АЧХ перерисовываются под выбранную тему.

### Сборка и установка

```bash
cd station-panel
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o station-panel-arm64 .

scp -P 2222 station-panel-arm64 root@<STATION_IP>:/odm/bin/station-panel
scp -P 2222 start-panel.sh root@<STATION_IP>:/odm/bin/start-panel.sh
ssh -p 2222 root@<STATION_IP> 'chmod 755 /odm/bin/station-panel /odm/bin/start-panel.sh && mkdir -p /data/station-panel'
```

`/odm/bin/start-dropbear.sh` запускает `/odm/bin/start-panel.sh` при загрузке. Панель не содержит реальных паролей, API-ключей или сертификатов: `config.json` создаётся на устройстве при первом запуске (в нём хранится пароль панели и сгенерированный `router_token` для переключения режима fakequasar на роутере — не коммитьте его).

### Разделы и API

| Раздел | Назначение | API |
|---|---|---|
| **Обзор / Ресурсы** | Прошивка, SELinux, uptime, порты, память, `/data`, статус моста/OTA, графики CPU/RAM/температуры за 5 минут; карточка **«Сейчас играет»** | `GET /api/status`, `GET /api/metrics`, `GET /api/player` |
| **Сейчас играет / плеер** | Активный медиаплеер из `dumpsys media_session` + `now_playing`: приложение-источник, название, исполнитель, альбом, крупная обложка трека, состояние, позиция/длительность, прогресс; адаптивная карточка для телефона (крупная обложка, под ней текст и бейджи); управление Play/Pause, Prev/Next, Stop, перемотка ±10/30 с, громкость музыки; для Trendy — прямые broadcast-команды и точная перемотка, для остальных — системные медиа-клавиши (перемотка шагами по 10 с); в «Пульте» добавлена кнопка Stop | `GET/POST /api/player` (`action`: `play`, `pause`, `play_pause`, `prev`, `next`, `stop`, `seek`, `seek_by`, `volume`, `refresh`) |
| **Мелодия таймера** | Выбор штатной мелодии, 5 встроенных вариантов или загрузка своего аудиофайла (WAV/MP3/OGG/OPUS/M4A до 10 МБ); прослушивание в браузере; применяется к следующему звонку таймера/будильника штатной Алисы | `GET/POST /api/timer-sound`, `POST /api/timer-sound/upload`, `GET /api/timer-sound/preview?id=...` |
| **Пульт** | D-pad, OK/Back/Home/Menu, громкость/mute, Play/Pause, перемотка, запуск SmartTube/Zona/LazyMedia/LAMPA/настроек, клавиатура | `POST /api/key`, `GET /api/apps`, `POST /api/app` |
| **Пульт Bluetooth** | Статус адаптера/моста/пульта, заряд пульта, подключение/переподключение, запуск/остановка моста, редактор карты кнопок, журнал | `GET/POST /api/blehid` (`connect`, `start`, `stop`, `save_mapping`) |
| **Приложения** | Список пакетов, запуск/остановка/удаление, загрузка и установка APK | `GET /api/apps`, `POST /api/app`, `POST /api/apps/install` |
| **Поток** | Статус `com.yandex.io.sdk` и переключение Bridge ↔ Яндекс через admin-API fakequasar на роутере | `GET/POST /api/stream` |
| **LED-экран** | Статус ledd/часов/VU/матрицы/кольца, таймера Алисы (`timerActive`, `timerRinging`, `timerRemSec`, `timerTotalSec`), режимы часов и анимаций, периодический показ анимированной погоды (вкл/выкл, период 1/5/10 мин, длительность в секундах), выбор города для часов «Погода» (автоопределение по IP или вручную / произвольный город), выбор «Анимации» / «Штатная Алиса», выбор стиля визуализации музыки (`bars` / `dots` / `mirror` / `wave` / `charlotte`), переключатель «Название трека и эквалайзер при воспроизведении Яндекс Музыки», яркость матрицы и кольца, бегущий текст, вспышки, запуск/остановка службы | `GET/POST /api/ledd`, `GET/POST /api/display`, `GET/POST /api/led`, `GET/POST /api/weather` |
| **Система** | Автояркость LED по датчику освещённости (`ltr308als01`), ручная яркость, смена пароля, перезапуск моста/MediaDaemon, перезагрузка | `GET/POST /api/led`, `POST /api/password`, `POST /api/restart`, `POST /api/reboot` |
| **Звук через HDMI** | Включение/выключение вывода звука на HDMI с сохранением состояния | `GET/POST /api/hdmi` |
| **Коррекция звука** | Статус/режим/цель/headroom SY6045S, пресеты, калибровка по 7 микрофонам, сброс к стоку, график АЧХ | `GET/POST /api/roomcal` |
| **LLM и API** | Два блока (`llm.json`): выбор провайдера (OpenCode Go / Gemini / Gemini-прокси :20128 / OpenAI / xAI / DeepSeek / OpenRouter / Ollama / LM Studio / другой), URL/модель/тип API/ключ/лимиты/`chat_parameters`, проверка подключения (chat_completions и responses), сохранение с перезапуском моста | `GET/POST /api/config`, `POST /api/config/save`, `POST /api/llm/test` |
| **Конфиг моста / Промпты** | Редактирование `config.json`, `podskazhi.txt`, `slysh.txt` с валидацией и бэкапами | `GET/POST /api/config/save`, `POST /api/prompts/save` |
| **Логи** | `bridge.log`, `conversations.jsonl`, `autostart.log`, `logcat` | `GET /api/logs` |

### Плеер и API `/api/player`

Карточка **«Сейчас играет»** в разделе «Обзор» автоматически опрашивает `GET /api/player` (раз в 2 с, только пока открыт обзор) и показывает обложку, источник, название, исполнителя, альбом, состояние, позицию/длительность, прогресс-бар и громкость музыки. Обложка выводится крупно по центру (до 300×300 px, на телефоне — по ширине карточки), а под ней располагаются название, исполнитель, бейджи источника/состояния и элементы управления; длинные названия переносятся по словам, а не по одной букве. Источник выбирается из `dumpsys media_session`: приоритет у пакета из блока `Audio playback (lastly played comes first)`, затем у играющей/буферизующей сессии, медиа-кнопки и паузы; пустые Bluetooth-сессии (`state=null`) игнорируются. Для Яндекса (`com.yandex.io.sdk`) пустые metadata дополняются из `/data/adb/ledd/now_playing`, `/data/adb/ledd/now_playing_duration` и `/data/adb/ledd/now_playing_cover` (файлы пишет Quasar Bridge), для Trendy — из `/data/data/com.promodj.trendy/files/playback.json` (поля `coverLarge`/`cover`) при пустых metadata. Обложка передаётся в ответе как `coverUrl`: принимаются только `http(s)`-адреса, протокол-относительные `//...` и пути без схемы (например, Яндекс отдаёт `avatars.yandex.net/.../%%`) дополняются до `https://`, а шаблон размера `%%` заменяется на `400x400`. При отсутствии или ошибке загрузки показывается заглушка с нотой. Позиция играющей сессии экстраполируется по `speed` и времени с момента `updated` (elapsedRealtime), поэтому прогресс не «замирает» между опросами.

`POST /api/player` принимает JSON: `{"action":"seek_by","offsetMs":-10000}`, `{"action":"seek","positionMs":60000}`, `{"action":"volume","level":40}`; действия `play`, `pause`, `play_pause`, `prev`, `next`, `stop`, `refresh` дополнительных полей не требуют. Ответ — обновлённый статус плеера (как у `GET`). Для Trendy команды идут через `am broadcast` в `VoiceCommandReceiver` (`TOGGLE`/`PAUSE`/`RESUME`/`NEXT`/`PREV`/`STOP`/`SEEK --ei seek_ms`), для остальных приложений — через `input keyevent` (85 — play/pause и возобновление, 127 — пауза, 86 — стоп, 87/88 — треки, 89/90 — перемотка ±10 с; для `play` из паузы используется 85, потому что Яндекс Музыка игнорирует `KEYCODE_MEDIA_PLAY` 126). Абсолютная перемотка для таких приложений приблизительная, шагами по 10 с. Громкость читается из `dumpsys audio` (быстро, без запуска Java на каждом опросе), а меняется через `media volume --stream 3 --set <0..100>`.

### Мелодия таймера и будильника

В разделе «LED-экран → Мелодия таймера и будильника» можно выбрать штатную мелодию, один из **5 встроенных вариантов** («Рассвет», «Колокольчики», «Цифровой сигнал», «Энергичный пульс», «Космос») или загрузить свой файл. Все готовые мелодии синтезируются панелью на лету как WAV PCM 44.1 кГц/16 бит моно; в браузере каждую можно прослушать кнопкой `▶`. Свой файл принимается multipart-запросом в поле `file` (WAV, MP3, OGG/OPUS или M4A/AAC, до 10 МБ; формат проверяется по содержимому, а не только по расширению).

Штатный `com.yandex.io.sdk` проигрывает таймер из `/data/data/com.yandex.io.sdk/files/system/sounds/common/timer.wav`; панель атомарно заменяет этот файл, сохраняя владельца `u0_a16:u0_a16` и режим `0600`, поэтому приложение может читать его как раньше. Оригинал при первом запуске сохраняется в `/data/station-panel/timer_sound_standard.wav`, загруженный пользователем файл — в `/data/station-panel/timer_sound_custom.bin`, выбор и имя файла — в `/data/station-panel/timer_sound.json`. Выбранная мелодия применяется к следующему звонку таймера или будильника (текущий звонок не прерывается) и восстанавливается после перезапуска панели. API: `GET /api/timer-sound` (текущий выбор, список мелодий, сведения о своём файле), `POST /api/timer-sound` (`{"action":"standard"}`, `{"action":"preset","id":"dawn"}`, `{"action":"custom"}`), `POST /api/timer-sound/upload` и `GET /api/timer-sound/preview?id=standard|preset:<id>|custom`.

Дополнительно: `POST /api/login`, `POST /api/logout`, `GET /api/session`. Панель также обновляет погоду для LED-часов «Погода» (основной источник — Open-Meteo, запасной — yr.no / MET Norway; кэш `/data/station-panel/weather.json`, настройки города в `/data/station-panel/weather_location.json`) и следит за `bridge.log`, передавая фазы голоса штатной Алисы в `station-ledd` (`alice_state.go`). Веб-раздел ассистента Charlotte в панель не входит.

---

## 14. LED-экран, кольцо и анимации (`station-ledd`)

> **Источник анимации Шарлотты:** чиби-анимации и связанные LED-рендеры (`station-ledd`) взяты из открытого проекта **[lumen-rsg/station-unbounded](https://github.com/lumen-rsg/station-unbounded)**. Автор проекта — **lumina labs** ([@lumen-rsg](https://github.com/lumen-rsg)). Спасибо автору за исходную реализацию LED-демона и анимаций Шарлотты; в этом репозитории она адаптирована под станцию Max без установки отдельного ассистента.

`station-ledd` — статический ARM64-демон (C, musl), который полностью управляет LED-экранном станции:

* `/dev/graphics/fb4` — матрица 25×16;
* `/dev/graphics/fb5` — 72-светодиодное кольцо (`led_ring_fb`);
* датчик освещённости LTR-308ALS (`/sys/bus/iio/devices/iio:device0/in_intensity_input`) — автояркость матрицы и кольца;
* ALSA loopback (`/dev/snd/pcmC1D1c`) — VU-метр (активируется только при реальном звуке);
* `/dev/input/event2` (`rotary-volume`) — колесо громкости в LED-режиме;
* HTTP-управление на `127.0.0.1:8766` (`/status`, `/control`).

### Режимы

* **Часы:** классические, аквариум, перекидные (`flip`), погода (данные отправляет панель).
  * **Анимированная погода:** при выводе температуры `station-ledd` рисует анимированную сцену по коду WMO — вращающиеся лучи и пульсацию солнца, дрейфующую луну с мерцающими звёздами, наплывающее облако с солнечными лучами, плывущие облака и ветер при пасмурной погоде, падающие капли дождя/мороси, снежинки с покачиванием, туман с движущимися полосами и грозу с дождём и вспышками молнии. Температура рисуется поверх анимации и остаётся читаемой.
  * **Периодический показ погоды вместо часов:** в панели «LED-экран → Режим часов» есть галочка **«Периодически показывать анимированную погоду вместо выбранных часов»**, выбор периода **1 минута / 5 минут / 10 минут** и поле **«Длительность показа» в секундах** (по умолчанию 15 с). Выбранные часы работают как обычно, а в конце каждого периода на заданное время скрываются и показывается анимированная погода, затем часы возвращаются. Работает, когда не играет музыка/визуализатор и не активна голосовая анимация «Слушает/Говорит». Ручной показ по `weatherPeek` сохранён. Настройки хранятся в `/data/adb/ledd/{weather_periodic,weather_period,weather_duration}`, доступны в `/status` как `weatherPeriodic`, `weatherPeriodSec`, `weatherDurationSec` и меняются через `POST /control` / `/api/ledd`. В самом режиме часов «Погода» анимированная погода показывается постоянно (когда не играет музыка/визуализатор).
  * Для часов «Погода» в панели «LED-экран → Погода для режима часов» можно включить **автоопределение города по IP** (ipwho.is, резервный ipapi.co; результат кэшируется в `weather_location.json` и обновляется раз в 6 часов) или выбрать город вручную из списка (57 городов, включая Москву, Санкт-Петербург, Екатеринбург, Казань, Новосибирск и др.) либо ввести любой другой город — он геокодируется через Open-Meteo Geocoding API. Выбор сохраняется после перезагрузки, погода сразу перезапрашивается и отправляется в `station-ledd` (`GET/POST /api/weather`).
  * **Источники погоды:** основной — **Open-Meteo** (`api.open-meteo.com`); если он недоступен, timeout или вернул ошибку — автоматически используется запасной **yr.no** (MET Norway): `https://www.yr.no/api/v0/locations/<lat>,<lon>/forecast/currenthour`, код `symbol_code` переводится в WMO-коды для анимаций `station-ledd`. Выбранный источник сохраняется в `weather.json` и показывается в панели (`source`: `open-meteo` или `yr.no`). Оба сервиса работают без API-токена.
* **Анимации:** «Анимации» (внутреннее значение `charlotte`, чиби «слушает / думает / говорит», громкость, Bluetooth, калибровка) и «Штатная Алиса» (`alice`). Внутренние имена `charlotte` оставлены для совместимости с `display_mode`, `clock_mode`, `alice_state`; отдельное приложение-ассистент для анимаций не требуется.
* **Дополнительно:** бегущий текст, уведомления, вспышки кольца, демо-режимы, ручная/автояркость.
* **Режим визуализатора (воспроизведение музыки, включая Trendy и Яндекс Музыку):** сверху — бегущее название трека/исполнителя на всю ширину матрицы (25 px), ниже — графический эквалайзер. Часы в этом режиме не отображаются; они остаются в обычном режиме часов (и в выбранном оформлении классика/аквариум/перекидные/погода).
  * **5 стилей визуализации** (выбираются в панели «LED-экран → Визуализация музыки», `POST /api/ledd {"visualizerMode":"..."}`, файл `/data/adb/ledd/vis_mode`, по умолчанию `bars`):
    * `bars` **«Столбики»** — классический 25-полосный вертикальный эквалайзер с удерживаемыми пиками (исходный стиль из `station-unbounded`);
    * `dots` **«Точки»** — 8-полосная LED-сетка из дискретных точек, как в винтажных графических эквалайзерах;
    * `mirror` **«Зеркало»** — симметричный спектр «крыльями» от центра (басы в центре, высокие частоты по краям);
    * `wave` **«Волна»** — плавная светящаяся спектральная кривая с мягкой заливкой и мерцающими пиками;
    * `charlotte` **«Шарлотта танцует»** — полноэкранная чиби-Шарлотта танцует под музыку: темп, прыжки, наклоны, липсинк и улыбка зависят от громкости басов/середины/высоких частот, по бокам пульсирует спектр. Название трека в этом режиме не выводится (оно видно в остальных стилях и в панели).
  * В `station-unbounded` на момент проверки был только один базовый вариант (25-полосные столбики + бегущая строка), поэтому остальные стили реализованы в `station-ledd` на основе классических типов графических эквалайзеров (bars / dots / mirror / wave) и существующей чиби-анимации Шарлотты.
  * Для **Яндекс Музыки** (`com.yandex.io.sdk`/`com.yandex.tv.music`) станция не отдаёт title/artist в `MediaSession`, поэтому Quasar Bridge пишет строку `Название - Исполнитель` из `audio_play.metadata.title/subtitle` в `/data/adb/ledd/now_playing`; `station-ledd` читает её как fallback, а эквалайзер идёт из ALSA loopback.
  * В панели «LED-экран → Яндекс Музыка» есть переключатель **«Название трека и эквалайзер при воспроизведении Яндекс Музыки»** (`/api/ledd` → `{"yandexVis":true|false}`, файл `/data/adb/ledd/yandex_vis`, по умолчанию включён). При выключении во время Яндекс Музыки остаются часы; Trendy и другие плееры продолжают работать как раньше.

### Установка

```bash
# Сборка (нужен zig с поддержкой aarch64-linux-musl):
cd station-ledd && ./build.sh

# Бинарник и post-boot скрипт:
scp -P 2222 station-ledd root@<STATION_IP>:/data/adb/bin/station-ledd
scp -P 2222 10-ledd.sh root@<STATION_IP>:/data/adb/post-boot.d/10-ledd.sh
```

`10-ledd.sh` читает `/data/adb/ledd/display_mode`:

* `charlotte` (по умолчанию) — проверяет и запускает `station-ledd`, выставляет `fb4`/`fb5` `0660` и backlight `0644`;
* `alice` — останавливает `station-ledd`, возвращает `fb4`/`fb5` `0660`, backlight `0666`, экран ведёт штатная Алиса.

Переключение также доступно через панель (`POST /api/display {"mode":"charlotte"|"alice"}`, вкладка «LED-экран»). В режиме `alice` запуск/перезапуск `station-ledd` из панели заблокирован. Состояние: `/data/adb/ledd/{display_mode,clock_mode,vis_mode,yandex_vis,weather_periodic,weather_period,weather_duration,brightness,ledd.pid,ledd.log}`.

### Голосовые анимации без ассистента

`station-panel` читает `bridge.log` и пишет `/data/adb/ledd/alice_state` (`STATE expiry_epoch_ms`):

* `VoiceInput` → `LISTENING`;
* `native_asr_final` / `native_route_decision` → `CONNECTING`;
* `AliceResponse` / `DeferredAliceResponse` / `TtsSpeak` / серверные `opaque`-кадры → `SPEAKING`;
* `native_audio_play_seen` (музыка/радио) и `native_playback_status finished_reported=true` → `IDLE`.

`station-ledd` опрашивает файл каждые 150 мс и показывает соответствующую чиби-анимацию поверх выбранного режима часов/кольца. Есть TTL на случай пропавшего события; состояние доступно в `/api/status` как `alice_anim_state`.

### Таймер и будильник штатной Алисы на встроенном дисплее

В режиме «Анимации» (`display_mode=charlotte`) `station-ledd` раз в цикл (~1 с) читает `/data/data/com.yandex.io.sdk/files/data/alarms.dat` — небольшой protobuf, в который штатный `com.yandex.io.sdk` атомарно пишет активные таймеры (id, время старта в epoch-секундах и длительность). Файл принадлежит `u0_a16` с режимом `0600`, но `station-ledd` запущен от root и успевает прочитать его без изменения прав. Это работает и без установленного ассистента Charlotte, и без перехвата голосовых директив в Quasar Bridge.

* Пока таймер активен, на матрице 25×16 отображается обратный отсчёт `MM:SS` (для интервалов ≥ 1 часа — `HH:MM`) с мигающим двоеточием, полосой прогресса в нижних двух строках и прогрессом на RGB-кольце; отсчёт виден **всё время работы таймера**, а не только последние 60 секунд или короткий `timerPeek`, и имеет приоритет над часами, погодой, визуализатором музыки и чиби-анимацией.
* Когда время вышло, но штатное приложение ещё проигрывает сигнал (запись ещё не удалена из `alarms.dat`), выводится анимированный колокольчик `00:00` с бегущей волной; после остановки/отмены таймера файл очищается, и экран плавно возвращается к выбранным часам/анимации. Если в файле несколько таймеров, показывается ближайший по времени, а звонящий имеет приоритет над отсчитываемым.
* Если файл отсутствует или пуст, таймер не показывается; повреждённый/частично записанный protobuf игнорируется до следующего успешного чтения. Внешние команды `POST /control` с полями `timerActive`, `timerSec`, `timerTotalSec`, `timerKind`, `timerRinging`, `timerPeek` по-прежнему поддерживаются (например, для пользовательских интеграций) и при наличии файла уступают ему управление.
* В `GET /status` (и, соответственно, в `GET /api/ledd`) добавлены поля `timerActive`, `timerRinging`, `timerKind`, `timerRemSec`, `timerTotalSec`; переходы `active → ringing → cleared` пишутся в `ledd.log` одной строкой `alice timer -> ...` без спама каждую секунду.
* В режиме «Штатная Алиса» (`display_mode=alice`) `station-ledd` остановлен, и таймер на LED-экран выводит само штатное приложение.
* Мелодию звонка таймера/будильника можно выбрать в панели («LED-экран → Мелодия таймера и будильника»): штатная, 5 встроенных вариантов или свой файл (см. раздел 13).

### Колесо громкости

В режиме «Анимации» (fb4/fb5 заняты ledd) штатный `com.yandex.io.sdk` не открывает `/dev/input/event2`, поэтому ledd эксклюзивно захватывает колесо (`EVIOCGRAB`), обрабатывает `KEY_PAGEUP`/`KEY_PAGEDOWN` (5% на щелчок, 20 шагов) и меняет `STREAM_MUSIC`, обновляя индикатор громкости. В режиме «Штатная Алиса» ledd остановлен, и колесо обрабатывает штатный IO SDK. Потоки верхней кнопки и mute не перехватываются.

**Фильтр временной громкости Алисы:** при ответе штатный `com.yandex.tv.services.platform` (SmartVolume/TTS) может временно менять системный `STREAM_MUSIC` (например, `50 → 30 → 50`). `vol_thread` в `station-ledd` откладывает такие внешние изменения на время состояний `CONNECTING`/`SPEAKING`, а после ответа ждёт 1 секунду стабилизации: если значение вернулось к прежнему уровню, HUD/анимация громкости не показывается; если пользователь действительно изменил громкость (голосом, пультом или из панели), новый уровень применяется и отображается. Шкала LED-индикатора — 0–20 (шаг 5% Android), что просто соответствует шкале Алисы 0–10 с более мелкой градацией (`10/20 = 5/10`, `6/20 = 3/10`), а не является причиной скачков.

---

## 15. Патч `ServicesIosdk` и громкость в LED-режиме

### Причина

При закрытых `fb4`/`fb5` (`0600`) штатный плагин `Yandexstation2Plugin::attachToCore` падал на `framebuffer_led_controller.cpp: cannot open device '/dev/graphics/fb5': Permission denied`. Вместе с LED-плагином не регистрировалась `VolumeCapability`/`YandexStationMaxVolumeManager`: локальный Glagol отдавал громкость 0, Home Assistant не видел изменений колеса, `setVolume` возвращал ошибку.

### Решение

`station-ledd/patch-servicesiosdk.py` создаёт копию стокового `ServicesIosdk.apk`, не меняя системный APK. В `lib/arm64-v8a/libquasar_daemons.so` (запись `STORED` в zip) меняется одна инструкция по VA `0x458c900` в `FramebufferLedController::initFramebuffer`:

```
mov w4, #1      (MAP_SHARED)
mov w4, #0x22   (MAP_PRIVATE | MAP_ANONYMOUS)
```

CRC32 записи в zip обновляется. Процесс по-прежнему открывает `fb4`/`fb5` и инициализирует плагин (объём, отчёт в облако, Glagol), но его LED-mmap уходит в приватную анонимную память и не конфликтует с `station-ledd`.

```bash
# На станции: копируем СТОКОВЫЙ APK во временный файл и патчим:
cp /system/priv-app/ServicesIosdk/ServicesIosdk.apk /data/local/tmp/ServicesIosdk.stock.apk
python3 patch-servicesiosdk.py /data/local/tmp/ServicesIosdk.stock.apk /data/adb/ServicesIosdk.patched.apk
# Установка boot-хука:
scp -P 2222 05-sdk-patch.sh root@<STATION_IP>:/data/adb/post-boot.d/05-sdk-patch.sh
```

`05-sdk-patch.sh` вызывается из `start-dropbear.sh` (раздел 8a). В LED-режиме он:

* делает `chmod 660` на `fb4`/`fb5` и `chmod 644` на `/sys/class/backlight/fb4|fb5/brightness`;
* bind-mount'ит `/data/adb/ServicesIosdk.patched.apk` поверх `/system/priv-app/ServicesIosdk/ServicesIosdk.apk` (если ещё не смонтирован);
* перезапускает `com.yandex.io.sdk` (с ожиданием PID).

В режиме `alice` — отмонтирует патч и возвращает backlight `0666`. Журнал: `/data/adb/ledd/mode-boot.log`. Сам патченый APK и стоковый APK в репозиторий не входят; скрипт проверяет ожидаемую инструкцию и прерывается на неподходящей сборке. После установки проверьте `Yandexstation2Plugin::attachToCore done`, изменение громкости колесом (`onVolumeChanged`/`platformVolume`) и `dumpsys audio`.

---

## 16. Bluetooth-пульт Xiaomi RC (BLE-HID)

Штатный Android-стек станции не смог завершить сопряжение Xiaomi RC (SMP pairing), поэтому реализован собственный GATT-мост без bonding.

* **Исходник/сборка:** `station-blehid/BleHidDaemon.java`, готовый DEX — `station-blehid/blehiddaemon.dex`.
* **Установка:** DEX в `/data/adb/bin/blehid.dex`, скрипт — `/data/adb/bin/start-blehid.sh` (запускается из `start-dropbear.sh`, раздел 11).
* **Файлы состояния:** `/data/adb/blehid.pid`, `blehid.log`, `blehid.state`, `blehid-map.json`, `blehid.battery`.

Как работает:

* сканирует BLE с фильтром по HID-сервису `00001812-...`/имени `Xiaomi RC`, подключается по GATT и подписывается на HID Report characteristics;
* разбирает 16-битные Consumer-коды и инжектирует `KeyEvent` через `InputManager.injectInputEvent` (быстрее, чем `/system/bin/input`), запрашивает `requestConnectionPriority(HIGH)`;
* подавляет окно сопряжения, отключая через `pm disable --user 0` компоненты `com.android.tv.settings/.accessories.BluetoothPairingDialog` и `.BluetoothPairingRequest` (мост работает без bonding);
* читает Battery Level `0x2A19`, подписывается на уведомления (CCCD), атомарно пишет процент в `/data/adb/blehid.battery` и логирует `BATTERY N%`; панель показывает карточку «Заряд пульта» (поле `battery` в `/api/blehid`, `-1` если данных нет);
* `scanWatchdog` каждые 60 секунд перезапускает `stopScan()/startScan()`, если сканирование активно, но GATT не подключён — это лечит потерю результатов BLE-скана Android TV после долгого простоя.

Карта кнопок по умолчанию — 23 HID-кода (OK/стрелки/Back/Home/Menu/громкость/Mute/Play-Pause/Next-Prev/Stop/Play/Pause/Голос); редактируется в панели («Пульт Bluetooth → Назначение кнопок», `POST /api/blehid {"action":"save_mapping","mapping":{...}}`) с горячей перезагрузкой каждые 2 секунды. Для переподключения пульта нажмите любую кнопку (переведите пульт в активный режим). Сборка DEX: скомпилируйте `BleHidDaemon.java` против `android.jar` (API 28) и сконвертируйте `d8 --min-api 28`; готовый dex приложен.

---

## 17. Общий микрофон (`station-audio-share`)

### Проблема

Стоковый HAL открывает эксклюзивные capture-PCM (`card0/dev0` TDM-B, `card1/dev0` Loopback, `card0/dev1` PDM), поэтому второй `AudioRecord` (например, локальное приложение) не может одновременно слушать микрофон.

### Решение

* `station-audio-share/pdm_shim.c` + `libpdm_shim.so` — ARM32-библиотека, подгружаемая через `LD_PRELOAD` в HAL: открывает реальные PCM один раз, связывает их (`pcm_link`) и запускает один pump-поток, раздающий кадры через кольцевые буферы всем потребителям.
* `audio_policy_configuration.xml` — модифицированная политика: для `built-in mic` разрешены 2 активных capture-потока (`maxActiveCount="2" maxOpenCount="0"`).
* `audio_hal_wrap.sh` — `export LD_PRELOAD=/odm/lib/libpdm_shim.so; exec /odm/bin/audio_hal_real "$@"`.
* `audio-share-init.sh` — при загрузке (вызывается из `start-dropbear.sh`) делает bind-mount политики на `/vendor/etc/audio_policy_configuration.xml`, wrapper — на `/vendor/bin/hw/android.hardware.audio@2.0-service`, при необходимости перезапускает `audioserver`; лог `/data/local/tmp/audio-share-init.log`.

### Установка

```bash
scp -P 2222 station-audio-share/libpdm_shim.so root@<STATION_IP>:/odm/lib/libpdm_shim.so
scp -P 2222 station-audio-share/audio_hal_wrap.sh root@<STATION_IP>:/odm/bin/audio_hal_wrap.sh
scp -P 2222 station-audio-share/audio-share-init.sh root@<STATION_IP>:/odm/bin/audio-share-init.sh
scp -P 2222 station-audio-share/audio_policy_configuration.xml root@<STATION_IP>:/odm/etc/audio_policy_configuration.xml
# оригинальный HAL-бинарник предварительно копируется в /odm/bin/audio_hal_real
```

16-канальная раскладка: микрофоны находятся в каналах **3..10** (`micChannelMask=0x07F8`), каналы 12..14 — аппаратная петля/референс громкости. Локальным клиентам доступны референсные каналы для защиты от ложного срабатывания, когда станция сама играет. Аппаратная кнопка mute на корпусе (красная) физически обнуляет PDM — для работы микрофона она должна быть во включённом положении. Проверка: после холодной загрузки оба `AudioRecord` одновременно активны на `AUDIO_DEVICE_IN_BUILTIN_MIC`.

---

## 18. HDMI-звук (`station-hdmi`)

* **Файлы:** `station-hdmi/HdmiCtl.java`, `station-hdmi/hdmictl.dex`.
* **Установка:** `/data/adb/bin/hdmictl.dex` (запускается панелью через `toybox runcon u:r:system_app:s0 app_process /system/bin HdmiCtl on|off`).
* **Что делает:** выставляет `persist.vendor.audio_sink.hdmi=true|false` и вызывает `AudioManager.setWiredDeviceConnectionState(AUDIO_DEVICE_OUT_HDMI=1024, AVAILABLE|UNAVAILABLE, "", "hdmi")` — те же вызовы, что делает штатный `SystemExtensionService.HdmiAudio`.
* **API панели:** `GET /api/hdmi` → `{enabled, connected}`; `POST /api/hdmi {"enabled":true|false}` (или `{"action":"on"|"off"}`). `connected` читается из `/sys/class/switch/hdmi/state`.
* **Восстановление:** при старте панели `hdmiRestoreOnStart` повторно применяет сохранённый `true`, так как штатный сервис Яндекса сбрасывает HDMI-устройство при загрузке.

---

## 19. Коррекция звука SY6045S (`station-roomcal`)

Утилита для аппаратных 7-полосных эквалайзеров усилителей Silergy SY6045S (I2C) с сохранением состояния в `/data/adb/roomcal/state.json`.

* **Файлы:** `station-roomcal/station_roomcal.c`, статический ARM64-бинарник `station_roomcal`, `sweepplayer/SweepPlayer.java` + `sweepplayer.dex`, post-boot `20-roomcal.sh`.
* **Установка:** `/data/adb/bin/station-roomcal`, `/data/adb/bin/sweepplayer.dex`, `/data/adb/post-boot.d/20-roomcal.sh` (вызывает `--apply-saved`).

### CLI

| Команда | Назначение |
|---|---|
| `--status` | JSON-статус: `mode`, `enabled`, `target`, `headroom_db`, фильтры, наличие замера, кривые АЧХ |
| `--apply --mode stock\|calibrated\|wall\|corner\|desk\|custom [--enabled 0\|1] [--target balanced\|flat\|warm\|clear]` | Применить пресет/режим/цель к усилителям |
| `--apply-saved` | Применить сохранённые настройки (используется при загрузке) |
| `--reset` | Сброс к заводским настройкам |
| `--bypass` | Обход эквалайзера |
| `--verify-dsp` | Записать тестовые биквады в оба усилителя и вернуть исходные |
| `--capture-analyze [--target ...]` | Захват 7 микрофонов, деконволюция Farina-свипа 35 Гц–16 кГц, расчёт 7-полосного EQ, headroom и сохранение |
| `--analyze <file> [--target ...]` | Анализ сохранённого замера |

Цели (`--target`): `balanced`, `flat`, `warm`, `clear`. Режимы: `stock`, `calibrated`, `wall`, `corner`, `desk`, `custom`.

### Калибровка из веб-панели

`GET/POST /api/roomcal`: `{"action":"calibrate","target":"balanced|flat|warm|clear"}`, `{"action":"apply",...}`, `{"action":"reset"}`, `{"action":"status"}`. При калибровке панель:

1. применяет bypass (`--apply --enabled 0`);
2. освобождает `/dev/snd/pcmC0D1c` (перезапускает `com.yandex.io.sdk`, ждёт освобождения PDM);
3. запускает `station-roomcal --capture-analyze --target ...` и синхронно проигрывает sweep через `AudioTrack` (`sweepplayer.dex`);
4. при ошибке восстанавливает state/measurement из резервной копии и применяет `--apply-saved`.

Проверено: полная калибровка через API ~12 секунд, 7 активных микрофонов, SNR ~38 дБ, headroom ~−5.6 дБ. Важно: `--capture-analyze` требует свободный PDM; вручную его можно запускать только при остановленном голосовом захвате.

---

## 20. Дополнительные улучшения Quasar Bridge и сети

### LAMPA

* Команды: «открой лампу», «запусти лампу», «покажи лампу», «вруби LAMPA» и т.п.; «включи лампу» намеренно оставлена для умного дома Яндекса.
* В `configs/quasar-bridge/config.json` и `config.standalone.json` добавлены `lampa_package: top.rootu.lampa` и `lampa_activity: top.rootu.lampa/.MainActivity`; APK — `apps/lampa_v1.14.1.apk`.
* Установка: `./scripts/04_install_apps.sh <STATION_IP>` (ставит SmartTube, Zona, LazyMedia и LAMPA).

### OpenCode Go / OpenAI-совместимые заголовки

`quasar-bridge-patches/internal/llm/client.go` и `internal/bridge/llm_stream.go` добавляют `User-Agent: quasar-bridge/1.0`, а для хостов `opencode.ai` — детерминированный `x-opencode-session` (SHA-256 от API-ключа) и `chat_template_kwargs: {"enable_thinking": false}`. Для остальных OpenAI-совместимых провайдеров (Gemini, OpenAI, xAI, DeepSeek, OpenRouter, Ollama и т.д.) необязательные поля OpenCode не отправляются. Пример `llm.json` для OpenCode Go (ключ вставьте свой, не коммитьте):

```json
{
  "llm_base_url": "https://opencode.ai/inference/go/v1",
  "llm_model": "deepseek-v4.1-flash",
  "llm_api": "chat_completions",
  "llm_api_key": "YOUR_LLM_API_KEY",
  "llm_chat_parameters": {"reasoning_effort": "none"},
  "llm_max_output_tokens": 1000,
  "assistant_base_url": "https://opencode.ai/inference/go/v1",
  "assistant_model": "deepseek-v4.1-flash",
  "assistant_api": "chat_completions",
  "assistant_api_key": "YOUR_LLM_API_KEY",
  "assistant_chat_parameters": {"reasoning_effort": "none"},
  "assistant_max_output_tokens": 4096
}
```

`runtime.env` может содержать только `QUASAR_LLM_STREAM=0`. В панели ключ вводится в «LLM и API», там же кнопка «Проверить подключение» (использует те же заголовки).

### Адаптивный темп TTS

`internal/bridge/native.go` задерживает первые аудиокадры TTS до регистрации потока станцией: 1000 мс для первого `TtsSpeak` после (пере)подключения и 300 мс для последующих. В лог пишется `native_audio_paced` с фактической задержкой. Это устраняет `onStreamDataReceived stream not found` и `timeout` на коротких ответах.

### SoundCloud: транслитерация и защита от ложных подмен

В `internal/bridge/soundcloud.go` и `fkcensor.go`:

* фонетический консонантный ключ (`consonantKey` + `consonantKeysNear`, допуск одного отличия) сопоставляет русские транслитерации с латиницей (Майкл Джексон ↔ Michael Jackson, Триллер ↔ Thriller, Гомес ↔ Gomez);
* artist-only запросы принимаются, если все токены запроса совпали с исполнителем;
* если все токены запроса совпали (название и/или исполнитель), воспроизведение Яндекса больше не подменяется;
* плейлистные, жанровые и праздничные запросы («включи новогоднюю музыку», «включи музыку новогоднюю», «новогодние песни», «рождественскую музыку», «включи рок» и т.п.) не считаются mismatch: подборку ведёт Яндекс Музыка, и подмена на SoundCloud не срабатывает;
* перед подменой/запуском кандидаты SoundCloud проверяются через `resolveStream` (`playableTracks`, до 3 треков): неиграбельные/удалённые записи пропускаются (`soundcloud_candidate_unplayable`), при mismatch-подмене мост возвращает исходный ответ Яндекса, а при отказе — переходит к LLM/исходному ответу, не оставляя станцию в тишине;
* длинные кликбейт-заголовки штрафуются в скоринге, слова `от/feat/ft` игнорируются в музыкальных запросах;
* тесты — `internal/bridge/soundcloud_test.go`.

### Метаданные Яндекс Музыки и других плееров для LED-экрана

В `quasar-bridge-patches/internal/bridge/now_playing.go` добавлен разбор `audio_play` директив из ответов Алисы: из `metadata.title` и `metadata.subtitle` формируется строка `Название - Исполнитель` и атомарно пишется в `/data/adb/ledd/now_playing` (режим 0644), из `stream.duration_ms` — длительность трека в `/data/adb/ledd/now_playing_duration`, а из `metadata.art_image_url` — URL обложки в `/data/adb/ledd/now_playing_cover` (используются веб-панелью для прогресс-бара, перемотки и обложки). Это работает для обычных треков Яндекс Музыки, а также для локальных треков FkCensor/SoundCloud, которые мост запускает сам. При `clear_queue`/`audio_stop` файлы очищаются. `station-ledd` использует этот файл только когда активна медиасессия Яндекса с пустым `description` и включён переключатель `yandex_vis`; для Trendy и других приложений берётся их собственный `MediaSession` description. `GET /status` ledd теперь возвращает поля `yandexVis`, `mediaPlayingYandex`, `mediaPlayingOther` и актуальный `track`.

### Trendy: голосовое включение жанров и управление плеером

Приложение Trendy 1.9.1 (`https://github.com/kostya4000/Trendy`, APK в `apps/Trendy-1.9.1.apk`) получило экспортированный `VoiceCommandReceiver` и нормализатор жанров `VoiceGenres`:

- `PLAY_GENRE` (`--es genre ... --ei filter 2`) в фоне загружает ленту `PromoDjApi.fetch(genre, 2)` (треки/ремиксы), сохраняет `genre`/`filter` в prefs, кладёт список в `TrackCache` и запускает `PlayerService.play(..., 0)` — первый трек играет сразу;
- понимаются русские и английские названия/алиасы: `техно/techno`, `драм/drum/dnb/breaks → breaks_dnb`, `бас/басс/bass`, `транс`, `хаус/диско`, `хип-хоп/рэп/r&b/funk`, `поп/рок`, `EDM`, `эмбиент/джаз`, `экспериментал`, `хардкор`;
- транспортные команды (`NEXT`, `PREV`, `PAUSE`, `RESUME`, `TOGGLE`, `STOP`, `SEEK`) пересылаются уже работающему `PlayerService`.

В Quasar Bridge добавлен разбор фраз `тренды / trendy / промодж` + жанр (`TrendyGenreCommand`, файл `quasar-bridge-patches/internal/bridge/trendy.go`). Триггеры:

- **Включение жанра:** «Алиса, включи тренды техно», «включи тренды драм», «включи тренды басс», «включи техно в тренди», «тренды транса» и т.п. → `smarttube_controller` отправляет `am broadcast -n com.promodj.trendy/.VoiceCommandReceiver -a com.promodj.trendy.action.PLAY_GENRE --es genre <фраза> --ei filter 2`, отвечает «Включаю тренды: …» (или подсказкой, если жанр не распознан).
- **Управление при активной медиасессии Trendy:** «дальше / следующий» → `NEXT`, «назад / предыдущий» → `PREV`, «пауза» → `PAUSE`, «стоп / останови» → `STOP`, «продолжи / играй» → `RESUME`; для SmartTube/Zona/LazyMedia поведение осталось прежним.
- Пакет/приёмник можно переопределить в `smarttube.trendy_package` и `smarttube.trendy_receiver` (по умолчанию `com.promodj.trendy` и `com.promodj.trendy/.VoiceCommandReceiver`).

### Сеть и маршрутизация

YouTube и SoundCloud маршрутизируются через WireGuard-интерфейс (`Wireguard0`/`nwg0`) в awg-manager/NDMS (списки `YouTube` и `SoundCloud`), а `/etc/resolv.conf` станции указывает на DNS роутера (`nameserver <ROUTER_IP>`), чтобы Go-бинарники попадали в DNS-маршруты. Это инфраструктурная настройка роутера/станции, а не код репозитория; команды зависят от вашей прошивки роутера.

### Обновление Bridge

Исходники патчей лежат в `quasar-bridge-patches/` (`internal/bridge/*.go`, `internal/llm/*.go`, `cmd/quasar-bridge/*.go`). `scripts/05_deploy_bridge.sh` и `scripts/update.sh --bridge` копируют также `internal/llm`. Готовый ARM64-бинарник — `binaries/quasar-bridge-arm64`. Для сборки нужен Go-тулчейн, соответствующий `go.mod` актуального upstream `quasar-bridge` (используется `encoding/json/v2`).

---

## 21. Router Fakequasar (Go)

В каталоге `router-fakequasar/` — исходники и готовый ARM64-бинарник сервера для роутера (Keenetic/Entware):

* `/__fakequasar/health` — health-check;
* `GET /__fakequasar/mode` — текущий режим (`bridge` или `yandex`);
* `POST /__fakequasar/mode` с `X-Panel-Token: <mode_token>` — переключает sync-режим; веб-панель станции использует этот endpoint в разделе «Поток»;
* локальный sync для Max (`uniProxyUrl = ws://127.0.0.1:8443/uni.ws`), блокировка OTA-путей (`/ota/`, `/yandexstation_2/ota/`, `check_updates`, `allow_update`, `confirm_update`, `tv/api/v4/updates`), проксирование остальных запросов на реальный Яндекс;
* автоматические правила firewall/NAT для адреса `<ROUTER_IP>` на `br0` и исключение NAT для станции Max; при другой сети поправьте адреса в `main.go`;
* установка: `/opt/bin/fakequasar`, конфиги в `/opt/etc/fakequasar/`, init-скрипт `S99fakequasar` в `/opt/etc/init.d/` (подробности — в `router-fakequasar/README.md`).

**Не входит в репозиторий:** `fullchain.pem`, `quasar-all.key` (TLS-сертификат/ключ для `*.quasar.yandex.net`), `mode_token` и системный `ca-certificates.crt` (нужен для сборки из-за `//go:embed`, скопируйте его локально). Они исключены через `.gitignore`.

---

## 22. Экспериментальный `station-su` / overlay

Каталог `station-su/` содержит экспериментальный набор из `lumen-rsg/station-unbounded`: `su`/`sud`, `magic-mount`, `sys-overlay.sh` (подмена system/priv-app через overlay с bootloop-guard), `zz-sud.rc`, `overlay/hide_*.txt` и вспомогательные `30-account-sync.sh`/`40-smarthome.sh`.

В текущей конфигурации overlay **отключён** маркером `/data/adb/overlay/disabled`; включать его не требуется для работы штатной Алисы, моста, LED-экрана и общего микрофона. Компонент опубликован для полноты и не запускается стандартным `start-dropbear.sh`. Не включайте его без необходимости и делайте бэкап `/odm/bin/su`.

---

## 23. Диагностика и решение проблем

### Проблема: эксплойт не срабатывает
* **Причина:** Память ядра и видеопамять не успели заполниться достаточным кол-вом страниц.
* **Решение:** Выждите ~3 минуты и повторите запуск эксплойта снова.

### Проблема: Приложения (SmartTube, Zona) висят на сером экране
* **Причина:** Нарушены права на чтение контекстов безопасности в `/data/dropbear/etc`.
* **Решение:**
  ```bash
  ssh -p 2222 root@<STATION_IP> 'find /data/dropbear/etc -type d -exec chmod 755 {} + && find /data/dropbear/etc -type f -exec chmod 644 {} +'
  ```

### Проблема: SSH порт 2222 недоступен после перезагрузки
* **Причина:** Задержка переключения SELinux через Mali GPU (до 15 секунд).
* **Решение:** Подождите 15–20 секунд после завершения загрузки системы. Если порт не открылся:
  ```bash
  adb -s <STATION_IP>:5555 shell "/odm/bin/start-dropbear.sh &"
  ```

### Проблема: ADB не подключается по порту 5555
* **Решение через SSH:**
  ```bash
  ssh -p 2222 root@<STATION_IP> "setprop service.adb.tcp.port 5555 && settings put global adb_enabled 1 && stop adbd && start adbd"
  ```
* **Решение без SSH:** Убедитесь, что `real_sync_info.json` содержит `"adbd": {"remoteActivation": true, "network": true}` и перезагрузите питание колонки.

### Проблема: Колонка не отображается в списке AirPlay на iPhone/Mac
* **Причина:** Служба NSD (Network Service Discovery) не успела зарегистрироваться или демон остановлен.
* **Решение:**
  ```bash
  # Проверить статус демона:
  python3 airplay2/tools/airplayctl.py status --root su --yes
  # Перезапустить стек:
  ./scripts/update.sh --airplay
  ```

---

## 24. Лицензирование, источники компонентов и отказ от ответственности

### 24.1 Отказ от ответственности (Disclaimer)
* Данный проект является независимым открытым исследовательским программным комплексом (Open Source) и создан исключительно в образовательных, исследовательских и ознакомительных целях.
* Проект **не аффилирован**, **не связан**, **не спонсируется** и **не одобрен** корпорациями:
  * **ООО «Яндекс»** (Yandex N.V.) — торговые марки «Яндекс», «Яндекс Станция», «Алиса» являются собственностью ООО «Яндекс».
  * **Apple Inc.** — Apple, AirPlay, iPhone, iPad, Mac являются зарегистрированными товарными знаками Apple Inc.
  * **Google LLC** — Android, Android TV, YouTube являются товарными знаками Google LLC.
  * **Spotify AB** — Spotify является зарегистрированным товарным знаком Spotify AB.
* Все упомянутые товарные знаки, фирменные наименования и логотипы принадлежат их законным правообладателям.
* Авторы проекта не несут ответственности за возможные программные сбои, потерю гарантии или изменение функциональности устройств в результате действий пользователя. Все модификации выполняются пользователем на свой страх и риск.

### 24.2 Основная лицензия
Исходный код авторских адаптеров, скриптов автоматизации, демонов и сетевого моста распространяется под свободной лицензией **MIT** (см. файл [LICENSE](LICENSE)).

### 24.3 Благодарности, источники и авторы сторонних компонентов (Credits & Upstream)

Особая благодарность авторам и участникам следующих открытых проектов, без которых ключевые возможности комплекса были бы невозможны:
* 🙏 **Команде проекта [F_ckCensor](https://github.com/S4YN3X/F_ckCensor) (`S4YN3X` и контрибьюторам базы [FkCensorData](https://github.com/fcensor-data/FkCensorData)):** огромное спасибо за создание, развитие и поддержку открытого индекса оригинальных треков и возвращение музыки без цензуры в Яндекс Музыку!

| Компонент / Модуль | Описание и назначение | Источник / Upstream | Лицензия |
|---|---|---|---|
| **Quasar Bridge** | WebSocket-проксирование протокола голосового движка io_device | Исследования протокола UniProxy и открытые наработки сообщества | MIT |
| **Mali GPU Exploit (`permissive`)** | Переключение SELinux в Permissive через видеоядро ARM Mali (Mali-G31 / Bifrost) | Исследование уязвимости ядра Linux и драйвера `/dev/mali0` | Open Source |
| **Dropbear SSH** | Легковесный SSH-сервер и клиент для встраиваемых систем | [Dropbear SSH](https://matt.ucc.asn.au/dropbear/dropbear.html) (Matt Johnston) | MIT-style |
| **Shairport Sync (AirPlay 2)** | Нативный приемник аудиопотоков Apple AirPlay 2 | [Shairport Sync](https://github.com/mikebrady/shairport-sync) (Mike Brady) | MIT / BSD |
| **NQPTP** | Синхронизация тактовой частоты по стандарту IEEE 1588 PTP | [NQPTP](https://github.com/mikebrady/nqptp) (Mike Brady) | GPL-2.0 |
| **SmartTube** | Клиент YouTube без рекламы для Android TV | [SmartTube](https://github.com/yuliskov/SmartTube) (Yuriy Liskov) | GPL-3.0 |
| **Librespot** | Open Source клиент библиотеки Spotify Connect | [librespot-org/librespot](https://github.com/librespot-org/librespot) | MIT |
| **MediaDaemon / MediaSeeker** | Нативный Android bridge к ISessionController и ExoPlayer | Авторская разработка на Android Bionic / DEX | MIT |
| **Station Bot** | Дистанционное Telegram-управление Станцией на Go | Авторская разработка в рамках проекта | MIT |
| **F_ckCensor / FkCensorData** | Проект обхода цензуры и открытый индекс оригинальных/удалённых треков Яндекс Музыки (огромная благодарность авторам!) | [S4YN3X/F_ckCensor](https://github.com/S4YN3X/F_ckCensor) · [fcensor-data/FkCensorData](https://github.com/fcensor-data/FkCensorData) | Open Data |
| **Zona TV** | Каталог фильмов и сериалов для Android TV | [mobi.zona](https://w1.zona.pub/) (Стороннее ПО) | Freeware |
| **LazyMedia Deluxe** | Каталог и агрегатор медиаконтента для Android TV | [LazyCat Software](https://lazymedia.su/) (Стороннее ПО) | Freeware |
| **LAMPA** | Открытый медиаплеер/каталог для Android TV (APK в `apps/`) | [top.rootu.lampa](https://github.com/rootu/LAMPA) | Open Source |
| **station-ledd / station-roomcal / station-su** | LED-экран и **анимация Шарлотты**, коррекция звука SY6045S, overlay/su-утилиты | [lumen-rsg/station-unbounded](https://github.com/lumen-rsg/station-unbounded) — автор **lumina labs** ([@lumen-rsg](https://github.com/lumen-rsg)), адаптация и доработка | Open Source |
| **Station Panel / station-audio-share / station-blehid / station-hdmi / router-fakequasar** | Веб-панель, общий захват микрофона, BLE-HID мост, HDMI-хелпер, роутерный sync/OTA-block сервер | Авторская разработка в рамках проекта | MIT |

### 24.4 Проприетарные компоненты, сертификаты и прошивки
* В репозитории **полностью отсутствуют**:
  * Официальные бинарные образы прошивок Яндекс Станции (включая архив даунгрейда `5000000921.zip`).
  * Приватные ключи и официальные TLS-сертификаты сервисов Яндекса (`quasar-all.key`, `fullchain_with_root.pem`).
* Все подобные компоненты пользователь находит и добавляет самостоятельно из публичных источников энтузиастов сообщества (4PDA, чаты разработчиков) либо генерирует собственный тестовый CA в соответствии с руководством в [certs/README.md](certs/README.md).
* В репозитории также не хранятся: приватные SSH-ключи (`ssh/id_*`), `*.keystore`/`*.jks`, `bot.env`, `.station_env`, реальные API-ключи LLM, `router-fakequasar/fullchain.pem`, `router-fakequasar/quasar-all.key`, `router-fakequasar/ca-certificates.crt`. Пароль веб-панели по умолчанию (`alisa`) задан в исходнике и должен быть изменён после первого входа; реальный пароль и токены хранятся только на станции в `/data/station-panel/`.
