# 部署与离线验收

## 构建条件

Dockerfile 固定使用 `golang:1.26.5-bookworm` 对应的多架构 manifest 摘要，模块语言版本为 Go 1.21。构建脚本使用本机已有的 buildx builder、基础镜像、模块缓存和编译缓存，并通过 `--network none` 禁止联网下载。

```bash
BUILDER=desktop-linux ./build_docker.sh hwj-go-0225:amd64 linux/amd64
BUILDER=desktop-linux ./build_docker.sh hwj-go-0225:arm64 linux/arm64
```

## 离线验收

以下命令分别核对工具链、平台、测试、构建和健康检查。运行容器时保持断网。

```bash
docker run --rm --platform linux/amd64 --network none hwj-go-0225:amd64 sh -c 'go version && go env GOOS GOARCH GOTOOLCHAIN GOPROXY && go test ./... -count=1 && go build ./...'
docker run --rm --platform linux/arm64 --network none hwj-go-0225:arm64 sh -c 'go version && go env GOOS GOARCH GOTOOLCHAIN GOPROXY && go test ./... -count=1 && go build ./...'
```

需要启动 HTTP 服务时可映射端口并覆盖默认命令：

```bash
docker run --rm --network none -p 8080:8080 hwj-go-0225:amd64 go run ./cmd/server
```

服务本身没有外部依赖，断网会使宿主机无法访问容器外服务，但不影响容器内测试与构建。
