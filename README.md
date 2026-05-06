# go-agents-demo

两个 LLM agent 通过异步消息通信协作，为团建活动制定采购方案。用户通过独立的 CLI 工具按需参与决策。

## 架构

```
┌─────────┐  plan_request   ┌──────────────┐  planning_context  ┌──────────┐
│  CLI    │ ◄─────────────► │  采购顾问     │ ◄────────────────► │  规划师  │
│ (临时)  │  show_proposal  │  :9000        │  plan_proposal    │  :9001   │
│         │  user_decision  │               │  plan_feedback    │          │
└─────────┘                 └──────────────┘                    └──────────┘
   用户交互                   编排 + 价格库 + LLM 评估              LLM 方案制定
```

| Agent | 端口 | 角色 | 能力 |
|-------|------|------|------|
| 采购顾问 | `:9000` | 面向用户、编排流程 | 价格数据库、LLM 评估、用户交互 |
| 规划师 | `:9001` | 后台方案生成 | LLM 思考决策、制定/调整方案 |
| CLI | — | 临时交互工具 | 发送请求、展示方案、收集用户反馈 |

## 快速开始

### 1. 构建

```bash
cd go-agents-demo
go build -o agent_planner/agent_planner ./agent_planner
go build -o agent_consultant/agent_consultant ./agent_consultant
go build -o agent_cli/agent_cli ./agent_cli
```

### 2. 配置 LLM

```bash
export LLM_ENDPOINT="https://api.openai.com/v1"   # OpenAI 兼容 API 地址
export LLM_API_KEY="sk-..."                       # API Key
export LLM_MODEL="gpt-4o"                         # 模型名
```

默认 endpoint 为 OpenAI 官方，会自动补全 `/chat/completions` 路径。

### 3. 启动 daemon

```bash
# 终端 1 — 启动规划师
./agent_planner/agent_planner

# 终端 2 — 启动采购顾问
./agent_consultant/agent_consultant
```

### 4. 交互

```bash
# 终端 3 — 按需请求
./agent_cli/agent_cli --budget 3000 --people 30 --prefs "健康清淡"

# 参数说明
--budget  <预算金额>
--people  <人数>
--prefs   <偏好描述>  (可选)
--addr    <顾问地址>  (默认 localhost:9000)
```

## 交互示例

```
$ ./agent_cli/agent_cli --budget 600 --people 3 --prefs "简单轻食"

预算: ¥600 | 人数: 3 | 偏好: 简单轻食
  → 第1轮方案: ¥544.00 / ¥600

╔══════ 第1轮方案 (预算 ¥600) ══════╗
║  披萨     ×1 = ¥168.00
║  水果拼盘  ×1 = ¥180.00
║  可乐     ×3 = ¥24.00
║  总价: ¥544.00 (结余 ¥56.00)
╚══════════════════════════╝
是否接受？(y/是/行=接受 / n/不=拒绝，或直接说建议)
> n 多加点水果

  → 第3轮方案: ¥565.00 / ¥600

╔══════ 第3轮方案 ══════╗
║  水果拼盘  ×2 = ¥360.00
║  总价: ¥565.00
╚══════════════════════╝
是否接受？
> 行

╔══════ 最终方案 ══════╗
║  总额 ¥565.00 / 预算 ¥600
║  最终方案总价 ¥565.00，经 3 轮协商达成一致
╚═══════════════════════╝
```

## 通信协议

所有消息通过 TCP 发送，JSON 编码，`\n` 分隔。

### CLI ↔ 采购顾问

| 消息 | 方向 | 说明 |
|------|------|------|
| `plan_request` | CLI → 顾问 | 发起采购请求 |
| `progress` | 顾问 → CLI | 进度通知 |
| `show_proposal` | 顾问 → CLI | 展示方案 |
| `user_decision` | CLI → 顾问 | 用户决定 |
| `result` | 顾问 → CLI | 最终结果 |
| `done` | 顾问 → CLI | 会话结束 |

### 采购顾问 ↔ 规划师

| 消息 | 方向 | 说明 |
|------|------|------|
| `planning_context` | 顾问 → 规划师 | 任务上下文（预算、价格等） |
| `plan_proposal` | 规划师 → 顾问 | 方案提案 |
| `plan_feedback` | 顾问 → 规划师 | 评估反馈 |
| `session_done` | 双向 | 会话结束 |

## 项目结构

```
go-agents-demo/
├── go.mod
├── protocol/message.go          # 共享协议定义
├── llm/client.go                # OpenAI 兼容 LLM 客户端
├── agent_planner/main.go        # 规划师 daemon
├── agent_consultant/main.go     # 采购顾问 daemon
├── agent_cli/main.go            # CLI 工具
└── .gitignore
```
