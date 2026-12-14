# gokit

Go 后端服务基础设施公共库套件（`github.com/kart-io/gokit`）。

## 目录结构与模块说明

### 1. 应用框架与服务层

| 目录 | 说明 |
| :--- | :--- |
| `pkg/app` | 应用启动框架，集成 Cobra/Viper 配置加载、远端配置热更新、信号处理、优雅关停（`Shutdowner`）、健康检查，支持 `WithSlogOptions` 与 `WithSlogxOptions` |
| `pkg/server` | 统一 `Server` 接口（`Run` / `GracefulStop`），内置 HTTP/HTTPS（`HTTPServer`）、gRPC（`GRPCServer`）、组合服务（`GenericAPIServer`）、gRPC-Gateway（`GRPCGatewayServer`）、Kratos（`KratosServer`）、Polaris gRPC（`PolarisServer`） |
| `pkg/options` | 统一配置项集合（实现 `IOptions`：`AddFlags` / `Validate`），覆盖服务监听、数据库、注册中心、MQ、日志、可观测性与安全认证，详见 [pkg/options/README.md](pkg/options/README.md) |
| `pkg/core` | HTTP/gRPC 通用请求绑定、参数校验与统一响应封装 |
| `pkg/binding` | 请求参数绑定扩展 |
| `pkg/middleware` | 通用中间件，包含 `gin/` 与 `grpc/` 两个子包 |
| `pkg/cli` | CLI 命令行工具辅助库（`cli/`、`genericclioptions/`、`templates/`） |

### 2. 数据存储、缓存与分布式协调

| 目录 | 说明 |
| :--- | :--- |
| `pkg/db` | 数据库与缓存连接工厂，支持 MySQL、PostgreSQL、SQLite（GORM）、Redis、MongoDB 及 GORM 插件 |
| `pkg/store` | 基于 GORM 的泛型仓储基类 `Store[T]`，提供 `where/` 查询构造器、`registry/` 自动迁移注册与 `logger/` 仓储日志适配 |
| `pkg/distlock` | 统一分布式锁接口，支持 Redis、GORM（MySQL/PostgreSQL）、Etcd、Consul、MongoDB、Memcached、ZooKeeper、Noop 8 种后端 |
| `pkg/flux` | 基于 `dgraph-io/ristretto/v2` 的高性能本地内存缓存与异步刷新框架 |
| `pkg/astore` | 读多写少数据的不可变内存快照存储（Atomic Store，支持定时刷新、TTL 懒刷新与 `singleflight`） |
| `pkg/watch` | 分布式定时/监听任务框架（`initializer/`、`manager/`、`registry/`、`logger/`），集成 Cron、限流与分布式选主 |

### 3. 日志与可观测性

| 目录 | 说明 |
| :--- | :--- |
| `pkg/logger` | 统一结构化日志接口 `logger.Logger` 及多生态适配器：`slog/`、`slogx/`（`github.com/kart-io/slogx`）、`onex/`、`empty/`、`gorm/empty/`、`klog/{kratos,store}/`、`slog/{breeze,gorm,kratos,lark,resty,store}/` |
| `pkg/otel` | OpenTelemetry 辅助导出器（`emptyexporter/`、`exporter/empty/`） |
| `pkg/otelslog` | OpenTelemetry Logs 与 Go 标准库 `log/slog` 桥接 Handler |

### 4. 安全、认证与错误处理

| 目录 | 说明 |
| :--- | :--- |
| `pkg/aksk` | AK/SK 签名与鉴权工具 |
| `pkg/authn` | 身份认证接口及 JWT 实现（`jwt/`，支持 Redis Token 存储） |
| `pkg/authz` | 基于 Casbin（`casbin/v2` + `gorm-adapter/v3`）的 RBAC/ABAC 权限校验 |
| `pkg/token` | Token 签发与解析工具（兼容 HTTP/gRPC 上下文） |
| `pkg/errorsx` | 结构化业务错误码定义，支持 HTTP 状态码与 gRPC/Kratos 状态码互转 |
| `pkg/validation` | 通用参数校验封装 |

### 5. 服务治理与通用工具

| 目录 | 说明 |
| :--- | :--- |
| `pkg/polaris` | 北极星（PolarisMesh）客户端封装 |
| `pkg/polarismesh` | 本地适配的 `grpc-go-polaris`（补齐新版 gRPC `balancer.Balancer.ExitIdle()`）与 `specification`（修正 `auth.proto` 注册名冲突） |
| `pkg/i18n` | 基于 `go-i18n/v2` 的国际化翻译与 Context 透传工具（支持 YAML/JSON/TOML 及 `embed.FS`） |
| `pkg/id` | 分布式 ID 生成器（Sonyflake 等） |
| `pkg/rid` | 带前缀的资源唯一 ID（Resource ID）生成器 |
| `pkg/ptr` | 泛型指针转换辅助函数 |
| `pkg/version` | 构建版本信息定义与格式化输出 |
| `pkg/util` | 常用基础工具集：`controller/`、`file/`、`gen/`、`ip/`、`lint/`、`pagination/`、`reflect/`、`retry/`、`secret/`、`strings/`、`version/` |

---

## `pkg/options` 中间件与服务对照

完整的配置项、对应中间件/服务以及底层 SDK 对照表请查阅：👉 **[pkg/options/README.md](pkg/options/README.md)**。

## Polaris 与 Etcd 共存说明

- 本仓库已将 `grpc-go-polaris` 内嵌为普通子包（`pkg/polarismesh/grpc-go-polaris`）并补齐 `ExitIdle()`，以兼容新版 `google.golang.org/grpc`。
- 若下游项目**在同一进程中同时引入 `etcd/client/v3` 与 `polaris-go`**，可在下游 `go.mod` 中复写 `github.com/polarismesh/specification`（避免 `auth.proto` 全局注册冲突），或设置环境变量 `GOLANG_PROTOBUF_REGISTRATION_CONFLICT=warn`。
