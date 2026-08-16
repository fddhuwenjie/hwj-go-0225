# 现场工单派发服务

这是一个使用 Go 标准库实现的内存型现场工单派发服务。服务登记工程师的技能、区域与 UTC 班次，按工单优先级和工程师已完成工单数自动派发，并支持领取、接单、转派、暂停、恢复和完成。所有状态更新都在同一个临界区内完成，并发领取同一工单时只会有一个请求成功。

## 本地运行

项目要求 Go 1.21 语言版本，生产容器使用 Go 1.26.5 工具链并设置 `GOTOOLCHAIN=local`。

```bash
GOTOOLCHAIN=local go test ./...
GOTOOLCHAIN=local go run ./cmd/server
```

默认监听 `:8080`，可通过 `LISTEN_ADDR` 修改。健康检查为 `GET /healthz`。

## 业务规则

- 工单优先级范围为 1 到 5，数字越大越优先；同优先级按创建时间和工单 ID 稳定排序。
- 自动派发只选择技能、区域和当前 UTC 班次匹配且没有活动工单的工程师，再按已完成工单数和工程师 ID 选择。
- 班次使用当天分钟数表示，起止相同代表全天；开始值大于结束值代表跨午夜班次。
- 响应时长从创建计算到接单，处理时长从接单计算到完成并扣除暂停时段。
- 服务数据保存在进程内，重启后不会保留。

接口与示例见 [接口说明](docs/API.md)，容器构建和离线验收见 [部署说明](docs/DEPLOYMENT.md)。

## 容器

仓库中的 `Dockerfile` 锁定官方多架构 Go 镜像摘要，最终镜像保留完整源码和 Go 工具链。构建脚本默认使用本机 `default` buildx builder；流水线可通过 `BUILDER` 选择已经预热基础镜像和缓存的 builder。

```bash
BUILDER=desktop-linux ./build_docker.sh hwj-go-0225:amd64 linux/amd64
BUILDER=desktop-linux ./build_docker.sh hwj-go-0225:arm64 linux/arm64
```

构建使用 `--network none`。如果基础镜像或构建缓存缺失，构建会直接失败，不会联网补取。
