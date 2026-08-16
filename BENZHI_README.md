# 评测容器说明

`benzhi.Dockerfile` 与项目 `Dockerfile` 逐字一致，使用相同的 Go 1.26.5 多架构镜像摘要、Go 1.21 模块语言版本、`GOTOOLCHAIN=local`、完整源码和默认 Bash 入口。

```bash
BUILDER=desktop-linux ./build_benzhi_docker.sh hwj-go-0225-benzhi:amd64 linux/amd64
```

该入口只用于隔离评测环境构建。项目的双架构功能验收使用 `build_docker.sh`，环境策略对应的全局 canary 由生产流水线统一复用。
