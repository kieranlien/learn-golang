package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/segmentio/kafka-go"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGALRM)
	defer stop()

	r := kafka.NewReader(kafka.ReaderConfig{
		Brokers:     []string{"localhost:9092"},
		Topic:       "orders",
		GroupID:     "order-worker-group",
		StartOffset: kafka.FirstOffset,
	})

	defer r.Close()

	fmt.Println("消费者已启动，等待拉取 orders 消息（按 Ctrl+C 退出）...")

	for {
		msg, err := r.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				fmt.Println("收到退出信号，正在关闭消费者...")
				return
			}
			log.Printf("拉取消息失败: %v", err)
			continue
		}

		// 模拟业务处理（真实项目里这里是写 PostgreSQL + 幂等键校验）
		fmt.Printf("收到消息 | partition=%d offset=%d key=%s value=%s\n",
			msg.Partition, msg.Offset, string(msg.Key), string(msg.Value))

		// 业务处理成功后，再手动提交 Offset
		if err := r.CommitMessages(ctx, msg); err != nil {
			log.Printf("提交 Offset 失败: %v", err)
		}
	}
}
