# 本质评测环境说明

## 项目

- 项目编号：`hwj-gowork-0024`
- 项目名称：水下考古器物保管服务
- 项目说明：管理器物出水、保湿容器、库位交接和稳定化观察的中等难度 Go 服务

## 固定环境

- Go toolchain：`go1.26.5`
- go.mod language version：`go 1.21`
- GOTOOLCHAIN：`local`
- 支持平台：`linux/amd64`、`linux/arm64`
- Docker 基础镜像：`golang:1.26.5-bookworm`
- Docker manifest：`golang@sha256:53eeac89074db483fdf0ab3be1df32bf6e47562263d2d0d6baa7f26acb4957dd`

## 构建

```bash
./build_benzhi_docker.sh hwj-gowork-0024:benzhi-amd64 linux/amd64
./build_benzhi_docker.sh hwj-gowork-0024:benzhi-arm64 linux/arm64
```

## 运行

```bash
docker run --rm -it --network none hwj-gowork-0024:benzhi-amd64 bash
```

## 容器内验证

```bash
go version
go env GOTOOLCHAIN GOPROXY GOMODCACHE GOCACHE
go test ./...
go vet ./...
go build ./...
```

---

# 项目 README 同步内容

# 水下考古器物保管服务

本项目是一个基于 Go 标准库的水下考古器物保管服务，提供器物入库、分配保湿容器、跨库房交接、追加稳定化观察以及待处理清单查询等能力。服务使用线程安全的内存存储，所有业务规则在内存中原子执行，适合作为教学或原型项目。

## 主要特性

- 纯标准库 HTTP JSON API，无外部依赖
- 线程安全内存存储，支持并发访问
- 领域实体：器物、出水批次、保湿容器、库房、交接记录、稳定化观察
- 核心状态链：待处理 → 已分配容器 → 稳定化观察中 → 常规保管
- 复合约束：分配容器时同时校验容量与材质兼容性
- 交接原子性：释放原库位并占用目标库位一步完成
- 观察时间严格递增，异常记录重置连续达标次数，转段后禁止补写早期观察
- 待处理清单按风险等级、出水时间和器物编号稳定排序
- 完整单元测试覆盖连续业务链、失败后状态不变、规则交互和清单排序

## 项目结构

```
.
├── cmd/server/main.go          # HTTP 服务入口
├── internal/domain             # 领域模型、常量与错误定义
├── internal/store              # 线程安全内存存储
├── internal/service            # 业务服务层
├── internal/httpapi            # HTTP JSON 接口处理
├── docs/API.md                 # 中文接口与错误说明
├── go.mod
└── README.md
```

## 快速开始

### 运行服务

```bash
go run ./cmd/server
```

默认监听 `:8080`，可通过环境变量 `PORT` 修改。

### 运行测试

```bash
go test ./...
go test -race ./...
go vet ./...
go build ./...
```

### 容器构建

仓库中的 `Dockerfile` 与 `benzhi.Dockerfile` 逐字一致，镜像内保留完整源码和 Go 工具链。使用构建脚本时需要同时指定镜像名称和目标平台：

```bash
./build_docker.sh underwater-conservation:amd64 linux/amd64
./build_docker.sh underwater-conservation:arm64 linux/arm64
```

构建完成后可以在无网络环境中进入容器检查项目：

```bash
docker run --rm -it --network none underwater-conservation:amd64 bash
```

## API 文档

所有接口返回 JSON，成功时返回数据对象，失败时返回 `{"error":"错误信息"}`。

### 创建库房

`POST /warehouses`

请求体：
```json
{
  "name": "一号库房",
  "total_slots": 10
}
```

响应：库房对象。

### 创建保湿容器

`POST /containers`

请求体：
```json
{
  "material": "plastic",
  "capacity": 3,
  "warehouse_id": "wh-1"
}
```

材质可选：`plastic`、`glass`、`metal`、`ceramic`。

### 创建出水批次

`POST /batches`

请求体：
```json
{
  "dived_at": "2024-01-15T10:00:00Z",
  "location": "南海沉船遗址",
  "description": "宋代商船"
}
```

### 器物入库

`POST /artifacts`

请求体：
```json
{
  "name": "青花瓷盘",
  "material": "ceramic",
  "batch_id": "batch-1",
  "risk_level": "high"
}
```

风险等级可选：`low`、`medium`、`high`。

### 分配容器

`POST /artifacts/{artifact_id}/assign-container`

请求体：
```json
{
  "container_id": "cont-1"
}
```

### 跨库房交接

`POST /containers/{container_id}/handover`

请求体：
```json
{
  "to_warehouse_id": "wh-2",
  "operator": "张三"
}
```

### 追加稳定化观察

`POST /artifacts/{artifact_id}/observations`

请求体：
```json
{
  "recorded_at": "2024-02-01T08:30:00Z",
  "moisture_content": 18.5,
  "is_abnormal": false,
  "note": "含水率下降"
}
```

### 查询待处理清单

`GET /artifacts/pending`

返回所有未进入常规保管的器物，按风险等级降序、出水时间升序、器物编号升序排序。

## 业务规则说明

- **容量与材质兼容**：分配容器时，容器剩余容量必须大于 0，且器物材质与容器材质兼容。塑料容器兼容所有材质；玻璃容器兼容玻璃和陶瓷；金属容器仅兼容金属；陶瓷容器仅兼容陶瓷。
- **交接原子性**：交接操作在同一锁内完成源库房库位释放和目标库房库位占用，任何一步失败均不会产生部分更新。
- **观察规则**：观察时间必须严格递增，含水率必须是非负有限数值；含水率不高于 20.0 且未标记其他异常才算达标，否则连续达标计数归零；连续 3 次达标后器物转入常规保管，转入后拒绝任何新观察。
- **待处理清单**：包含状态为 `pending`、`assigned`、`stabilizing` 的所有器物。

## 技术说明

- 语言版本：Go 1.21（go.mod 声明）
- 并发安全：内存存储使用 `sync.RWMutex` 保护，所有写操作在锁内原子完成
- 测试覆盖：正常业务链、失败后状态不变、复合约束、观察规则、清单排序
