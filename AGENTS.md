# AGENTS.md — go-agents-demo

## 构建

```bash
go build -o agent_planner/agent_planner ./agent_planner
go build -o agent_consultant/agent_consultant ./agent_consultant
go build -o agent_cli/agent_cli ./agent_cli
```

预编译的二进制文件与 `main.go` 同目录（已 gitignore）。不要用 `go run ./agent_cli/agent_cli` — 用 `go run ./agent_cli`。

## 测试

**没有测试。** `go test ./...` 对所有包都报 "no test files"。`go vet ./...` 通过。

## 检查

无 linter 配置，`go vet ./...` 是唯一可用的检查。

## 架构

```
CLI (agent_cli) ──TCP──> 采购顾问 (:9000) ──TCP──> 规划师 (:9001)
```

- **`agent_planner`** — daemon，监听 `:9001`。每个 TCP 会话独立 goroutine。通过 LLM 生成采购方案，最多 3 次尝试（含 2 次重试）。
- **`agent_consultant`** — daemon，监听 `:9000`。中心编排器：维护内存价格库、转发给规划师、LLM 评估方案、转发给 CLI。
- **`agent_cli`** — 一次性工具。连接顾问、展示方案、收集用户决策。
- **`protocol/`** — JSON 换行分隔的 TCP 帧（`Send`/`Recv`），所有消息类型。
- **`llm/`** — OpenAI 兼容的聊天客户端（`Chat`、`ExtractJSON`）。零外部依赖。

## 运行

1. 先启动规划师，再启动顾问（两者都是长期运行的 daemon）。
2. 运行 CLI，`--budget` 必填，`--people`、`--prefs`、`--addr` 可选。

```bash
./agent_planner/agent_planner &
./agent_consultant/agent_consultant &
./agent_cli/agent_cli --budget 500 --people 4 --prefs "海鲜,清淡"
```

两个 daemon 都通过 `SIGINT` 优雅退出。

## LLM 环境变量

| 变量 | 默认值 |
|------|--------|
| `LLM_ENDPOINT` | `https://api.openai.com/v1` |
| `LLM_API_KEY` | *(必填)* |
| `LLM_MODEL` | `gpt-4o` |

## 注意事项

- **零外部依赖** — 无 `go.sum`，仅用标准库。`go mod tidy` 是空操作。
- **必须先启动规划师**，否则顾问接受 CLI 连接时会报"无法连接规划师"。
- **CLI 接受中英文混用**：`是/行/好/对/可以/y/yes/ok` 表示接受，`不/否/不行/不好/n/no` 表示拒绝。其他输入视为自定义反馈。
- **顾问降级策略**：如果 LLM 评估失败，`total <= budget` 时自动通过，否则因超支拒绝。
