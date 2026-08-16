# 食品批次与效期管理中心

纯 Go 后端 API，生产数据库为 MySQL，固定监听 8118。评测镜像保留完整 Go 工具链并在构建阶段下载依赖。

```bash
go build ./...
go test ./...
DB_DRIVER=sqlite DB_DSN='file:dev.db?_pragma=foreign_keys(1)' go run .
./build_benzhi_docker.sh food-batch-eval linux/arm64
./build_benzhi_docker.sh food-batch-eval linux/amd64
docker run -it food-batch-eval:latest
```
