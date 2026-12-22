# navi

一个 Go module，一个程序。客户端运行 `navi login` 或 `navi run`，服务器运行 `navi serve`，管理员使用 `navi issue/list/revoke`。各角色可在不同主机运行。普通客户端只需要用户令牌。

## 本地试用

在 Linux amd64 上准备 Docker、Make、Bash、curl、gzip 和 sha256sum，执行以下命令。

```bash
make release
./navi version
./navi run --no-tun --no-system-proxy --profile deploy/examples/direct.yaml
```

示例只做直连。在另一个终端运行 `./navi status` 查看监听端口，用 `./navi stop` 停止。查看全部命令用 `./navi help`。

## 使用指南

| 任务 | 入口 |
| --- | --- |
| 构建 Linux / Windows 版本、校验发布包 | [构建与发布](docs/build.md) |
| 用 Compose 或二进制启动 HTTPS 服务、管理令牌、升级 | [服务端部署](docs/server.md) |
| 登录、使用系统代理或 TUN、退出 | [客户端](docs/client.md) |
| 运行 Go 测试和真实容器测试 | [测试](docs/testing.md) |
| 理解目录、令牌和会话生命周期 | [架构](docs/architecture.md) |

服务端部署前先配置证书、管理员令牌和中继地址。Compose 默认只在本机发布端口。
