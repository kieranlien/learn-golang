package main

import (
	"context"
	"fmt"
	"log"

	"github.com/segmentio/kafka-go"
)

func main() {
	// 1. 初始化
	w := &kafka.Writer{
		Addr:         kafka.TCP("localhost:9092"),
		Topic:        "orders",
		Balancer:     &kafka.Hash{},
		RequiredAcks: kafka.RequireAll,
	}

	defer w.Close()

	msgs := []kafka.Message{
		{Key: []byte("order-1001"), Value: []byte("created")},
		{Key: []byte("order-1001"), Value: []byte("paid")},
		{Key: []byte("order-1002"), Value: []byte("created")},
		{Key: []byte("order-1002"), Value: []byte("paid")},
		{Key: []byte("order-1003"), Value: []byte("created")},
		{Key: []byte("order-1003"), Value: []byte("paid")},
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 2. 发送消息
	if err := w.WriteMessages(ctx, msgs...); err != nil {
		log.Fatalf("发送消息失败: %v", err)
	}

	fmt.Printf("成功发送 %d 条消息到 orders\n", len(msgs))
}
