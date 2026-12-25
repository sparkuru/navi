# 构建与发布

从仓库根目录运行 Make。Linux 主机需要 Bash、GNU Make、Docker、curl、gzip、unzip 和 sha256sum。hako 以当前用户启动 Go 1.25 Alpine 容器，缓存放在 .devhome。go.mod 的最低 Go 版本为 1.24。

| 命令 | 结果 |
| --- | --- |
| make build | 开发版 ./navi，嵌入本地 core 目录。缺少内核时可设置 MIHOMO_CORE 或使用 PATH 中的 mihomo |
| make release | Linux amd64 的 ./navi，只嵌入 Linux 内核 |
| make windows-amd64 | Windows amd64 的 ./navi.exe，只嵌入 Windows 内核 |
| make dist VERSION=v0.1.0 | 生成两个平台的程序和 dist/SHA256SUMS，版本号为示例 |
| make clean | 移除生成的程序与发布清单，保留内核、缓存和运行数据 |

发布构建固定使用 mihomo v1.19.35。scripts/fetch-core.sh 对下载解压后的程序和已有缓存执行 SHA-256 校验。更新内核时一起更新版本、两平台摘要和文档。若校验失败，先确认来源，再移走不匹配的缓存重新获取。

未指定 VERSION 时使用 Git 描述。发布前运行[测试](testing.md)，然后执行以下命令。

```bash
make dist
(cd dist && sha256sum -c SHA256SUMS)
./dist/navi-linux-amd64 version
```

校验通过后，发布两个程序、SHA256SUMS 和包含 LICENSE、THIRD_PARTY_NOTICES.md、licenses/ 的许可文件包。发布说明中直接列出本版 navi 和 [mihomo 对应源码](THIRD_PARTY_NOTICES.md) 的下载链接，确认下载可用并持续提供。更新内核或依赖时同步更新声明和许可文件。
