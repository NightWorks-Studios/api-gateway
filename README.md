# API Gateway

通用型 HTTP API 聚合与商业化网关，基于 Go 与内嵌 React 控制台编译为单二进制文件，开箱即用。

> [!WARNING]
> 警告!这个项目是AI写的，可以算作AI Slop，请不要在商业环境使用这个项目，我无法保证这个项目不存在安全漏洞，如发现漏洞请通过Security反馈，不要在公开的issue或pr中披露。

## 核心特性

- **动态路由与请求改写**：支持精确路径、路径参数与通配符路由，支持路径改写、Header/Query 注入与上游鉴权（Bearer / API Key / Basic），内置单趟模板防注入与路径穿越防护。
- **多上游负载与熔断**：支持优先级 + 权重路由、熔断器、并发控制与安全拨号（拦截云元数据与链路本地地址 SSRF）。
- **精细化鉴权、限流与计费**：支持单 Key 限额、路由白名单、IP/CIDR 白名单、QPS/RPM/RPD 限流、分组接口专属限流、按次/按成功条件（HTTP 状态码 + JSON 路径匹配 + Gzip 透明解压）自动计费与失败自动退款。
- **完整 Web 控制台**：内置管理员后台与用户自助门户（API Key 管理、兑换码充值、调用日志与 CSV 导出、趋势统计、在线接口调试、审计日志与站点配置）。
- **零外部依赖部署**：默认内置纯 Go SQLite 与内存限流/缓存，同时支持 MySQL / PostgreSQL，可单二进制或 Docker 容器运行。

## 快速开始

### 本地源码构建

```bash
# 1. 构建前端控制台
cd web
npm install
npm run build
cd ..

# 2. 编译单二进制
go build -trimpath -ldflags="-s -w" -o bin/api-gateway ./cmd/server

# 3. 启动（默认监听 :8080，控制台 /console）
./bin/api-gateway
```

### Docker Compose

```bash
GW_ADMIN_SECRET="your-strong-random-secret" \
GW_DEFAULT_ADMIN_PASSWORD="your-initial-admin-password" \
docker compose up -d --build
```

## 环境变量

| 变量名 | 说明 | 默认值 |
| --- | --- | --- |
| `GW_LISTEN` | 监听地址 | `:8080` |
| `GW_CONSOLE_PREFIX` | Web 控制台路径前缀 | `/console` |
| `GW_DB_DRIVER` | 数据库驱动 (`sqlite` / `mysql` / `postgres`) | `sqlite` |
| `GW_DB_DSN` | 数据库连接串 | `data/gateway.db` |
| `GW_ADMIN_SECRET` | 控制台 Token 签名密钥 | 启动随机生成 |
| `GW_DEFAULT_ADMIN_PASSWORD` | 首次初始化管理员密码 | `admin123`（请及时修改） |
| `GW_TRUSTED_PROXIES` | 受信反代 IP/CIDR（逗号分隔） | 空（仅信任直连 IP） |
| `GW_ALLOWED_ORIGINS` | 允许跨域的 Origin 白名单（逗号分隔） | 空（默认同源） |

## 自动构建与发布（GitHub Actions）

项目已配置 `.github/workflows/build.yml`：
- 推送到 `main` 或提交 PR 时自动执行前端构建、`go vet`、`go test -race` 及多平台交叉编译（`linux/amd64`、`linux/arm64`、`windows/amd64`、`windows/arm64`）并上传构建产物。
- 推送 `v*` 标签（如 `git tag v1.0.0 && git push origin v1.0.0`）时自动发布 GitHub Release 并附带 `SHA256SUMS.txt`。
