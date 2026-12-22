# 架构

`cmd/navi` 是唯一入口，`internal/cli` 根据子命令选择角色。客户端、控制服务和管理工具共享 `internal/proto` 的消息定义。一个版本可以同时部署到多台机器，只有执行 serve 的进程才启动控制服务。

1. 管理员通过 issue 签发限时令牌。control 在 state.json 保存令牌摘要及会话状态。
2. login 通过 session 请求兑换令牌。服务端替换同一令牌的旧会话，relay 分配端口并启动该会话的 mihomo。
3. 客户端 app 使用 configgen 生成本地配置，启动 mihomo。应用流量通过本地代理或 TUN 进入中继。HTTPS 控制连接负责兑换、续租和关闭会话。
4. 主动退出、撤销或租约超时都会触发资源回收。重启时服务端把残留活动会话标记为结束。不要让多个服务端共享同一个状态目录。

assets 和 core 管理内嵌资源及内核提取。credentials 管理客户端登录信息，state 管理运行状态，sysproxy 和 childguard 处理操作系统相关行为。
