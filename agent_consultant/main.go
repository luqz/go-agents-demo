package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"time"

	"go-agents-demo/llm"
	"go-agents-demo/protocol"
)

var priceDB = map[string]float64{
	"炸鸡": 258, "披萨": 168, "水果拼盘": 180,
	"可乐": 8, "啤酒": 12, "一次性餐具": 45,
	"气球装饰": 120, "横幅": 80,
	"瓜子": 15, "薯片": 12, "纸巾": 25,
}

var allItems = []string{"炸鸡", "披萨", "水果拼盘", "可乐", "啤酒", "气球装饰", "横幅", "一次性餐具", "纸巾", "瓜子", "薯片"}

func main() {
	lc := llm.NewClient()
	addr := ":9000"

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("[采购顾问] 监听失败: %v", err)
	}
	defer ln.Close()

	fmt.Printf("[采购顾问] === 启动 (LLM: %s) ===\n", os.Getenv("LLM_MODEL"))
	fmt.Printf("[采购顾问] 监听 %s，等待 CLI 连接...\n", addr)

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
				fmt.Println("\n[采购顾问] 退出。")
				return
			}
			log.Printf("[采购顾问] 接受连接失败: %v", err)
			continue
		}
		fmt.Printf("[采购顾问] 新CLI连接 (%s)\n", conn.RemoteAddr())
		go handleConsult(conn, lc)
	}
}

func handleConsult(cliConn net.Conn, lc *llm.Client) {
	defer cliConn.Close()

	msg, err := protocol.Recv(cliConn)
	if err != nil || msg.Type != "plan_request" {
		return
	}
	var req protocol.PlanRequest
	if err := json.Unmarshal(msg.Payload, &req); err != nil {
		return
	}

	fmt.Printf("[采购顾问] 收到请求: 预算¥%.0f, %d人", req.Budget, req.People)
	if req.Prefs != "" {
		fmt.Printf(", 偏好: %s", req.Prefs)
	}
	fmt.Println()

	// 查价格
	prices := make(map[string]float64)
	for _, item := range allItems {
		if p, ok := priceDB[item]; ok {
			prices[item] = p
		}
	}

	// 连接规划师
	pConn, err := net.DialTimeout("tcp", "localhost:9001", 5*time.Second)
	if err != nil {
		sendProgress(cliConn, "无法连接规划师，请稍后重试")
		return
	}
	defer pConn.Close()

	ctx := protocol.PlanningContext{
		Budget: req.Budget,
		People: req.People,
		Prefs:  req.Prefs,
		Prices: prices,
		Items:  allItems,
	}
	payload, _ := json.Marshal(ctx)
	protocol.Send(pConn, protocol.Message{Type: "planning_context", Payload: payload})

	sendProgress(cliConn, "开始规划...")

	round := 0
	for {
		msg, err := protocol.Recv(pConn)
		if err != nil {
			fmt.Printf("[采购顾问] 规划师断开: %v\n", err)
			return
		}

		switch msg.Type {
		case "plan_proposal":
			var pp protocol.PlannerProposal
			json.Unmarshal(msg.Payload, &pp)
			round = pp.Round

			total := 0.0
			for item, qty := range pp.Items {
				total += prices[item] * float64(qty)
			}

			fmt.Printf("[采购顾问] 收到第 %d 轮方案 ¥%.2f / ¥%.0f\n", round, total, req.Budget)

			// LLM 评估
			fb := evaluateProposal(lc, pp, total, req)

			if fb.Approved {
				// 展示给用户
				sendProposalToUser(cliConn, pp, prices, total, req.Budget)
				decision := getUserDecision(cliConn)

				if decision.Accepted {
					fmt.Println("[采购顾问] 用户已确认 ✓")
					fb.Approved = true
					payload, _ = json.Marshal(fb)
					protocol.Send(pConn, protocol.Message{Type: "plan_feedback", Payload: payload})

					sendResult(cliConn, pp, prices, total, req, round)
					protocol.Send(pConn, protocol.Message{Type: "session_done", Payload: nil})
					fmt.Printf("[采购顾问] 会话结束 (%s)\n", cliConn.RemoteAddr())
					return
				}

				// 用户拒绝
				fmt.Printf("[采购顾问] 用户要求调整: %s\n", decision.Feedback)
				fb.Approved = false
				fb.Thought = "用户要求调整: " + decision.Feedback
				fb.Suggestion = decision.Feedback
			}

			// 发送反馈给规划师（顾问或用户拒绝）
			payload, _ = json.Marshal(fb)
			protocol.Send(pConn, protocol.Message{Type: "plan_feedback", Payload: payload})

		case "session_done":
			return
		}
	}
}

