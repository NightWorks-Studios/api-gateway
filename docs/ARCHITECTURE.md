# 通用 API 聚合网关架构设计文档

## 1. 项目定位与核心目标

本项目是一个面向通用 HTTP/REST API 的聚合与商业化网关，参考 New API 的管理与运维体验，将多个异构上游 API 统一映射到网关的不同路径（Path）下，提供用户体系、API Key 管理、细粒度计费、限流配额以及全动态 Web 配置能力。

核心设计原则：
- **单机零依赖开箱即用**：默认使用嵌入式 SQLite + 进程内内存状态引擎，单二进制即可启动，**Redis 为可选组件**，仅在多节点集群部署时启用。
- **多数据库驱动兼容**：通过统一的 GORM 抽象层支持 `SQLite`（纯 Go 驱动，无 CGO 依赖）、`PostgreSQL` 与 `MySQL`。
- **Web 面板全动态热更新**：上游服务、路径映射、Header/Query 改写规则、计费策略均支持在 Web 面板实时增删改，零停机生效。
- **数据面与控制面解耦**：热路径不查主库、不加全局锁，配置变更通过不可变快照原子切换。

---

## 2. 总体架构与基础设施抽象

### 2.1 双平面架构
- **控制面（Control Plane）**：挂载在 `/admin/*` 路径下，基于 `gin` 实现用户、Key、上游、路由、映射、账单和系统设置 API；前端静态文件通过 Go `//go:embed` 打入二进制。
- **数据面（Data Plane）**：接管业务流量路径，基于标准库 `net/http` + `httputil.ReverseProxy` + 自研不可变 Radix 路由树，与控制面路由完全隔离。

### 2.2 可插拔状态层（Memory / Redis 双驱动）

所有有状态的运行时组件均面向接口编程，根据配置文件中的 `store.driver`（`memory` 或 `redis`）自动装配：

| 接口 | 单机模式（`memory`，默认） | 集群模式（`redis`，可选） |
| :--- | :--- | :--- |
| `CacheStore` | 进程内 TTL + LRU 缓存（缓存 Key、User、Group） | L1 本地短缓存 + L2 Redis 缓存 |
| `RateLimiter` | 分片锁内存滑动窗口/令牌桶（RPM / QPS） | Redis + Lua 原子滑动窗口 |
| `QuotaGuard` | 按 `user_id` 分片的内存互斥锁 + 原子预扣/退费 | Redis + Lua 原子预扣/退费 + 异步对账 |
| `EventBus` | 进程内同步/异步回调函数触发配置重载 | Redis Pub/Sub 广播配置版本号触发各节点重载 |

### 2.3 多数据库驱动支持
- **SQLite（默认）**：使用纯 Go 驱动（如 `github.com/glebarez/sqlite`），无需安装 GCC/CGO，开启 WAL 模式提升并发读性能。
- **PostgreSQL / MySQL**：通过标准 GORM 驱动切换，适合生产环境高并发写入与复杂统计。
- **跨库兼容性约定**：
  - 复杂规则字段（`TransformSpec`、`BillingSpec`、白名单数组）统一实现 `driver.Valuer` / `sql.Scanner` 序列化为 JSON 存储，不依赖特定数据库方言函数。
  - **金额统一使用 `int64` 微元单位**（`1 元 = 1,000,000 微元`），彻底避免浮点精度误差与不同数据库 `DECIMAL` 差异。

---

## 3. 核心领域模型与表结构概览

### 3.1 路由与上游域
1. **`upstreams`（上游服务/账号池）**
   - `id`, `name`, `base_url`（如 `https://api.vendor.com`）
   - `auth_type`（`none` / `bearer` / `api_key_header` / `api_key_query` / `basic`）
   - `auth_config`（JSON：凭据、自定义头名、附加变量，用于改写模板引用）
   - `default_headers`（JSON：全局附加请求头）、`default_query`（JSON：全局附加查询参数）
   - `timeout_ms`、`max_retries`、`max_concurrency`、`cb_fail_threshold`（熔断阈值）
   - `status`（启用/禁用/自动熔断）、`created_at`, `updated_at`

