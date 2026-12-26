<div align="center">

<img src="assets/logo.jpg" alt="logo" width="300">

VPN over a Yandex Station.

<a href="https://count.owenewans.org/openlibrecommunity/YaRTC?theme=moebooru-h&notitle"><img src="https://count.owenewans.org/openlibrecommunity/YaRTC?theme=moebooru&notitle" alt="repository views"></a>

`go` `kotlin` `android`

</div>

## install

The interactive installer does everything below, over ADB or SSH. Take `YARTC-installer-*` from the releases (no Go needed), or run it from the repository:

```sh
go run ./installer -station 192.168.1.10:5555
go tool mage -d installer build   # self-contained Windows and Linux binaries in installer/dist
```

It keeps account tokens in `private/` inside the current directory. Manual installation:

```sh
go tool mage -d station package
```

The `package` target downloads `yam-publish` from [YAM 0.2.5](https://github.com/nyakokitsu/yam/releases/tag/yam-v0.2.5) for the build host and verifies its SHA-256 checksum. Set `YAM_PUBLISH` to use a local executable instead.

Generate `dashboard-setup.json` and `exit.json` (uses built-in anonymized cloud template by default, or pass `-cloud cloud.json`):

```sh
go run ./station/cmd/yartc-prepare -out private -oauth-client oauth-client.json
```

Copy station/dist/YARTC-station.yampkg to the speaker, also copy exit.json and dashboard-setup.json files to the speaker.

Run as root from the directory with the package:

```sh
/data/yam/bin/yam-run install --yes YARTC-station.yampkg
/data/yam/bin/yartc-station setup /private/dashboard-setup.json /private/exit.json
/data/yam/bin/yartc-station enable
```

### android

Android 10+ on arm64, use Go 1.27.3+, JDK 21, SDK Platform 34, Build Tools 34.0.0, Kotlin 2.4.21, ZXing Core 3.5.3:

```sh
export ANDROID_HOME=/path/to/android-sdk
export KOTLIN_HOME=/path/to/kotlinc
export ZXING_JAR=/path/to/core-3.5.3.jar
export YARTC_SIGNING_DIR=/path/to/private/signing
go tool mage -d phone/android build
adb install -r phone/android/dist/YARTC-android-arm64.apk
```

Pull or push `cloud.json` over ADB through the Android app:

```sh
go run ./phone/cmd/yartc-cloud pull --out cloud.json
go run ./phone/cmd/yartc-cloud push cloud.json
```

## verified on

- bergamot (mini 3)
- tulip (mini 1)

## usage

Manage the station directly via CLI on the speaker:

```sh
/data/yam/bin/yartc-station status
/data/yam/bin/yartc-station vpn on
/data/yam/bin/yartc-station vpn off
/data/yam/bin/yartc-station outbound direct
/data/yam/bin/yartc-station outbound socks5 <host:port> [user] [password]
/data/yam/bin/yartc-station outbound http <host:port> [user] [password]
/data/yam/bin/yartc-station label "Mini 3"
/data/yam/bin/yartc-station pair [station-ip:8789]
/data/yam/bin/yartc-station cloud /path/to/cloud.json
/data/yam/bin/yartc-station password <new-password>
/data/yam/bin/yartc-station logs
```

## license

[MIT](license)
