# pkg/options 配置项说明

`pkg/options` 提供所有基础服务与中间件的标准配置结构体，统一实现 `IOptions` 接口：

```go
type IOptions interface {
    Validate() []error
    AddFlags(fs *pflag.FlagSet, fullPrefix string)
}
```

每个配置项均支持命令行 Flag（`pflag`）与配置文件反序列化（`json` / `mapstructure`），多数还内置了直接构造对应客户端或初始化全局实例的方法（如 `NewDB`、`NewClient`、`Apply`、`Shutdown`）。

---

## 1. 服务端监听与入口

| 结构体 | 文件 | 对应服务 | 底层库 / 依赖 | 说明 |
| :--- | :--- | :--- | :--- | :--- |
| `ServerOptions` | `server_options.go` | 聚合服务端配置 | `pflag` | 聚合 `SlogOptions`、`InsecureServing`、`SecureServing`、`GRPC`、`Health`，可直接传入 `app.WithOptions` 与 `server.NewConfig` |
| `InsecureServingOptions` | `insecure_serving.go` | 明文 HTTP 服务 | 标准库 `net/http` | 配置 HTTP 监听地址（默认 `:8080`）与读写超时 |
| `SecureServingOptions` | `secure_serving.go` | HTTPS 服务 | 标准库 `crypto/tls` | 内嵌 `TLSOptions`，配置 HTTPS 监听地址（默认 `:443`）与 TLS 证书 |
| `GRPCOptions` | `grpc_options.go` | gRPC 服务 | `google.golang.org/grpc` | 配置 gRPC 网络协议（`tcp`）、监听地址（默认 `0.0.0.0:39090`）与超时 |
| `TLSOptions` | `tls_options.go` | TLS/mTLS 通信 | 标准库 `crypto/tls` | 智能模式：CA/Cert/Key 支持文件路径或 PEM/Base64 原文，提供 `MustTLSConfig()` |
| `HealthOptions` | `health_options.go` | 健康检查服务 | `gorilla/mux` | 配置 `/healthz` 监听地址、路径及 pprof 开关 |

## 2. 数据库与缓存存储

| 结构体 | 文件 | 对应中间件 / 服务 | 底层 SDK | 说明 |
| :--- | :--- | :--- | :--- | :--- |
| `MySQLOptions` | `mysql_options.go` | MySQL | `gorm.io/gorm` + `gorm.io/driver/mysql` | 配置连接地址、凭据、连接池与 GORM `slog` 日志级别 |
| `PostgreSQLOptions` | `postgresql_options.go` | PostgreSQL | `gorm.io/gorm` + `gorm.io/driver/postgres` | 支持 `sslmode`、`search-path`、连接池及 GORM `slog` 日志 |
| `SQLiteOptions` | `sqlite_options.go` | SQLite | `gorm.io/gorm` + `gorm.io/driver/sqlite` | 配置本地数据库文件路径（默认 `./data/sqlite.db`）与连接池 |
| `RedisOptions` | `redis_options.go` | Redis | `github.com/redis/go-redis/v9` | 支持单机/连接池、超时及可选 Tracing Hook（`rediscensus`） |
| `MongoOptions` | `mongo_options.go` | MongoDB | `go.mongodb.org/mongo-driver` | 配置 URI、库名、集合名、凭据、超时与 `TLSOptions` |
| `FluxOptions` | `flux_options.go` | 本地内存缓存（Flux） | `github.com/dgraph-io/ristretto/v2` | 配置 `pkg/flux` 缓存容量、TTL、异步刷新模式与并发度 |

## 3. 服务注册与发现

| 结构体 | 文件 | 对应中间件 / 服务 | 底层 SDK | 说明 |
| :--- | :--- | :--- | :--- | :--- |
| `EtcdOptions` | `etcd_options.go` | Etcd | `go.etcd.io/etcd/client/v3` + `kratos/contrib/registry/etcd/v2` | 支持多 Endpoints、认证、TLS 及 Kratos `registry.Registrar` 构建 |
| `ConsulOptions` | `consul_options.go` | Consul | `github.com/hashicorp/consul/api` + `kratos/contrib/registry/consul/v2` | 配置 Consul 地址、协议与服务注册元数据 |
| `NacosOptions` | `nacos_options.go` | Nacos | `github.com/nacos-group/nacos-sdk-go/v2` + `kratos/contrib/registry/nacos/v2` | 配置 Endpoints、Namespace、Group、Cluster 与超时 |
| `EurekaOptions` | `eureka_options.go` | Eureka | `kratos/contrib/registry/eureka/v2` | 配置 Eureka 地址、心跳间隔、App 与实例标识 |
| `PolarisOptions` | `polaris_options.go` | 北极星（PolarisMesh） | `github.com/polarismesh/polaris-go` | 配置服务地址、Provider（Namespace/Service/Token/Heartbeat/TTL/地域标签） |

