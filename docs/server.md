# 服务端部署

以下命令从仓库根目录运行，适用于 Linux amd64 和 Docker Compose v2。先按[构建指南](build.md)准备工具链。只需在服务端部署一个实例，每个活动会话使用一个中继端口和一个 mihomo 子进程。

## 1. 准备配置

首次部署时用普通用户执行。已有部署请保留原来的 .env 和数据。

```bash
make release
umask 077
mkdir -p navi-data tls
cp -n .env.example .env
id -u
id -g
openssl rand -hex 32
```

编辑 .env，将生成的随机值写入 NAVI_ADMIN_TOKEN。不要把这个值发给客户端。NAVI_UID 和 NAVI_GID 填上面的用户及组 ID。将证书链和私钥分别放入 tls/fullchain.pem 和 tls/privkey.pem，容器内该用户需要读权限，私钥设为 600。直接放入真实文件，避免链接指向挂载目录之外。

| 配置 | 如何填写 |
| --- | --- |
| NAVI_RELAY_HOST | 客户端可达的中继域名或 IP，不含协议和端口 |
| NAVI_BIND | 默认 127.0.0.1 仅供本机使用。远程部署填服务器网卡的 IPv4 地址，或在确认防火墙后填 0.0.0.0 |
| NAVI_PORT | HTTPS 控制端口，默认 TCP 9443。客户端访问的域名应匹配证书 |
| NAVI_RELAY_PORTS | 默认 9450-9459，发布同号 TCP 和 UDP 端口。不要与控制端口重叠 |
| NAVI_DATA_DIR | 默认 ./navi-data，需允许容器用户写入和执行提取的内核 |
| NAVI_TLS_DIR | 默认 ./tls，以只读方式挂载 |

同步检查主机防火墙、云安全组和 NAT 映射。仅允许所需来源访问。中继默认从服务器直连目标，部署前确认允许的出站范围，按需要隔离内网和管理网络。

## 2. 启动与验证

```bash
docker compose up -d --build
docker compose ps
docker compose logs --tail 50 server
server=https://navi.example.org:9443
curl -fsS "$server/healthz"
```

把示例域名替换成实际地址。健康检查应返回 `{"ok":true}`。使用私有 CA 时，curl 加 `--cacert ca.pem`，navi 的管理命令及 login 加 `--ca ca.pem`。健康检查只验证控制服务，中继连通性还需从客户端登录验证。

## 3. 管理令牌

在可信管理终端执行，输入与服务端相同的管理员令牌。命令行管理工具不会自动加载 .env，省略 --server 时默认访问本机明文 HTTP。

```bash
read -rsp 'Admin token: ' NAVI_ADMIN_TOKEN
export NAVI_ADMIN_TOKEN
./navi issue --server "$server" --ttl 24h --note laptop
./navi list --server "$server"
./navi revoke --server "$server" tk_REPLACE_WITH_ID
unset NAVI_ADMIN_TOKEN
```

issue 只显示一次用户令牌。通过安全渠道交给[客户端](client.md)。最后一条管理命令仅在需要撤销时执行，填 list 第一列的 ID。撤销会关闭该令牌的活动中继。

## 4. 维护

- 停服用 `docker compose down`。绑定目录会保留。停服后备份 navi-data/state.json、.env 和证书材料，限制备份访问权限。
- 升级前保留上一版二进制和配置。更新源码后执行 `make release && docker compose up -d --build`。回滚时恢复匹配版本的二进制、配置和必要的数据备份，再重新构建镜像。
- 证书更新后执行 `docker compose restart server`。变更 .env 后使用 `docker compose up -d --force-recreate`。重启会结束旧会话，用户令牌在到期或撤销前可重新登录。
- 启动失败先检查证书可读性、数据目录权限、端口占用及日志。不要在工单中粘贴 .env 或展开后的 Compose 配置。

## 直接运行二进制

与 Compose 二选一。先在终端导出 NAVI_ADMIN_TOKEN，按需更改监听地址。需要自定义出口时可增加 `--relay-profile /path/to/profile.yaml`。

```bash
./navi serve --listen 127.0.0.1:9443 --data "$PWD/navi-data" \
  --relay-host navi.example.org --relay-ports 9450-9459 \
  --tls-cert tls/fullchain.pem --tls-key tls/privkey.pem
```

直接运行时不传证书会启用明文 HTTP。远程访问请保留 TLS。使用 SIGTERM 或 Ctrl+C 正常停止。

## 导出两文件客户端配置

设置管理员环境变量 NAVI_ADMIN_TOKEN 后执行

```bash
./navi issue --server https://navi.example.org:9450 --ca ca.pem --ttl 6h --output navi.json
```

使用客户端能访问的 HTTPS 地址。公有 CA 签发的证书可省略 `--ca`。私有 CA 文件只放公开证书，内容会嵌入 JSON。命令拒绝覆盖已有文件。每台设备单独生成一份，保留输出的 ID 以便撤销。只把程序和对应的 JSON 私下交给该用户。

签发时在命令末尾加 `--tun`，导出的配置默认启用 TUN。不加时默认为 `auto`。客户端需要 root 或管理员权限，可用 `--no-tun` 临时覆盖。
