# 13｜【纯后端API】食品批次与效期管理中心

开发一款供小型食品仓库使用的无界面服务端程序，集中完成商品批次入库、库存调整和临期处理，供仓库管理员、采购人员及盘点终端使用。程序采用 Go 编写，数据持久化到 MySQL，固定监听 8118 端口。围绕商品、类别、供应商、仓位、库存批次和变动记录设计资源，提供新增、详情、修改、软归档及分页查询接口；批次列表支持按关键词、类别、供应商、仓位、效期范围和库存状态筛选，可按到期日或剩余数量排序。商品编码必须唯一，名称不能为空，计量单位从限定值选择；入库时校验生产日期不晚于当天、到期日期晚于生产日期、数量为正，同一商品与批次号不得重复。出库遵循先到期先出，可指定数量，服务在事务内拆分扣减多个批次并写明细，库存不足时整体回滚且不得为负。库存调整需填写原因和操作者，盘亏后数量不得低于零。提供七日内临期、已过期未清零、分类库存汇总和供应商入库排行接口，过期批次禁止正常出库但可报损。入库、出库、报损和调整写入不可修改的库存流水，关键更新记录审计日志。商品存在可用库存时不得归档，历史批次及流水永久保留。统一 JSON 响应、错误码与校验详情，包含健康检查、结构化日志、迁移和核心库存测试。代码总量不超过 3000 行。交付独立多阶段 Dockerfile，使用官方跨平台镜像按目标架构编译，支持 linux/arm64 与 linux/amd64；镜像通过 EXPOSE 开放 8118，连接参数使用环境变量，README 展示入库、跨批次出库、双平台构建和启动方法。

## 运行与测试

```bash
go test ./...
DB_DRIVER=mysql DB_DSN='user:pass@tcp(127.0.0.1:3306)/foodbatch?parseTime=true' go run .
```

也可通过 `DB_HOST`、`DB_PORT`、`DB_USER`、`DB_PASS`、`DB_NAME` 分别配置连接。开发时可设置 `DB_DRIVER=sqlite`。

## 常用接口

资源接口位于 `/api/v1/categories`、`/suppliers`、`/locations`、`/products`、`/batches`，库存动作位于 `/api/v1/inbound`、`/outbound`、`/adjustments`、`/spoilages`，统计接口位于 `/api/v1/reports/*`，健康检查为 `/healthz`。所有响应为统一 JSON 结构。

```bash
curl http://localhost:8118/healthz
curl -X POST http://localhost:8118/api/v1/inbound -H 'Content-Type: application/json' \
  -d '{"product_id":1,"location_id":1,"supplier_id":1,"batch_no":"B202608","production_date":"2026-08-01","expiry_date":"2026-12-01","quantity":20,"operator":"warehouse01"}'
curl -X POST http://localhost:8118/api/v1/outbound -H 'Content-Type: application/json' \
  -d '{"product_id":1,"quantity":8,"operator":"warehouse01","reason":"门店配送"}'
curl 'http://localhost:8118/api/v1/batches?page=1&page_size=20&sort=expiry_date&order=asc'
```

## 供应商退货

退货单创建和修改时会校验批次来源供应商及剩余库存，确认时会在事务内再次校验并扣减库存。过期批次退货必须填写 `expired_note`，同一 `external_return_no` 不得重复。

```bash
# 创建、查看和修改待确认退货单
curl -X POST http://localhost:8118/api/supplier-returns -H 'Content-Type: application/json' \
  -d '{"external_return_no":"EXT-RET-20260816-01","supplier_id":1,"batch_id":1,"quantity":5,"reason":"质量问题","operator":"buyer01"}'
curl http://localhost:8118/api/supplier-returns/1
curl -X PUT http://localhost:8118/api/supplier-returns/1 -H 'Content-Type: application/json' -H 'X-Operator: manager01' \
  -d '{"quantity":4,"reason":"复核后确认质量问题"}'

# 确认或取消，及分页筛选
curl -X POST http://localhost:8118/api/supplier-returns/1/confirm -H 'X-Operator: manager01'
curl -X POST http://localhost:8118/api/supplier-returns/2/cancel -H 'X-Operator: manager01'
curl 'http://localhost:8118/api/supplier-returns?supplier_id=1&status=confirmed&page=1&page_size=20'

# 退货流水、审计日志和供应商退货排行
curl 'http://localhost:8118/api/inventory/flows?flow_type=supplier_return&ref_no=SRET-2026-08-16-1'
curl 'http://localhost:8118/api/audit-logs?entity_type=supplier_return&entity_id=1'
curl 'http://localhost:8118/api/reports/supplier-return-ranking?from=2026-08-01&to=2026-08-31&limit=10'
```

## Docker

```bash
docker buildx build --platform linux/arm64,linux/amd64 -t food-batch-api:latest .
docker run --rm -p 8118:8118 -e DB_DSN='user:pass@tcp(mysql:3306)/foodbatch?parseTime=true' food-batch-api:latest
```

生产镜像只复制容器内针对目标平台编译的程序，不包含任何本机二进制。单平台构建可将 `--platform` 改为 `linux/arm64` 或 `linux/amd64`；宿主机端口可按需改为 `-p 18018:8118`。
