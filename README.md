# navi

可插拔临时用的 proxy, 内嵌 mihomo

解决陌生, 临时机器的上网问题

- client: 拿到程序和 `navi.json` 就能用, 也支持 `navi login` 和 `navi run`
- server: `navi serve`
- admin: `navi issue`, `navi list`, `navi revoke`

## usage

把程序和管理员给的 `navi.json` 放在同一目录

默认导出的是 `auto` 模式。若管理员签发时加了 `--tun`, 按以下方式启动

- windows, 右键 `navi.exe`, 以管理员身份运行
- linux, `sudo ./navi`

代理模式如下:

- Windows 双击 `navi.exe`, 默认尝试设置系统代理
- Linux 运行 `./navi`, 在应用里填上终端显示的 HTTP 或 SOCKS5 代理地址
- 用完按 Ctrl+C 断开, 自动清理本次运行文件, 保留程序和 `navi.json`

想临时切换模式, 不用改 JSON

```bash
./navi --tun      # 接管路由和 DNS, 需要 root 或管理员权限
./navi --no-tun   # 只开本地代理, 不改系统代理
```

通过 SSH 操作时慎用 TUN, 路由变化可能导致断连

## 分发

管理员设置好 `NAVI_ADMIN_TOKEN` 后, 每台设备单独签发一份配置

```bash
./navi issue --server https://navi.example.org:9450 --ca ca.pem --ttl 6h --output navi.json
```

想让客户端默认走 TUN, 签发时加 `--tun`, 客户端需要 root 或管理员权限

换成客户端能访问的服务地址, 使用公有 CA 时可省略 `--ca ca.pem`

**`navi.json` 含明文令牌**, 只和对应用户私下分享, 不放进公开发布包

## 本地直连试用

```bash
make release
./navi version
./navi run --no-tun --no-system-proxy --profile deploy/examples/direct.yaml
```

这个例子只走直连, 另开个终端

- 看监听端口: `./navi status`
- 停掉: `./navi stop`
- 看所有命令: `./navi help`

## docs

部署服务端前先配好证书, 管理员令牌和中继地址

Compose 默认只在本机发布端口

| 文档 | 内容 |
| --- | --- |
| [构建与发布](docs/build.md) | 构建 Linux / Windows 版本, 校验发布包 |
| [服务端部署](docs/server.md) | 用 Compose 或二进制跑 HTTPS 服务, 管理令牌, 升级 |
| [客户端](docs/client.md) | 登录, 系统代理或 TUN, 退出 |
| [测试](docs/testing.md) | Go 测试, 真实容器测试 |
| [架构](docs/architecture.md) | 目录, 令牌和会话的生命周期 |
| [项目进度](docs/progress.md) | 实机验收记录, 待验证事项 |

## License

navi 自有代码采用 [GNU GPL 第 3 版](LICENSE)（`GPL-3.0-only`），不提供任何担保。
发布程序内嵌 mihomo，第三方组件保留各自的许可证。详见[第三方声明与对应源码](THIRD_PARTY_NOTICES.md)。
