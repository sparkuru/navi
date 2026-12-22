# navi

- 保持单一 Go module 与 cmd/navi 入口。子命令放在 internal/cli，客户端和服务端共用 internal/proto。
- 使用 ./hako 运行 Go 工具。修改共享逻辑时先准备 Linux 内核，再运行 make test 和 make vet。部署相关改动用 make integration 验证。
- 修改 CLI 参数、环境变量和端口时，同步更新帮助、示例和 docs。
- 不提交令牌、私钥、运行状态、内核、构建缓存或发布产物。
