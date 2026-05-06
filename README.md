# Agent-based procurement assistant

三个 agent 通过异步通信协作，完成团建采购方案制定。

## 架构

```
用户 ←→ 采购顾问 (:9000) ←→ 规划师 (:9001)
       (编排+价格DB+LLM评估)   (LLM 方案制定)
```

## 启动

```bash
# 设置 LLM 环境变量
export LLM_ENDPOINT="https://your-api.com/v1"
export LLM_API_KEY="sk-..."
export LLM_MODEL="your-model"

# 终端1 — 启动规划师
./agent_planner/agent_planner

# 终端2 — 启动采购顾问
./agent_consultant/agent_consultant

# 终端3 — 按需交互
./agent_cli/agent_cli --budget 3000 --people 30 --prefs "健康清淡"
```

## 交互流程

```
$ ./agent_cli/agent_cli --budget 600 --people 3 --prefs "简单轻食"

╔══════ 第1轮方案 ══════╗
║  披萨     ×1 = ¥168
║  水果拼盘  ×1 = ¥180
║  总价: ¥493 (结余 ¥107)
╚═══════════════════════╝
是否接受？(y/是/行 → 接受 / n/不 → 拒绝)
> n 多加点水果

... 规划师调整 ...

╔══════ 第3轮方案 ══════╗
║  水果拼盘  ×2 = ¥360  
║  总价: ¥565 (结余 ¥35)
╚═══════════════════════╝
> 行
✓ 方案已确认
```

## 项目结构

```
├── go.mod
├── protocol/message.go          # 共享通信协议
├── llm/client.go                # OpenAI 兼容 LLM 客户端
├── agent_planner/main.go        # 规划师 daemon (:9001)
├── agent_consultant/main.go     # 采购顾问 daemon (:9000)
└── agent_cli/main.go            # CLI 临时工具
```
