# navi

可插拔临时用的 proxy, 内嵌 mihomo

解决陌生, 临时机器的上网问题

```markdown
navi
├── 快速连接
│   ├── `navi`; 读取同目录的 navi.json，默认在 Windows 尝试设置系统代理
│   ├── `navi --tun`; 本次接管路由和 DNS
│   └── `navi --no-tun`; 仅开启 HTTP 和 SOCKS5 混合代理
├── 登录与凭据
│   ├── `navi login <地址> <令牌>`; 保存凭据并在后台连接
│   ├── `navi login`; 使用环境变量或已保存的凭据连接
│   ├── `navi login <凭据文件>`; 从文件登录
│   ├── `navi <地址> <令牌>`; 一次性连接，不保存凭据
│   ├── `navi login --foreground`; 在前台运行
│   ├── `navi login --no-save`; 登录时保留原有凭据
│   ├── `navi login --ca <证书>`; 信任指定的私有 CA
│   └── `navi logout`; 停止连接并清除登录凭据
├── 代理与会话
│   ├── `navi run`; 使用内置直连配置
│   ├── `navi run --profile <路径或 URL>`; 加载本地或远程配置
│   ├── `navi run --mixed-port <端口>`; 指定混合代理端口
│   ├── `navi run --no-system-proxy`; 保持系统代理设置不变
│   ├── `navi run --log-level <级别>`; 调整日志级别
│   ├── `navi run --keep`; 退出后保留运行文件和日志
│   ├── `navi status`; 查看连接状态和代理端口
│   ├── `navi stop`; 断开连接，保留凭据
│   └── `navi cleanup`; 停止运行并清理残留文件
├── 服务端
│   ├── `navi serve --relay-host <主机>`; 启动控制服务
│   ├── `navi serve --relay-host <主机> --tls-cert <证书> --tls-key <私钥路径>`; 启用 HTTPS
│   ├── `navi serve --relay-host <主机> --listen <地址> --data <目录>`; 指定监听地址和数据目录
│   ├── `navi serve --relay-host <主机> --relay-ports <起止端口>`; 限定中继端口范围
│   ├── `navi serve --relay-host <主机> --relay-profile <文件>`; 自定义中继代理和分流规则
│   ├── `navi serve --relay-host <主机> --core <路径>`; 使用外部内核
│   └── `navi serve --relay-host <主机> --lease-interval <间隔> --session-grace <时长> --sweep-interval <周期>`; 调整续租和过期回收
├── 令牌管理
│   ├── `navi issue`; 签发令牌，默认有效期为 24 小时
│   ├── `navi issue --ttl <时长> --note <备注>`; 指定有效期和备注
│   ├── `navi issue --server <HTTPS地址> --output navi.json`; 导出客户端配置
│   ├── `navi issue --server <HTTPS地址> --output navi.json --tun`; 导出默认启用 TUN 的配置
│   ├── `navi list`; 列出令牌
│   └── `navi revoke <ID>`; 撤销令牌
└── 帮助与版本
    ├── `navi help`; 查看命令和参数
    └── `navi version`; 查看版本号
```

## 客户端连接

把管理员发来的 `navi.json` 和程序放在同一目录, 按配置启动

| 系统 | 默认代理模式 | 管理员已启用 TUN |
| --- | --- | --- |
| Windows | 双击 `navi.exe`, 程序会尝试设置系统代理 | 右键 `navi.exe`, 以管理员身份运行 |
| Linux | 运行 `./navi`, 在应用中填入终端显示的 HTTP 或 SOCKS5 代理地址 | 运行 `sudo ./navi` |

用完按 `Ctrl+C` 断开。通过 SSH 操作时慎用 TUN, 路由变化可能导致断连。

## 管理员分发配置

设置 `NAVI_ADMIN_TOKEN`, 将示例地址换成客户端可访问的服务地址, 为每台设备单独签发配置

```bash
./navi issue --server https://navi.example.org:9450 --ca ca.pem --ttl 6h --output navi.json
```

使用公有 CA 时可省略 `--ca ca.pem`。要默认启用 TUN, 加上 `--tun`。

**`navi.json` 含明文令牌, 仅私发给对应用户。**

## 本地直连试用

无需 `navi.json`, 在源码目录运行

```bash
make release
./navi run --no-tun --no-system-proxy --profile deploy/examples/direct.yaml
```

另开终端运行 `./navi status` 查看代理端口, 用 `./navi stop` 停止。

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

navi 自有代码采用 [GNU GPL 第 3 版](LICENSE)

发布程序内嵌 mihomo, 第三方组件保留各自的许可证, 详见[第三方声明与对应源码](THIRD_PARTY_NOTICES.md)