2. **`routes`（网关对外暴露路径）**
   - `id`, `name`, `path`（如 `/v1/weather/:city` 或 `/v1/ocr/*filepath`）
   - `methods`（JSON 数组，如 `["GET", "POST"]`，空表示全放行）
   - `require_auth`（是否要求网关 API Key）
   - `billing_spec`（JSON：计费模式、单价微元、扣费判定条件）
   - `rate_limit_rpm`、`rate_limit_qps`（路由级默认限流）
   - `status`、`description`、`created_at`, `updated_at`

3. **`route_bindings`（路径到上游的映射与改写规则，支持一对多）**
   - `id`, `route_id`, `upstream_id`
   - `priority`（优先级，数值越大越优先，用于主备降级）
   - `weight`（同优先级下的加权轮询权重）
   - `transform_spec`（JSON：目标路径改写、Header/Query 透传与改写规则）
   - `cost_price`（上游单次成本微元，用于后台利润核算）
   - `status`、`created_at`, `updated_at`

### 3.2 用户、Key 与账务域
4. **`user_groups`（用户分组与折扣）**
   - `id`, `name`, `discount_rate`（万分比整数，如 `10000` 表示原价，`8000` 表示 8 折）、`default_rpm`

5. **`users`（用户表）**
   - `id`, `username`, `password_hash`, `email`, `role`（`admin` / `user`）
   - `group_id`, `balance`（当前余额，微元 `int64`）、`used_quota`（累计消费，微元）
   - `status`、`created_at`, `updated_at`

6. **`api_keys`（网关密钥表）**
   - `id`, `user_id`, `name`, `key_prefix`（明文前缀便于展示）, `key_hash`（SHA-256 哈希，避免明文存库）
   - `quota_limit`（Key 级总额度上限，`-1` 表示不限）、`quota_used`
   - `allowed_routes`（JSON 数组：允许访问的 `route_id` 白名单，空表示不限）
   - `ip_whitelist`（JSON 数组：CIDR/IP 白名单）
   - `rate_limit_rpm`、`rate_limit_qps`、`expires_at`、`status`

7. **`usage_logs`（调用与计费明细）**
   - `id`, `request_id`, `user_id`, `api_key_id`, `route_id`, `upstream_id`, `binding_id`
   - `method`, `request_path`, `upstream_status`, `gateway_status`
   - `charged`（bool）、`charge_amount`（实扣微元）、`cost_amount`（成本微元）
   - `latency_ms`, `client_ip`, `error_message`, `created_at`

8. **`billing_transactions` & `redemption_codes`**
   - 记录充值、兑换码兑换、人工调账和按周期汇总的扣费流水，确保账务可追溯与对账。

---

## 4. 动态改写与计费规则规范

### 4.1 请求改写规则（`TransformSpec`）
挂载在 `route_bindings` 上，控制路径、请求头与查询参数的透传与改写：

- **Path 改写（`path_rewrite`）**：
  - `exact`：替换为固定上游路径（如 `/api/v2/weather`）。
  - `prefix_strip`：剥离网关路径前缀后拼接到上游基础路径。
  - `template`：支持模板变量替换（如 `/api/v2/items/${param.id}` 或 `${wildcard}`）。
- **Header 规则（`headers`）**：
  - `passthrough_all`（bool）与 `passthrough`（白名单数组）。
  - `drop`：默认剥离客户端网关鉴权头，防止向第三方上游泄露用户密钥。
  - `set`：注入固定值或上游凭据变量（如 `${upstream.secret}`）。
  - `rename`：请求头重命名映射。
- **Query 规则（`query`）**：
  - 支持 `passthrough_all`、`passthrough`、`drop`、`set`、`rename`，逻辑与 Header 对齐。

### 4.2 计费与判定规则（`BillingSpec`）
挂载在 `routes` 上，支持多种通用 API 计费场景：

