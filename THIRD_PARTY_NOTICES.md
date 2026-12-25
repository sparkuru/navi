# 第三方声明与对应源码

navi 自有代码采用 [GPL-3.0-only](LICENSE)。在 [navi 发布页](https://github.com/sparkuru/navi/releases) 选择与程序版本一致的标签，下载 Source code 获取源码及[构建说明](docs/build.md)。

## mihomo v1.19.35

Linux 和 Windows amd64 发布程序分别内嵌 [MetaCubeX/mihomo 的官方可执行文件](https://github.com/MetaCubeX/mihomo/releases/tag/v1.19.35)，未经修改。运行时以独立进程启动。

- [GPL 第 3 版全文](LICENSE)及[上游许可声明](https://github.com/MetaCubeX/mihomo/blob/v1.19.35/LICENSE)
- [下载对应源码及构建脚本](https://github.com/MetaCubeX/mihomo/archive/refs/tags/v1.19.35.tar.gz)
- [navi 获取和校验内核的脚本](scripts/fetch-core.sh)

## Go 及依赖

- Go 标准库和运行时使用 [Go 许可证](licenses/Go-LICENSE)。
- golang.org/x/sys v0.35.0 使用 [BSD 许可证](licenses/x-sys-LICENSE)。
- gopkg.in/yaml.v3 v3.0.1 各文件分别适用 MIT 或 Apache License 2.0，详见[许可范围](licenses/yaml-LICENSE)、[版权声明](licenses/yaml-NOTICE)和 [Apache License 2.0 全文](licenses/Apache-2.0.txt)。
