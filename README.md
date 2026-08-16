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

## 库存盘点

盘点任务创建时会固定保存指定仓位全部未归档批次的账面数量。创建任务后入库的新批次不会进入旧任务；所有明细录入实际数量后才能提交，提交后任务和调整流水不可修改。

```bash
# 创建任务并查看快照明细
curl -X POST http://localhost:8118/api/inventory-counts -H 'Content-Type: application/json' \
  -d '{"location_id":1,"operator":"leader01"}'
curl http://localhost:8118/api/inventory-counts/1

# 对每条明细录入实际数量，随后提交
curl -X PUT http://localhost:8118/api/inventory-counts/1/items/1 -H 'Content-Type: application/json' \
  -d '{"actual_quantity":18,"remark":"复点确认","operator":"counter01"}'
curl -X POST http://localhost:8118/api/inventory-counts/1/submit -H 'X-Operator: leader01'

# 待处理任务也可以作废
curl -X POST http://localhost:8118/api/inventory-counts/2/void -H 'Content-Type: application/json' \
  -d '{"operator":"leader01"}'

# 分页筛选、差异汇总、审计和调整流水
curl 'http://localhost:8118/api/inventory-counts?location_id=1&status=submitted&page=1&page_size=20'
curl 'http://localhost:8118/api/reports/inventory-count-differences?location_id=1&date_from=2026-08-01&date_to=2026-08-31'
curl 'http://localhost:8118/api/audit-logs?entity_type=inventory_count&entity_id=1'
curl 'http://localhost:8118/api/inventory/flows?ref_no=COUNT-2026-08-16-1'
```

## Docker

```bash
docker buildx build --platform linux/arm64,linux/amd64 -t food-batch-api:latest .
docker run --rm -p 8118:8118 -e DB_DSN='user:pass@tcp(mysql:3306)/foodbatch?parseTime=true' food-batch-api:latest
```

生产镜像只复制容器内针对目标平台编译的程序，不包含任何本机二进制。单平台构建可将 `--platform` 改为 `linux/arm64` 或 `linux/amd64`；宿主机端口可按需改为 `-p 18018:8118`。