- **计费模式（`mode`）**：`free`（免费）、`per_request`（按次计费，按 `user_group.discount_rate` 折算）；预留 `per_kb`（按响应字节数）与 `per_item`（按响应数组长度）扩展位。
- **扣费判定（`charge_condition`）**：
  - `http_status`：允许计费的上游 HTTP 状态码白名单（默认 `[200]`）。
  - `json_match`：可选业务码判定（`path` / `operator` / `value`），通过 `tidwall/gjson` 零反射提取字段比对。
  - `max_inspect_bytes`：当启用 `json_match` 时限量读取响应体（默认 2MB 防 OOM）；未启用时直接流式透传，零额外内存开销。

---

## 5. 热路径请求管线与配置热更新

### 5.1 不可变路由快照（热更新零锁切换）
由于常规 Web 框架的路由树不支持运行时并发增删改，数据面维护一份只读的 `RouterSnapshot`（包含编译后的 Radix 路由树、Upstream 池和 Binding 映射），通过 `atomic.Pointer` 持有：
1. Web 面板保存路由、上游或映射配置至数据库。
2. 触发 `EventBus` 发布配置重载事件。
3. 单机模式直接重建新快照并原子替换；多机模式通过 Redis Pub/Sub 通知所有节点各自重建快照。

### 5.2 单次请求执行流程
1. **路由匹配**：从原子快照中按 `Method + Path` 匹配 `Route` 并提取路径参数。
2. **鉴权与准入**：提取网关 Key（Header 或 Query），经 `CacheStore` 校验有效性、过期时间、IP 白名单及 `allowed_routes`。
3. **限流与额度预扣**：通过 `RateLimiter` 校验 RPM/QPS，再通过 `QuotaGuard` 校验并预扣单次费用（防止高并发超扣）。
4. **上游调度**：从该 Route 的 `RouteBinding` 中按 `Priority` 降序、同级按 `Weight` 加权选择健康上游（跳过熔断节点）。
5. **请求改写**：执行 `TransformSpec`，拼接上游 `base_url` 与重写后的路径，应用 Header/Query 过滤与注入。
6. **代理转发与结算**：使用共享连接池的 `httputil.ReverseProxy` 转发；响应返回后按 `BillingSpec` 判定是否实扣，未命中扣费条件则退还预扣额度，最后异步批量写入 `usage_logs` 并同步数据库余额。

---

## 6. 项目目录规划与分阶段实施路线

```text
api-gateway/
├── cmd/server/              # 程序入口，挂载控制面与数据面
├── configs/                 # config.example.yaml（数据库/状态层/端口配置）
├── docs/                    # 架构与接口设计文档
├── internal/
│   ├── config/              # 配置加载（YAML + 环境变量覆盖）
│   ├── model/               # GORM 模型、跨库 JSON 字段类型、Spec 定义
│   ├── database/            # SQLite / PostgreSQL / MySQL 驱动初始化与迁移
│   ├── store/               # CacheStore / RateLimiter / QuotaGuard / EventBus 接口
│   │   ├── memory/          # 默认单机纯内存实现（零外部依赖）
│   │   └── redis/           # 可选多机集群 Redis 实现
│   ├── gateway/             # 数据面核心（快照、Radix 路由、调度熔断、改写、代理）
│   ├── billing/             # 计费判定、预扣退费协调、异步批量日志 Worker
│   └── admin/               # 控制面 REST API（用户、Key、上游、路由、映射、账单）
└── web/                     # 管理面板前端源码与嵌入资源（embed.FS）
```

### 开发里程碑
- **M1（基础骨架与存储层）**：`go.mod` 初始化、多数据库驱动适配（SQLite/PG/MySQL）、全部 GORM 模型与自动迁移、配置系统。
- **M2（数据面核心引擎）**：动态 Radix 路由树、不可变快照热更新、`TransformSpec` 改写引擎、上游调度与 `ReverseProxy` 转发（附单元测试）。
- **M3（鉴权、限流与计费）**：`memory` 驱动的缓存/限流/额度预扣引擎、API Key 鉴权中间件、`gjson` 业务码计费判定与异步批量日志落库。
- **M4（控制面与集群扩展）**：Admin REST API、Web 管理面板内嵌、`redis` 集群驱动实现。
