# Router Fakequasar (Go, Keenetic/Entware)

Небольшой HTTPS/HTTP-сервер для роутера, который отдаёт станции локальный sync-шаблон
(`uniProxyUrl = ws://127.0.0.1:8443/uni.ws`), блокирует OTA-пути Яндекса и умеет
переключать режим синхронизации `bridge` / `yandex` без перезагрузки станции.
Остальной LAN-трафик к `quasar.yandex.net`/`quasar.yandex.ru` проксируется на реальный
Яндекс; правила firewall/NAT поддерживаются самим бинарником.

## Состав

- `main.go`, `go.mod` — исходники сервера (Go 1.22+, статическая сборка).
- `S99fakequasar` — init-скрипт Entware (`/opt/etc/init.d/S99fakequasar`).
- `sync.json` — sync-шаблон для станции Max (без секретов).
- `fakequasar-arm64` — собранный статический бинарник для роутера.

## Что НЕ входит в репозиторий

- `fullchain.pem` и `quasar-all.key` — TLS-сертификат и приватный ключ для
  `*.quasar.yandex.net` (игнорируются `.gitignore`, добавляются владельцем).
- `ca-certificates.crt` — публичный системный CA-bundle, который встраивается в бинарник
  через `//go:embed`. Для сборки скопируйте его из системы:
  ```bash
  cp /etc/ssl/certs/ca-certificates.crt router-fakequasar/ca-certificates.crt
  ```
- `mode_token` — токен админ-API, создаётся на роутере и передаётся в `/data/station-panel/config.json`
  как `router_token`.

## Сборка

```bash
cd router-fakequasar
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o fakequasar-arm64 .
```

## Установка на роутер (пример)

```bash
# /opt/bin/fakequasar, /opt/etc/fakequasar/{sync.json,fullchain.pem,quasar-all.key,mode_token}
# /opt/etc/init.d/S99fakequasar (chmod +x)
/opt/etc/init.d/S99fakequasar start
```

Адрес сервиса по умолчанию — `10.15.11.3` (алиас на `br0` основного роутера
`10.15.11.1`; адрес `10.15.11.2` остаётся за ретранслятором). При обновлении
старый алиас `10.15.11.2` и его правила iptables автоматически удаляются.
Исключение NAT для станции `10.15.11.81` задано в `main.go`; при другой сети
поправьте его перед сборкой.

## API

- `GET /__fakequasar/health` → `{"status":"ok","service":"fakequasar"}`
- `GET /__fakequasar/mode` → текущий режим (`bridge` или `yandex`)
- `POST /__fakequasar/mode` с телом `{"mode":"bridge"|"yandex"}` и заголовком
  `X-Panel-Token: <mode_token>` — переключает режим; веб-панель станции использует этот
  endpoint при переключении потока.