## 4. 消息队列

| 结构体 | 文件 | 对应中间件 / 服务 | 底层 SDK | 说明 |
| :--- | :--- | :--- | :--- | :--- |
| `KafkaOptions` | `kafka_options.go` | Apache Kafka | `github.com/twmb/franz-go/pkg/kgo` | 支持 `WriterOptions` / `ReaderOptions`、SASL（PLAIN/SCRAM）、压缩与 TLS |
| `RabbitMQOptions` | `rabbitmq_options.go` | RabbitMQ | `github.com/rabbitmq/amqp091-go` | 配置 AMQP URL、Exchange、ExchangeType、Queue、RoutingKey |
| `NSQOptions` | `nsq_options.go` | NSQ | `github.com/nsqio/go-nsq` | 配置 NSQ 生产/消费地址与 Topic/Channel 参数 |

## 5. 日志与可观测性

| 结构体 | 文件 | 对应组件 / 服务 | 底层 SDK | 说明 |
| :--- | :--- | :--- | :--- | :--- |
| `SlogxOptions` | `slogx_options.go` | `slogx` / VictoriaLogs / OTLP | `github.com/kart-io/slogx` | 推荐日志方案：支持敏感信息脱敏、短路径 caller、Error 堆栈、OTLP HTTP 日志导出，实现 `Apply()` 与 `Shutdown(ctx)`（可配合 `app.WithSlogxOptions`） |
| `SlogOptions` | `slog_options.go` | Go 标准库 `log/slog` | 标准库 `log/slog` + `otel/trace` | 支持 json/text 输出、时间格式与 TraceID/SpanID 注入 |
| `LogOptions` | `klog_options.go` | Kubernetes `klog` | `k8s.io/component-base/logs/api/v1` | 配置 klog 格式、刷新频率与 Verbosity 级别 |
| `OTelOptions` | `otel_options.go` | OpenTelemetry Collector / Prometheus | `go.opentelemetry.io/otel`（Trace/Metric/Log） | 统一初始化 OTel Traces、Metrics、Logs Provider 与导出模式 |
| `JaegerOptions` | `jaeger_options.go` | Jaeger / OTLP Trace | `otel/exporters/otlp/otlptrace/otlptracegrpc` | 配置链路追踪服务名、环境与 OTLP gRPC 上报地址 |
| `ObservabilityOptions` | `observability_options.go` | Prometheus + pprof | `prometheus/client_golang` | 暴露 `/metrics` 与可选 `/debug/pprof` 端点 |
| `MetricsOptions` | `metrics_options.go` | K8s 风格指标控制 | `k8s.io/component-base/metrics` | 控制隐藏指标版本、禁用指标列表与标签白名单 |

## 6. 安全、外部客户端与任务调度

| 结构体 | 文件 | 对应组件 / 服务 | 底层 SDK | 说明 |
| :--- | :--- | :--- | :--- | :--- |
| `JWTOptions` | `jwt_options.go` | JWT 认证 | `govalidator`（配合 `pkg/authn/jwt`） | 配置 Realm、签名密钥、过期时间、最大刷新时间与签名算法 |
| `ClientCertAuthenticationOptions` | `authentication_options.go` | mTLS 客户端证书认证 | 标准库 | 配置校验客户端证书的 CA 文件路径 |
| `AWSSecretManagerOptions` | `awssecretmanager_options.go` | AWS Secrets Manager | —（纯配置） | 配置 AWS Region 与 Secret Name |
| `LLMOptions` | `llm_options.go` | LLM / Embedding 模型服务 | —（纯配置，可对接 `goagent/llm`） | 通用大模型与向量化配置（Provider/APIKey/BaseURL/Model/Embedding/Temperature/Timeout/Streaming 等） |
| `RestyOptions` | `resty_options.go` | 外部 HTTP 服务调用 | `resty.dev/v3` + `otel` + `jwt/v5` | 构造带重试、超时、认证（Basic/Token/JWT）、OTel 链路透传与 `slog` 日志的 Resty 客户端 |
| `WatchOptions` | `watch_options.go` | 后台 Watch 任务框架 | 配合 `pkg/watch` | 配置分布式锁名、并发度、最大 Worker 数、禁用列表与健康检查端口 |
