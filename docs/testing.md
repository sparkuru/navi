# 测试

```bash
make core-linux-amd64
make test
make vet
make integration
```

前两步确保需要 mihomo 的 Go 测试能够实际执行。缺少内核时部分测试会跳过。Go 测试包含配置生成、凭据权限、租约、进程回收和经真实代理访问本地 HTTP 服务后撤销令牌的流程。运行单个用例可用 `./hako go test ./internal/app -run '^TestTokenRunRevoke$' -v`。

make integration 还需要 Docker Compose v2、OpenSSL、curl 和 jq。它从 Linux 发布程序构建镜像，用独立 Compose 项目、临时目录、自签证书和随机回环端口检查 HTTPS、未授权访问、令牌签发、重启持久化、中继创建和撤销。退出时清理项目。端口被占用时换一组空闲端口重试。

容器测试不修改本机代理，也不验证公网、防火墙或 Windows 行为。Windows 发布前应在目标机器上验证登录、代理恢复及 TUN 退出。