func evaluateProposal(lc *llm.Client, pp protocol.PlannerProposal, total float64, req protocol.PlanRequest) protocol.Feedback {
	systemPrompt := `你是采购方案评估专家。按人数、预算、用户偏好评估合理性。

注意：
1. 人数少时数量成比例减少，不强求"团建感"
2. 保持前后一致：不因自己上轮建议去掉的品类而再次拒绝
3. 用户偏好优先于主观判断
4. 只要总价≤预算且品类基本合理就通过

输出 JSON：
{
  "approved": true/false,
  "thought": "评价（30字内）",
  "suggestion": "建议（30字内）"
}`

	userPrompt := fmt.Sprintf(`%d人团建采购方案，预算 ¥%.0f`, req.People, req.Budget)
	if req.Prefs != "" {
		userPrompt += fmt.Sprintf("，偏好: %s", req.Prefs)
	}
	userPrompt += fmt.Sprintf("：\n总价 ¥%.2f\n\n", total)

	for item, qty := range pp.Items {
		userPrompt += fmt.Sprintf("  %s ×%d = ¥%.2f\n", item, qty, priceDB[item]*float64(qty))
	}
	userPrompt += "\n请评估。"

	llmResp, err := lc.Chat(systemPrompt, userPrompt)
	if err != nil {
		fmt.Printf("[采购顾问] LLM失败，降级: %v\n", err)
		return fallbackFeedback(total, req.Budget)
	}

	var fb protocol.Feedback
	if err := json.Unmarshal([]byte(llm.ExtractJSON(llmResp)), &fb); err != nil {
		fmt.Printf("[采购顾问] 解析失败，降级: %v\n", err)
		return fallbackFeedback(total, req.Budget)
	}
	fb.Total = total

	if fb.Approved {
		fmt.Printf("[采购顾问] ✓ 通过: %s\n", fb.Thought)
	} else {
		fmt.Printf("[采购顾问] ✗ 拒绝: %s — %s\n", fb.Thought, fb.Suggestion)
	}
	return fb
}

func fallbackFeedback(total, budget float64) protocol.Feedback {
	if total <= budget {
		return protocol.Feedback{Approved: true, Thought: "在预算范围内", Total: total}
	}
	return protocol.Feedback{
		Approved:   false,
		Total:      total,
		Thought:    fmt.Sprintf("超支 ¥%.2f", total-budget),
		Suggestion: "请削减数量或更换更便宜的物品",
	}
}

func sendProposalToUser(cliConn net.Conn, pp protocol.PlannerProposal, prices map[string]float64, total, budget float64) {
	sp := protocol.ShowProposal{
		Round:  pp.Round,
		Items:  pp.Items,
		Prices: prices,
		Total:  total,
		Budget: budget,
	}
	payload, _ := json.Marshal(sp)
	protocol.Send(cliConn, protocol.Message{Type: "show_proposal", Payload: payload})
	fmt.Println("[采购顾问] 已发送方案给用户")
}

func getUserDecision(cliConn net.Conn) protocol.UserDecision {
	msg, err := protocol.Recv(cliConn)
	if err != nil {
		return protocol.UserDecision{Accepted: true}
	}
	if msg.Type == "user_decision" {
		var ud protocol.UserDecision
		json.Unmarshal(msg.Payload, &ud)
		return ud
	}
	return protocol.UserDecision{Accepted: true}
}

func sendResult(cliConn net.Conn, pp protocol.PlannerProposal, prices map[string]float64, total float64, req protocol.PlanRequest, round int) {
	fp := protocol.PlanResult{
		Round:   round,
		Items:   pp.Items,
		Prices:  prices,
		Total:   total,
		Budget:  req.Budget,
		Summary: fmt.Sprintf("最终方案总价 ¥%.2f，经 %d 轮协商达成一致", total, round),
	}
	payload, _ := json.Marshal(fp)
	protocol.Send(cliConn, protocol.Message{Type: "result", Payload: payload})

	protocol.Send(cliConn, protocol.Message{Type: "done", Payload: []byte("{}")})
}

func sendProgress(conn net.Conn, msg string) {
	p := protocol.SessionProgress{Message: msg}
	payload, _ := json.Marshal(p)
	protocol.Send(conn, protocol.Message{Type: "progress", Payload: payload})
}
