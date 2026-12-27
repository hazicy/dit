# dit Android

Kotlin + Jetpack Compose + Material 3，支持 Android 9 及以上的 arm64-v8a 和 x86_64。应用包名为 `app.dit.client`。

## Windows 开发环境

使用 JDK 21、Go 1.26.2、PowerShell 7.4+、Android SDK 36.1 和 NDK 27.1.12297006。设置 ANDROID_HOME。在仓库根目录运行以下命令。Go 版本取自 mise.toml。

```powershell
mise.exe trust
mise.exe install
pwsh -NoProfile -File scripts/android.ps1
```

脚本使用 go.mod 锁定的 gomobile 与 gobind，生成 apps/android/app/libs/dit.aar 后调用 Gradle。首次使用 Android Studio 或更新 Go 代码后需要运行该脚本。APK 输出路径为 apps/android/app/build/outputs/apk/debug/app-debug.apk。
## 使用

1. 在订阅页输入名称，粘贴 HTTPS 订阅地址、Base64 或逐行节点链接。仅 HTTPS 订阅支持远程更新。
2. 在节点页选择节点，点击连接 VPN，按 Android 提示授权。通知中可断开连接。切换节点或修改订阅前先断开。
3. 看到“隧道已建立”后，在其他应用中验证远端可达性。速率使用 Android TrafficStats 统计 dit 应用 UID 的流量，包含协议开销。

## 数据和网络

Go 负责解析、SQLite 存储和生成 TUN 配置。订阅通过 Go net/http 下载，仅允许 HTTPS，最多允许 3 次 HTTPS 重定向，响应上限 4 MiB。链接与节点凭据以明文保存在应用私有目录，未启用系统备份。

VpnService 将 IPv4 和 IPv6 默认路由交给进程内的 sing-box 1.12.12。应用自身被排除以避免循环路由。VPN 设置的 DNS 地址为 1.1.1.1，节点需要支持相应 DNS 流量。当前没有常开 VPN、分应用规则、网络切换监控或自动重连。调试包仅供开发测试。

