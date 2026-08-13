# BEpusdt 支付接入

Sub2API 与 BEpusdt 应作为两个独立服务部署。Sub2API 通过 BEpusdt HTTP API
创建、查询和取消订单，BEpusdt 通过 Sub2API 的公开 Webhook 回传链上支付结果。

## 部署关系

```text
用户浏览器 ──支付跳转──> BEpusdt 收银台
     │                         │
     │                         └──支付回调──> Sub2API Webhook
     └────创建/查询订单───────> Sub2API ─────> BEpusdt API
```

两边不共享数据库、Redis 或文件目录。BEpusdt 的收款地址、RPC 和区块扫描均在
BEpusdt 自身配置；Sub2API 只保存 API 地址和对接令牌。

## BEpusdt 侧

1. 按 BEpusdt 官方文档独立部署并完成初始化。
2. 配置收款钱包、区块 RPC、汇率和订单超时。
3. 在“系统管理 → 基本设置 → API 设置”复制“对接令牌”。
4. 建议通过 HTTPS 域名提供服务，例如 `https://pay.example.com`。
5. 确保 BEpusdt 能访问 Sub2API 的公开回调地址。

BEpusdt 官方 Docker 快速启动示例：

```bash
docker run -d --name bepusdt --restart=unless-stopped \
  -p 8080:8080 \
  -v /opt/bepusdt:/var/lib/bepusdt \
  v03413/bepusdt:latest
```

本仓库的 Docker Compose 已把 BEpusdt 作为独立容器一并启动，默认对外端口为
`8081`，避免与 Sub2API 的 `8080` 冲突。使用同一 Compose 时，Sub2API 中的
API 基础地址可填写 `http://bepusdt:8080`。同时必须在 BEpusdt 后台把“应用 URI”
设置为用户浏览器能够访问的地址，例如 `https://pay.example.com` 或
`http://服务器IP:8081`，否则返回的收银台链接可能包含容器内部主机名。

生产环境应按官方文档配置 HTTPS 反向代理和备份，并通过 `BEPUSDT_IMAGE` 固定
经过验证的镜像版本，而不是长期使用 `latest`。

## 从官方 Sub2API 切换到本版本

切换前先备份 Sub2API 数据库、配置文件和数据卷。切换只需要替换程序或容器镜像，
不需要重新初始化数据库：

- Docker Compose 用户：将 `sub2api` 服务的镜像改为
  `hematomaleap/sub2api:latest`，然后执行
  `docker compose pull sub2api` 和 `docker compose up -d --no-deps sub2api`。
- `docker run` 用户：保留原来的环境变量、网络和数据卷，用
  `hematomaleap/sub2api:latest` 重建 Sub2API 容器。
- 二进制或 systemd 用户：运行本仓库 `bepusdt` 分支的安装脚本并选择 `upgrade`。

官方版本内置的后台更新按钮仍会查询 `Wei-Shaw/sub2api`，因此不能靠该按钮完成
第一次切换。切换到本版本后，后台更新会查询 `hematomaleap/sub2api` 的 Release。

## Sub2API 侧

进入“管理后台 → 设置 → 支付设置”：

1. 在“启用的服务商”中启用 `BEpusdt`。
2. 新建 BEpusdt 服务商实例。
3. 填写以下配置并启用实例：

| 字段 | 说明 |
|---|---|
| API 基础地址 | 独立 BEpusdt 地址，如 `https://pay.example.com`，不带 API 路径 |
| API 对接令牌 | BEpusdt 后台生成的对接令牌，Sub2API 将其作为敏感字段保存且不会在管理界面回显 |
| 支付币种 | `CNY`、`USD`、`EUR`、`GBP` 或 `JPY` |
| 允许的加密货币 | 可选，例如 `USDT,USDC`；仅用于托管收银台 |
| 固定交易类型 | 可选，例如 `usdt.trc20`；填写后直接创建固定链订单 |
| 订单超时 | 可选，至少 180 秒，建议不超过 Sub2API 的订单有效期 |
| 异步通知地址 | 管理界面自动生成 `/api/v1/payment/webhook/bepusdt` |
| 同步跳转地址 | 管理界面自动生成 `/payment/result` |

默认不填写“固定交易类型”时，Sub2API 调用 BEpusdt 的 `create-order` 接口，
用户会跳转到 BEpusdt 托管收银台选择币种和网络。填写固定交易类型后，改用
`create-transaction` 接口。

## 网络要求

- Sub2API 后端必须能访问 BEpusdt 的 API 基础地址。
- 用户浏览器必须能访问 BEpusdt 返回的收银台 URL。
- BEpusdt 必须能访问 Sub2API Webhook；该地址不能要求登录或额外鉴权。
- Webhook 使用 API 对接令牌进行 MD5 签名验证。令牌泄露后应立即在 BEpusdt
  更新，并在没有待支付订单时同步更新 Sub2API 实例配置。
- 两台服务器都应保持时钟同步；BEpusdt 订单匹配依赖准确时间。

## 状态与恢复

接入实现支持：

- 创建托管收银台订单或固定网络订单；
- 验证 BEpusdt 异步通知签名；
- 使用 `/api/v1/pay/info` 主动查询支付状态；
- 使用 `/api/v1/order/cancel-transaction` 取消待支付订单；
- Sub2API 的幂等入账和订单金额复核。

BEpusdt 不提供原路退款能力，因此该实例不应启用退款。退款需要管理员在线下
核对链上交易并人工处理。

## 独立 Go 模块

协议客户端已作为独立模块发布在
[`github.com/hematomaleap/bepusdt-go`](https://github.com/hematomaleap/bepusdt-go)，
不依赖 Sub2API。Sub2API 通过正式模块版本引入它，业务适配器只负责在 BEpusdt
DTO 与现有 `payment.Provider` 接口之间转换。
