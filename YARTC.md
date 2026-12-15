# YaRTC VPN Exit для Яндекс Станции Макс (`YNDX-0008 / YNDX-00052 / YNDX-00053`)

Порт [openlibrecommunity/YaRTC](https://github.com/openlibrecommunity/YaRTC) (база: `v0.0.4`, коммит `1e8a807`, лицензия [MIT](yartc/license)) на Яндекс Станцию Макс (Android TV 9, `arm64-v8a`): превращает колонку в выходной узел VPN/SOCKS5 через звонок «Алисы» (`uniproxy` + `alicesbc.tel.yandex.net:5081`), без модификации `/system`, `/vendor` и `/boot` (персистентность полностью в `/odm` и `/data`).

---

## 1. Как это устроено

```
┌──────────────────────────────┐        SIP/TLS + SRTP/KCP/smux        ┌───────────────────────────────┐
│  Android-телефон             │ ────────────────────────────────────► │  Станция Макс (arm64)         │
│  cc.schizoware.alicertc      │     alicesbc.tel.yandex.net:5081      │  /odm/bin/yartc-station       │
│  tun0 -> tun2socks -> :1088  │ ◄──────────────────────────────────── │  SOCKS5 / direct / upstream   │
└──────────────────────────────┘        18.1 Mbps ↓ / 13.5 Mbps ↑      └───────────────────────────────┘
```

1. **На станции** в `/odm/bin/yartc-station` работает фоновый сервис под выделенным UID `20070` (супервизор `/odm/bin/start-yartc.sh`, CLI `/odm/bin/yartcctl`, автозапуск через `start-dropbear.sh`).
2. При включённом режиме приёма (`vpn on`) станция регистрируется на `alicesbc.tel.yandex.net:5081` и временно блокирует исходящий порт `5081` для штатного `com.yandex.io.sdk` (`iptables -m owner --uid-owner <sdk_uid>`), чтобы звонок принял `yartc-station`.
3. **На телефоне** приложение поднимает локальный `tun0` (`10.77.0.2/32`, MTU `1400`, DNS `1.1.1.1`) через встроенный `tun2socks` внутри `libyartc.so`, инициирует звонок через `wss://uniproxy.alice.yandex.net/uni.ws` на вашу колонку и туннелирует трафик через `XChaCha20-Poly1305` + `KCP` + `smux` поверх `SRTP` (`AES_CM_128_HMAC_SHA1_80`).

> [!NOTE]
> **Ограничение: 1 станция = 1 активное подключение одновременно.**
> В один момент времени станция обслуживает только один активный звонок/туннель. Привязать через `yartcctl pair` можно несколько телефонов и пользоваться ими по очереди, но при попытке одновременного подключения второго устройства сервер вернёт `486 Busy Here`, пока первый клиент не отключится.

---

## 2. Что адаптировано под Станцию Макс и наш репозиторий

### Станционная часть (`yartc-station-arm64`)
- **Статическая сборка под Android TV 9 ARM64**: `GOOS=linux GOARCH=arm64 CGO_ENABLED=0 -tags station_only` ([`yartc/station/magefile.go`](yartc/station/magefile.go)).
- **Сетевые права при сбросе привилегий (`AID_INET`)**: [`privileges_linux.go`](yartc/internal/callapp/privileges_linux.go) при запуске `--drop-uid 20070` на Android включает дополнительную группу `3003` (`AID_INET`), без которой ядро с `CONFIG_ANDROID_PARANOID_NETWORK=y` запрещает сокеты.
- **Резервный DNS**: [`dns_linux.go`](yartc/internal/callapp/dns_linux.go) подхватывает `ALICE_DNS_SERVERS` или `77.88.8.8` / `1.1.1.1`, если `/etc/resolv.conf` недоступен.
- **Аппаратный `X-Ya-Terminal-Id`**: на Станции Макс `alicesbc` маршрутизирует вызов `+7934...` только на ту регистрацию, чей `X-Ya-Terminal-Id` совпадает с серийником колонки (`ro.serialno`). [`deploy_yartc.sh`](scripts/deploy_yartc.sh) автоматически считывает `ro.serialno` и передаёт `-terminal-id` в `yartc-prepare`.
- **Супервизор под `/system/bin/sh` (`toybox`)**: [`start-yartc.sh`](configs/odm/start-yartc.sh) и [`yartcctl`](configs/odm/yartcctl) ждут `SELinux Permissive` и `sys.boot_completed=1`, поддерживают `/data/dropbear/etc/resolv.conf` и `ca-certificates.crt` с корректными правами `755`/`644`, проверяют PID без `tr '\000'` (который зависает на `toybox`).

### Android-клиент ([`yartc/phone/android`](yartc/phone/android))
- **Быстрый вывод реальных ошибок**: [`main.go`](yartc/phone/cmd/yartc/main.go), [`vpn_android.go`](yartc/phone/cmd/yartc/vpn_android.go) и [`ConnectionService.kt`](yartc/phone/android/src/ConnectionService.kt) показывают точную причину (`CALL_ERROR`) перед переподключением.
- **Несколько станций на аккаунте**: [`cloud.go`](yartc/internal/yandex/cloud.go) извлекает ответ Алисы (`simple_text`), если та просит уточнить имя колонки, а [`Account.kt`](yartc/phone/android/src/Account.kt) + [`MainActivity.kt`](yartc/phone/android/src/MainActivity.kt) загружают список доступных колонок (`calls/available` с фоллбэком на `xtoken` → `DEFAULT_CLIENT_ID`).
- **Сборка `0.0.4-stationmax`**: отключён навязчивый диалог автообновления ([`UpdateChecker.kt`](yartc/phone/android/src/UpdateChecker.kt)), поправлена обрезка пробелов в `yartc://pair?...` и отображение ошибок `Pairing.finish`.

### Оптимизация скорости и таймаутов
- В [`endpoint.go`](yartc/internal/callmedia/endpoint.go) и [`proxy.go`](yartc/internal/proxy/proxy.go) убран искусственный пейсинг `10ms` и увеличены буферы: дефолты `Pacing: 0`, `MTU: 1200`, `Window: 128`, `MaxStreamBuffer: 256 KB`.
- Таймаут SRTP/KCP-рукопожатия сокращён с `20s` до `6s`, чтобы клиент быстро переподключался при попадании на транскодирующий узел SBC.

---

## 3. Быстрый старт (развёртывание и подключение телефона)

### Шаг 1. Установка на Станцию Макс
С Mac/Linux в одной локальной сети со станцией:
```bash
./scripts/deploy_yartc.sh <STATION_IP>
```
Скрипт соберёт `yartc-station-arm64`, заберёт `authTokenClientId` из `quasar.cfg` и `ro.serialno`, проведёт авторизацию Яндекса по QR/ссылке, установит сервис в `/odm/bin/` и выведет одноразовую ссылку `yartc://pair?...` + QR-код.

*(Альтернативно через общий апдейтер: `./scripts/update.sh <STATION_IP> --yartc`.)*

### Шаг 2. Установка APK и сопряжение телефона
1. Установите собранный APK на Android-телефон (ARM64, Android 10+):
   ```bash
   adb install -r apps/YARTC-android-arm64.apk
   ```
2. Откройте **YaRTC**, вставьте ссылку `yartc://pair?...` (действует **120 секунд**; новую можно получить в любой момент командой `ssh -p 2222 root@<STATION_IP> '/odm/bin/yartcctl pair'`).
3. Авторизуйтесь в том же Яндекс-аккаунте, к которому привязана станция.
4. **Если на аккаунте 2 и более станций** (даже если остальные сейчас выключены из розетки):
   - Удерживайте палец (**долгое нажатие**) на карточке станции в списке «Колонки».
   - Нажмите **«Имя колонки для звонка»**, выберите нужную колонку или впишите её точное имя в Яндекс Доме (например, `Станция Макс`) и сохраните.
5. Нажмите **«Подключить»**.

---

## 4. Как собирать APK и бинарник станции из исходников

### Необходимые инструменты
- **Go `1.27.3+`** (`go` в `PATH`)
- **JDK 21** (на macOS `magefile.go` сам находит `Android Studio.app/Contents/jbr/Contents/Home`, либо задайте `JAVA_HOME`)
- **Android SDK**: `platforms/android-34/android.jar` и `build-tools` (на macOS подхватывается `~/Library/Android/sdk`, либо задайте `ANDROID_HOME`)
- **Kotlin `kotlinc`** (подхватывается из `Android Studio.app/Contents/plugins/Kotlin/kotlinc`, либо задайте `KOTLIN_HOME`)
- **ZXing `core-3.5.3.jar`**: если `ZXING_JAR` не задан, [`magefile.go`](yartc/phone/android/magefile.go) автоматически скачает его из Maven Central и проверит SHA-256 (`8d8064c1636fdaef7189dd9055c7d59950a8940a12f2293956446ec3c109fd82`).

### Ключ подписи APK
По умолчанию `magefile.go` ищет debug keystore в `YARTC_SIGNING_DIR` (или `yartc/private/signing`). Если каталога нет, он создаст новый keystore автоматически. Чтобы обновления ставились поверх уже установленного APK через `adb install -r` без удаления приложения, используйте постоянный каталог подписи, например `$(pwd)/private/yartc-signing` (он в `.gitignore` и не попадёт в git).

### Команды сборки

Из корня репозитория (`station_max/`):

```bash
# 1. Бинарник для Станции Макс (ARM64, static)
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go -C yartc build \
  -tags station_only -trimpath -ldflags="-s -w" \
  -o "$(pwd)/binaries/yartc-station-arm64" ./station/cmd/yartc-station

# 2. Android APK (ARM64)
YARTC_APK="$(pwd)/apps/YARTC-android-arm64.apk" \
YARTC_SIGNING_DIR="$(pwd)/private/yartc-signing" \
go -C yartc tool mage -d phone/android build

# 3. Убрать служебный файл v4-подписи (если создался) и проверить APK
rm -f apps/YARTC-android-arm64.apk.idsig
"$ANDROID_HOME/build-tools/35.0.0/apksigner" verify --verbose apps/YARTC-android-arm64.apk

# 4. Установить на телефон по USB
adb install -r apps/YARTC-android-arm64.apk
```

Тесты проекта:
```bash
go -C yartc test -count=1 ./...
go -C yartc test -tags station_only -count=1 ./...
```

---

## 5. Управление станцией (`/odm/bin/yartcctl`)

```bash
ssh -p 2222 root@<STATION_IP> '
  /odm/bin/yartcctl status
  /odm/bin/yartcctl pair
  /odm/bin/yartcctl logs 50
  /odm/bin/yartcctl vpn on|off
  /odm/bin/yartcctl outbound direct
  /odm/bin/yartcctl outbound socks5 <host:port> [user] [password]
  /odm/bin/yartcctl outbound http <host:port> [user] [password]
  /odm/bin/yartcctl restart
'
```

---

## 6. Замеры скорости и тест `m=video`

В [`endpoint.go`](yartc/internal/callmedia/endpoint.go) добавлена поддержка `YARTC_MEDIA=audio|video|av`, `YARTC_PACING_MS` / `YARTC_PACING_US`, `YARTC_MTU`, `YARTC_WND`, `YARTC_STREAM_KB`, `YARTC_DEBUG_SDP=1`, а станция умеет читать опциональный `/data/yartc/runtime.env`.

Результаты живых замеров на Станции Макс (`192.168.20.158` ↔ `alicesbc.tel.yandex.net:5081`):

| Режим | Объем | Download ↓ | Upload ↑ | Примечание |
|---|---:|---:|---:|---|
| `baseline_audio` (`10ms`, `MTU=900`, `wnd=64`, `stream=64KB`) | 1 MiB | **0.42 Mbps** | **0.44 Mbps** | Апстримные дефолты |
| `paced_audio` (`1ms` / `500µs`, `MTU=1200`, `wnd=256`) | 1–2 MiB | **3.12–3.44 Mbps** | **4.05–4.53 Mbps** | Упирается в ~2–3 ms ОС-таймер |
| `dual_av` (`m=audio` + `m=video`, `1ms`, `MTU=1200`) | 1 MiB | **2.80 Mbps** | **4.23 Mbps** | SBC вернул `m=video 0`, откат на `audio` |
| `pure_video` (только `m=video`) | — | — | — | SBC отклоняет (`486 Busy Here`) |
| `fast_audio` (`pacing=0`, `MTU=1200`, `wnd=128`, `stream=256KB`) | 4 MiB | **17.39–18.10 Mbps** | **13.46–15.29 Mbps** | Выбрано по умолчанию |

Воспроизвести бенчмарк на своей станции:
```bash
./scripts/bench_yartc.sh <STATION_IP> ["Имя колонки в Яндекс Доме"]
```

---

## 7. Частые проблемы и диагностика

- **Бесконечное «Подключение…» / «Укажите имя колонки в свойствах»**: на аккаунте Яндекса привязано несколько колонок. Сделайте долгое нажатие на карточку станции → **«Имя колонки для звонка»** → укажите имя (например, `Станция Макс`).
- **Несколько первых попыток срываются с `authenticated call handshake failed` (~6 сек каждая)**: балансировщик `alicesbc` иногда отправляет плечо станции на транскодирующий медиа-узел (`37.140.180.170` с кодеками `96 0 8 97 100`), где SRTP-туннель не проходит; клиент автоматически переподключается до попадания на прямой релей (`.171`).
- **Посмотреть логи**:
  - На станции: `ssh -p 2222 root@<STATION_IP> '/odm/bin/yartcctl logs 60'`
  - На телефоне по USB: `adb shell run-as cc.schizoware.alicertc cat files/core-status.private.log`
