# 阶段四第 2 课 · 订单和待发事件一起提交

第一步只用 PostgreSQL。把 [order.go](order.go) 中的第二条 INSERT 补进事务，再运行检查。需要本机有 Go、Docker 和 openssl。

```sh
# 在 outbox-demo 目录里执行
./check.sh
```

脚本会用随机本地端口启动一次性 PostgreSQL 16 容器，运行 [测试](order_test.go) 后自动清理。直接运行 `go test` 会跳过未配置数据库的集成测试。

| 操作 | 预期结果 |
| --- | --- |
| 用新事件 ID 创建订单 1001 | 订单与对应的 PENDING 事件各一条 |
| 用相同事件 ID 创建订单 1002 | [事件表](schema.sql) 的唯一约束拒绝写入，订单 1002 也被回滚 |

第二次故意复用事件 ID 是为了制造错误。实际业务中，不同订单的创建事件各有自己的 ID。同一事件重发时沿用原 ID。

下一步再写 Relay，从已提交的 PENDING 记录中取出消息发给 RabbitMQ。
