# 客户端

Linux 使用 ./navi，Windows PowerShell 使用 .\navi.exe。向管理员领取 HTTPS 控制地址和用户令牌。每台同时在线的设备使用独立令牌。

## 两文件启动

把管理员提供的 `navi.json` 和程序解压到同一目录。Windows 双击 `navi.exe`，Linux 执行 `./navi`。保持窗口打开，按 Ctrl+C 断开。Windows 默认尝试设置系统代理，Linux 按窗口显示的地址配置应用代理。不要直接强制结束进程。

程序从可执行文件所在目录读取配置，不另存凭据。`mode` 默认为 `auto`，设为 `mixed` 可关闭系统代理管理。配置含明文令牌，仅使用可信来源的文件，用完删除。显式子命令仍按原方式工作。

将 JSON 中的 `"mode": "auto"` 改成 `"mode": "tun"` 可默认启用 TUN。也可以只覆盖本次启动，无需修改文件。

```bash
./navi --tun      # Linux 以 root 运行，Windows 在管理员终端运行 .\navi.exe --tun
./navi --no-tun   # 仅开启本地 HTTP/SOCKS5 代理，不修改系统代理
```

TUN 会调整路由并接管 DNS。远程机器上可能中断 SSH，请先准备独立控制台。Linux 需要可用的 /dev/net/tun。运行时另开终端用 `curl --noproxy '*' -I https://www.google.com` 验证，按 Ctrl+C 退出。

## 登录

Bash 示例使用隐藏输入，避免把令牌直接写入命令历史。

```bash
export NAVI_SERVER=https://navi.example.org:9443
read -rsp 'User token: ' NAVI_TOKEN
export NAVI_TOKEN
./navi login --no-tun --no-system-proxy
unset NAVI_TOKEN
./navi status
```

Windows PowerShell 7 可使用以下命令。

```powershell
$env:NAVI_SERVER = "https://navi.example.org:9443"
$env:NAVI_TOKEN = Read-Host "User token" -MaskInput
.\navi.exe login --no-tun --no-system-proxy
Remove-Item Env:NAVI_TOKEN
.\navi.exe status
```

默认后台运行并保存凭据，Linux 通常保存到 ~/.config/navi/credentials.json，Windows 使用 %AppData%\navi\credentials.json。下次可直接运行 `navi login`。使用私有 CA 时加 `--ca ca.pem`。

- `--no-tun --no-system-proxy` 启用本地 HTTP/SOCKS 混合代理，手动将应用指向 status 显示的端口。可用 --mixed-port 指定固定端口。
- 在 Windows 混合模式下，省略 --no-system-proxy 可让程序管理系统代理。使用 --tun 时需要相应管理员权限。
- 仅使用本地配置时运行 `navi run --profile profile.yaml --no-tun`，无需控制服务。
- `navi stop` 停止运行，`navi logout` 同时删除保存的凭据。异常退出后可执行 `navi cleanup` 清理残留状态。

## 临时接入

按上面的步骤设置 `NAVI_SERVER` 和 `NAVI_TOKEN` 后执行

```bash
./navi login --no-save --no-tun --no-system-proxy
unset NAVI_TOKEN
./navi status
# 用完后断开
./navi stop
```

`--no-save` 不写入或覆盖已有凭据。加 `--foreground` 可在前台运行，用 Ctrl+C 退出。前台和后台正常退出或令牌被撤销时，客户端都会清理本次运行的内核、配置、日志和状态文件，并移除空的运行目录。后台启动失败时，错误直接显示在终端。

排查问题时可加 `--keep` 保留运行文件和日志，其中可能含有中继密钥。确认无需保留后执行 `navi cleanup`，该命令也会停止当前实例并清除之前保留的运行目录和旧版后台日志。

Linux 的运行目录若挂载了 `noexec`，客户端会依次尝试在 `TMPDIR`、`/tmp`、`/var/tmp` 中创建可执行的私有临时目录。内核启动后即删除该临时副本。
