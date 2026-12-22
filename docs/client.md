# 客户端

Linux 使用 ./navi，Windows PowerShell 使用 .\navi.exe。向管理员领取 HTTPS 控制地址和用户令牌。每台同时在线的设备使用独立令牌。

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
- 临时使用可加 `--no-save --foreground`。仅使用本地配置时运行 `navi run --profile profile.yaml --no-tun`，无需控制服务。
- `navi stop` 停止运行，`navi logout` 同时删除保存的凭据。异常退出后可执行 `navi cleanup` 清理残留状态。
