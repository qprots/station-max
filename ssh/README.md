# SSH keys

Приватные и публичные ключи в репозиторий не добавляются.

Для подключения к станции сгенерируйте собственную пару ключей и добавьте публичную часть в
`/data/dropbear/.ssh/authorized_keys` (или через `scripts/` установщика):

```bash
ssh-keygen -t ed25519 -f ~/.ssh/id_ed25519_station -C "station-max"
ssh -p 2222 root@<STATION_IP>
```

Файлы `ssh/id_*`, `*.key`, `*.pem`, `*.crt`, `*.keystore` исключены через `.gitignore`.
