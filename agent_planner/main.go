package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strings"

	"go-agents-demo/llm"
	"go-agents-demo/protocol"
)

type plannerState struct {
	conn    net.Conn
	lc      *llm.Client
	budget  float64
	people  int
	prefs   string
	prices  map[string]float64
	items   []string
	history []string
	round   int
	plan    map[string]int
}

func main() {
	lc := llm.NewClient()
	addr := ":9001"

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("[规划师] 监听失败: %v", err)
	}
	defer ln.Close()

	fmt.Printf("[规划师] === 启动 (LLM: %s) ===\n", os.Getenv("LLM_MODEL"))
	fmt.Printf("[规划师] 监听 %s，等待采购顾问连接...\n", addr)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt)

	go func() {
		<-quit
		ln.Close()
	}()

		for {
		conn, err := ln.Accept()
		if err != nil {
			if e, ok := err.(*net.OpError); ok && e.Err.Error() == "use of closed network connection" {
				fmt.Println("\n[规划师] 退出。")
				return
			}
			log.Printf("[规划师] 接受连接失败: %v", err)
			continue
		}
		fmt.Printf("[规划师] 采购顾问已连接 (%s)\n", conn.RemoteAddr())
		go handleSession(conn, lc)
	}
}

func handleSession(conn net.Conn, lc *llm.Client) {
	defer conn.Close()

	msg, err := protocol.Recv(conn)
	if err != nil || msg.Type != "planning_context" {
		return
	}
	var ctx protocol.PlanningContext
	if err := json.Unmarshal(msg.Payload, &ctx); err != nil {
		return
	}

	fmt.Printf("[规划师] 收到任务: 预算¥%.0f, %d人", ctx.Budget, ctx.People)
	if ctx.Prefs != "" {
		fmt.Printf(", 偏好: %s", ctx.Prefs)
	}
	fmt.Println()

	s := &plannerState{
		conn:   conn,
		lc:     lc,
		budget: ctx.Budget,
		people: ctx.People,
		prefs:  ctx.Prefs,
		prices: ctx.Prices,
		items:  ctx.Items,
	}

	s.initHistory()

	for {
		action := s.think()
		if action == "" {
			return
		}
		switch action {
		case "propose_plan":
			s.sendProposal()
			approved := s.waitFeedback()
			if approved {
				return
			}
		case "finalize":
			s.sendDone()
			return
		}
	}
}

func (s *plannerState) initHistory() {
	h := fmt.Sprintf("任务: %d人团建，预算¥%.0f", s.people, s.budget)
	if s.prefs != "" {
		h += fmt.Sprintf("，偏好: %s", s.prefs)
	}
	s.history = append(s.history, h)

	var priceList []string
	for _, item := range s.items {
		if p, ok := s.prices[item]; ok {
			priceList = append(priceList, fmt.Sprintf("%s(¥%.0f)", item, p))
		}
	}
	s.history = append(s.history, "可用商品: "+strings.Join(priceList, ", "))
}

func (s *plannerState) think() string {
	systemPrompt := `你是采购方案制定引擎。根据预算、人数、偏好和可用商品，制定方案。

输出 JSON（thought简洁，20字内）：
{"action":"propose_plan","thought":"理由","items":{"商品名":数量}}
{"action":"finalize","thought":"理由","summary":"一句话总结"}

规则：
1. 根据预算和偏好合理分配
2. 收到反馈后针对性调整
3. 被拒后参考建议改进方案
4. 方案通过后 finalize`

	for attempt := 0; attempt < 3; attempt++ {
		userPrompt := strings.Join(s.history, "\n") + "\n\n请决定下一步动作。"

		fmt.Println("[规划师] LLM 思考中...")
		resp, err := s.lc.Chat(systemPrompt, userPrompt)
		if err != nil {
			fmt.Printf("[规划师] LLM失败: %v\n", err)
			return ""
		}

		jsonStr := llm.ExtractJSON(resp)

		var decision struct {
			Action  string          `json:"action"`
			Thought string          `json:"thought"`
			Items   json.RawMessage `json:"items"`
			Summary string          `json:"summary"`
		}
		if err := json.Unmarshal([]byte(jsonStr), &decision); err != nil {
			fmt.Printf("[规划师] JSON解析失败 (%d/3): %v\n", attempt+1, err)
			s.history = append(s.history, "上一条JSON格式错误，请修复")
			continue
		}

		if decision.Action != "propose_plan" && decision.Action != "finalize" {
			fmt.Printf("[规划师] 无效action (%d/3): %s\n", attempt+1, decision.Action)
			s.history = append(s.history, fmt.Sprintf("无效action: %s", decision.Action))
			continue
		}

		fmt.Printf("[规划师] 决策: %s — %s\n", decision.Action, decision.Thought)
		s.history = append(s.history, fmt.Sprintf("[思考] %s: %s", decision.Action, decision.Thought))

		if decision.Action == "propose_plan" {
			var itemsMap map[string]int
			if err := json.Unmarshal(decision.Items, &itemsMap); err == nil && len(itemsMap) > 0 {
				s.plan = itemsMap
			}
		}
		if decision.Summary != "" {
			s.history = append(s.history, "总结: "+decision.Summary)
		}

		return decision.Action
	}

	fmt.Println("[规划师] LLM 重试3次均失败")
	return ""
}

func (s *plannerState) sendProposal() {
	s.round++
	total := 0.0
	var itemLines []string
	for item, qty := range s.plan {
		cost := s.prices[item] * float64(qty)
		total += cost
		itemLines = append(itemLines, fmt.Sprintf("%s ×%d = ¥%.2f", item, qty, cost))
	}

	fmt.Printf("[规划师] 第 %d 轮方案 ¥%.2f\n", s.round, total)
	s.history = append(s.history, fmt.Sprintf("已送出第%d轮方案 (¥%.2f): %s", s.round, total, strings.Join(itemLines, "; ")))

	pp := protocol.PlannerProposal{
		Round:   s.round,
		Items:   s.plan,
		Thought: "",
	}
	payload, _ := json.Marshal(pp)
	protocol.Send(s.conn, protocol.Message{Type: "plan_proposal", Payload: payload})
}

func (s *plannerState) waitFeedback() bool {
	msg, err := protocol.Recv(s.conn)
	if err != nil {
		fmt.Printf("[规划师] 连接断开: %v\n", err)
		return true
	}
	if msg.Type != "plan_feedback" {
		return false
	}

	var fb protocol.Feedback
	json.Unmarshal(msg.Payload, &fb)

	if fb.Approved {
		s.history = append(s.history, "采购顾问已批准: "+fb.Thought)
		fmt.Printf("[规划师] 顾问通过: %s\n", fb.Thought)
		return true
	}

	s.history = append(s.history, fmt.Sprintf("顾问反馈: %s 建议: %s", fb.Thought, fb.Suggestion))
	fmt.Printf("[规划师] 顾问拒绝: %s — %s\n", fb.Thought, fb.Suggestion)
	return false
}

func (s *plannerState) sendDone() {
	protocol.Send(s.conn, protocol.Message{Type: "session_done", Payload: nil})
	fmt.Println("[规划师] 会话结束")
}
