package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/larksuite/oapi-sdk-go/v3/core/httpserverext"
	"github.com/zhouhongfeng/go-tiny-claw/internal/engine"
	"github.com/zhouhongfeng/go-tiny-claw/internal/feishu"
	"github.com/zhouhongfeng/go-tiny-claw/internal/provider"
	"github.com/zhouhongfeng/go-tiny-claw/internal/schema"
	"github.com/zhouhongfeng/go-tiny-claw/internal/tools"
)

// 极简哲学中，仅需为大模型提供 4 个基础工具
// read：读取文件内容（获取环境信息）。

// write：创建新文件或完全覆盖文件。

// edit：精准的局部代码替换（外科手术式修改。由于其具备多级降级的复杂性，我们将在下一讲专门实现）。

// bash：在当前工作区执行任意 Shell 命令（终极执行器）。

// ==========================================
// 1. 伪造的大模型 Provider
// ==========================================
type mockProvider struct {
	turn int
}

// 模拟大模型的响应：第一轮请求执行 bash，第二轮输出最终结果
func (m *mockProvider) Generate(ctx context.Context, msgs []schema.Message, tools []schema.ToolDefinition) (*schema.Message, error) {

	// 如果工具列表为空，说明这是引擎发起的 Phase 1: Thinking 阶段
	if len(tools) == 0 {
		return &schema.Message{
			Role:    schema.RoleAssistant,
			Content: "【推理中】目标是检查文件。我不能直接盲猜，我需要先调用 bash 工具执行 ls 命令，看看当前目录下有什么，然后再做定夺。",
		}, nil
	}

	// 如果工具列表不为空，说明这是 Phase 2: Action 阶段
	m.turn++
	if m.turn == 1 {
		return &schema.Message{
			Role:    schema.RoleAssistant,
			Content: "我要执行我刚才计划的步骤了。",
			ToolCalls: []schema.ToolCall{
				{ID: "call_123", Name: "bash", Arguments: []byte(`{"command": "ls -la"}`)},
			},
		}, nil
	}

	return &schema.Message{
		Role:    schema.RoleAssistant,
		Content: "根据工具返回的结果，我看到了文件列表，里面包含 main.go，任务完成！",
	}, nil
}

// ==========================================
// 2. 伪造的 Tool Registry
// ==========================================
type mockRegistry struct{}

// mock 1
// func (m *mockRegistry) GetAvailableTools() []schema.ToolDefinition {
// 	return []schema.ToolDefinition{{Name: "bash"}}
// }

// func (m *mockRegistry) Execute(ctx context.Context, call schema.ToolCall) schema.ToolResult {
// 	// 直接返回一段伪造的终端输出
// 	return schema.ToolResult{
// 		ToolCallID: call.ID,
// 		Output:     "-rw-r--r--  1 user group  234 Oct 24 10:00 main.go\n",
// 		IsError:    false,
// 	}
// }

// mock 2
// func (m *mockRegistry) GetAvailableTools() []schema.ToolDefinition {
// 	return []schema.ToolDefinition{
// 		{
// 			Name:        "get_weather",
// 			Description: "获取指定城市的当前天气情况。",
// 			InputSchema: map[string]interface{}{
// 				"type": "object",
// 				"properties": map[string]interface{}{
// 					"city": map[string]interface{}{
// 						"type": "string",
// 					},
// 				},
// 				"required": []string{"city"},
// 			},
// 		},
// 	}
// }

// func (m *mockRegistry) Execute(ctx context.Context, call schema.ToolCall) schema.ToolResult {
// 	log.Printf("  -> [Mock 工具执行] 获取 %s 的天气中...\n", call.Name)
// 	return schema.ToolResult{
// 		ToolCallID: call.ID,
// 		Output:     "API 返回：今天是晴天，气温 25 度。",
// 		IsError:    false,
// 	}
// }

// ==========================================
// 3. 组装运行
// ==========================================
func main() {
	// 确保已设置 ZHIPU_API_KEY
	if os.Getenv("ZHIPU_API_KEY") == "" {
		log.Fatal("请先导出 ZHIPU_API_KEY 环境变量")
	}

	// 获取当前执行目录作为 WorkDir 物理边界
	workDir, _ := os.Getwd()

	// mock
	// p := &mockProvider{}
	// r := &mockRegistry{}

	// real
	llmProvider := provider.NewZhipuOpenAIProvider("glm-5.3-flash")
	registry := tools.NewRegistry()

	// 4. 将真实的 ReadFile 工具挂载到注册表中
	registry.Register(tools.NewReadFileTool(workDir))
	registry.Register(tools.NewWriteFileTool(workDir))
	registry.Register(tools.NewBashTool(workDir))
	registry.Register(tools.NewEditFileTool(workDir))

	// 实例化核心引擎
	eng := engine.NewAgentEngine(llmProvider, registry, workDir, false)

	// prompt := `
	//     请帮我执行以下操作：
	//     1. 用 bash 查看一下我当前电脑的 Go 版本。
	//     2. 帮我写一个简单的 helloworld.go 文件，输出 "Hello, go-tiny-claw!"。
	//     3. 用 bash 编译并运行这个 go 文件，确认它能正常工作。
	// `
	// prompt := `
	// 我当前目录下有一个 server.go 文件。
	// 请帮我把里面 "TODO: 增加鉴权逻辑" 下面的那个 if 语句，整个替换为：
	// if user == nil {
	//     fmt.Println("Forbidden!")
	//     return
	// }`
	// prompt := `
	// 我当前目录下有 a.txt, b.txt, c.txt 三个文件。
	// 为了节省时间，请你同时一次性读取这三个文件，并将它们的内容综合起来，告诉我它们分别记录了什么领域的信息。
	// `
	// 发起任务指令
	// err := eng.Run(context.Background(), prompt)
	// if err != nil {
	// 	log.Fatalf("引擎崩溃: %v", err)
	// }

	// 2. 初始化飞书 Bot 调度器
	bot := feishu.NewFeishuBot(eng)
	handler := httpserverext.NewEventHandlerFunc(bot.GetEventDispatcher())

	// 3. 注册路由并启动 HTTP 服务
	http.HandleFunc("/webhook/event", handler)
	port := ":48080"
	log.Printf("🚀 go-tiny-claw 飞书服务端已启动，正在监听 %s 端口\n", port)

	err := http.ListenAndServe(port, nil)
	if err != nil {
		log.Fatalf("服务器启动失败: %v", err)
	}
}
