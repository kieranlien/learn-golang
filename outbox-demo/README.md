# 阶段四第 2 课 · 订单和待发事件一起提交

第一步只用 PostgreSQL。把 [order.go](order.go) 中的第二条 INSERT 补进事务，再运行检查。需要本机有 Go、Docker 和 openssl。

```sh
# 在 outbox-demo 目录里执行
./check.sh
```
