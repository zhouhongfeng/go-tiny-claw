package provider

import (
	"context"
	"github.com/zhouhongfeng/go-tiny-claw/internal/schema"
)

const(
	ZhipuApiKey = "ZHIPU_API_KEY"
)
// LLMProvider 定义了与大模型通信的统一契约
// Provider 层的核心职责，就是充当一个同声传译员（Translator）。
type LLMProvider interface {
	// Generate 接收当前的上下文历史、可用工具列表，并发起一次大模型推理
	Generate(ctx context.Context, messages []schema.Message, availableTools []schema.ToolDefinition) (*schema.Message, error)
}
