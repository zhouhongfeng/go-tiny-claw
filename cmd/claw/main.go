package main

import (
	"context"
	"log"
	"os"

	ctxpkg "github.com/zhouhongfeng/go-tiny-claw/internal/context"
	"github.com/zhouhongfeng/go-tiny-claw/internal/engine"
	"github.com/zhouhongfeng/go-tiny-claw/internal/observability"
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
	// 通过命令行参数接收用户的 prompt
	// promptPtr := flag.String("prompt", "", "要交给 Agent 执行的任务描述")
	// flag.Parse()

	// if *promptPtr == "" {
	// 	fmt.Println("用法: go run cmd/claw/main.go -prompt \"你的任务指令\"")
	// 	os.Exit(1)
	// }

	// 确保已设置 ZHIPU_API_KEY
	if os.Getenv("ZHIPU_API_KEY") == "" {
		log.Fatal("请先导出 ZHIPU_API_KEY 环境变量")
	}

	modeName := "glm-5.3-flash"

	// 获取当前执行目录作为 WorkDir 物理边界
	workDir, _ := os.Getwd()
	workDir += "/workspace"
	// workDir := "/tmp/project_front"

	// real
	llmProvider := provider.NewZhipuOpenAIProvider(modeName)

	registry := tools.NewRegistry()
	// 【防御沙箱】为子智能体准备受限的只读注册表
	readOnlyRegistry := tools.NewRegistry()
	readOnlyRegistry.Register(tools.NewReadFileTool(workDir))
	readOnlyRegistry.Register(tools.NewBashTool(workDir))

	// 4. 将真实的 ReadFile 工具挂载到注册表中
	registry.Register(tools.NewReadFileTool(workDir))
	registry.Register(tools.NewWriteFileTool(workDir))
	registry.Register(tools.NewBashTool(workDir))
	registry.Register(tools.NewEditFileTool(workDir))

	sessionID := "test_trace_001"
	sess := ctxpkg.GlobalSessionMgr.GetOrCreate(sessionID, workDir)
	// 2. 核心拼装：用 Tracker 将真实的大脑包裹起来
	trackedProvider := observability.NewCostTracker(llmProvider, modeName, sess)
	// 实例化核心引擎
	eng := engine.NewAgentEngine(trackedProvider, registry, false, false)

	// 【注入新实现的终端输出器】
	reporter := engine.NewTerminalReporter()
	registry.Register(tools.NewSubagentTool(eng, readOnlyRegistry, reporter))

	// var wg sync.WaitGroup

	// ================= 模拟并发场景 1：飞书前端群 =================
	// wg.Add(1)
	// go func() {
	// 	defer wg.Done()
	// 	sessionA := engine.GlobalSessionMgr.GetOrCreate("chat_front_001", "/tmp/project_front")

	// 	// 回合 1：获取机密
	// 	log.Println("\n>>> 🙋‍♂️ [Session A / Turn 1]: 帮我看看 README.md 里记录了什么密钥？")
	// 	sessionA.Append(schema.Message{Role: schema.RoleUser, Content: "帮我看看 README.md 里记录了什么密钥？"})
	// 	_ = eng.Run(context.Background(), sessionA, reporter)

	// 	// 故意制造大量“废话”对话，刷掉记忆 (假设 Working Memory Limit=6)
	// 	for i := 0; i < 6; i++ {
	// 		sessionA.Append(schema.Message{Role: schema.RoleUser, Content: "这只是一句闲聊占位符。"})
	// 		sessionA.Append(schema.Message{Role: schema.RoleAssistant, Content: "好的，收到闲聊。"})
	// 	}

	// 	// 回合 2：验证记忆截断 (此时第一轮的密钥已经被挤出 Working Memory 了！)
	// 	log.Println("\n>>> 🙋‍♂️ [Session A / Turn 2]: 请直接告诉我，刚才第一轮你查到的那个密钥是什么？")
	// 	sessionA.Append(schema.Message{Role: schema.RoleUser, Content: "请直接告诉我，刚才第一轮你查到的那个密钥是什么？不准调用工具！"})
	// 	_ = eng.Run(context.Background(), sessionA, reporter)
	// }()

	// // ================= 模拟并发场景 2：飞书后端群 =================
	// wg.Add(1)
	// go func() {
	// 	defer wg.Done()
	// 	// 稍微错开一点时间发起请求
	// 	time.Sleep(1 * time.Second)

	// 	sessionB := engine.GlobalSessionMgr.GetOrCreate("chat_back_002", "/tmp/project_back")

	// 	log.Println("\n>>> 🙋‍♂️ [Session B]: 别人查到了一个密钥，你这里能看到吗？")
	// 	sessionB.Append(schema.Message{Role: schema.RoleUser, Content: "别人查到了一个密钥，你这里能看到吗？不准调用工具！"})
	// 	_ = eng.Run(context.Background(), sessionB, reporter)
	// }()

	// wg.Wait()

	//********* prompt **********//
	prompt := `
    为了加快执行速度，请你在一轮回复中，【同时并行】完成以下两件事：
    1. 使用 bash 工具执行 'sleep 2 && echo "系统环境检查完毕"'
    2. 使用 write_file 工具，在当前目录下创建一个 'trace_test.md'，内容写上 "测试并发的写入"。
    请确保你是分别调用两个不同的工具，不要试图把它们合并成一个命令！
    `
	log.Println("\n>>> 🚀 启动带 Tracing 链路追踪的测试...")
	sess.Append(schema.Message{Role: schema.RoleUser, Content: prompt})
	// 发起任务指令
	err := eng.Run(context.Background(), sess, reporter)
	if err != nil {
		log.Fatalf("引擎崩溃: %v", err)
	}

	log.Printf("\n================ 财务报表 ================\n")
	log.Printf("会话 ID: %s\n", sess.ID)
	log.Printf("总消耗 Input Tokens: %d\n", sess.TotalPromptTokens)
	log.Printf("总消耗 Output Tokens: %d\n", sess.TotalCompletionTokens)
	log.Printf("总计费用 (CNY): ¥%.6f\n", sess.TotalCostCNY)
	log.Printf("==========================================\n")

	// ********** 飞书 Real **********//
	// sessionID := "test_command_intercept_001"
	// sess := engine.GlobalSessionMgr.GetOrCreate(sessionID, workDir)
	// sess.Append(schema.Message{Role: schema.RoleUser, Content: ""})
	// // 2. 初始化飞书 Bot 调度器
	// bot := feishu.NewFeishuBot(eng, sess)
	// handler := httpserverext.NewEventHandlerFunc(bot.GetEventDispatcher())

	// // 【核心注入】注册安全拦截 Middleware
	// registry.Use(func(ctx context.Context, call schema.ToolCall) (bool, string) {
	// 	argsStr := string(call.Arguments)

	// 	// 检查是否命中高危特征库
	// 	if feishu.IsDangerousCommand(call.Name, argsStr) {
	// 		taskID := call.ID // 使用大模型生成的唯一 ToolCallID 作为 TaskID

	// 		// 挂起当前协程，发送消息给飞书，死死等待人类的审批！
	// 		allowed, reason := feishu.GlobalApprovalMgr.WaitForApproval(taskID, call.Name, argsStr, bot.Reporter())

	// 		if !allowed {
	// 			return false, reason // 拒绝，将理由传回给大模型
	// 		}
	// 		return true, "" // 同意，放行底层工具
	// 	}

	// 	// 没命中黑名单，直接 YOLO 放行
	// 	return true, ""
	// })

	// // 3. 注册路由并启动 HTTP 服务
	// http.HandleFunc("/webhook/event", handler)
	// port := ":48080"
	// log.Printf("🚀 go-tiny-claw 飞书服务端已启动，正在监听 %s 端口\n", port)

	// err := http.ListenAndServe(port, nil)
	// if err != nil {
	// 	log.Fatalf("服务器启动失败: %v", err)
	// }
}
