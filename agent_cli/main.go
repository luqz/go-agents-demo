package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"os"
	"sort"
	"strings"
	"time"

	"go-agents-demo/protocol"
)

func main() {
	budget := flag.Float64("budget", 0, "预算")
	people := flag.Int("people", 0, "人数")
	prefs := flag.String("prefs", "", "偏好描述")
	addr := flag.String("addr", "localhost:9000", "采购顾问地址")
	flag.Parse()

	if *budget <= 0 || *people <= 0 {
		fmt.Fprintln(os.Stderr, "用法: agent_cli --budget <预算> --people <人数> [--prefs <偏好>]")
		os.Exit(1)
	}

	conn, err := net.DialTimeout("tcp", *addr, 5*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "无法连接采购顾问 (%s): %v\n", *addr, err)
		os.Exit(1)
	}
	defer conn.Close()

	req := protocol.PlanRequest{
		Budget: *budget,
		People: *people,
		Prefs:  *prefs,
	}
	payload, _ := json.Marshal(req)
	if err := protocol.Send(conn, protocol.Message{Type: "plan_request", Payload: payload}); err != nil {
		fmt.Fprintf(os.Stderr, "发送请求失败: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("预算: ¥%.0f | 人数: %d", *budget, *people)
	if *prefs != "" {
		fmt.Printf(" | 偏好: %s", *prefs)
	}
	fmt.Println()

	reader := bufio.NewReader(os.Stdin)

	for {
		msg, err := protocol.Recv(conn)
		if err != nil {
			fmt.Fprintf(os.Stderr, "\n连接断开: %v\n", err)
			os.Exit(1)
		}

		switch msg.Type {
		case "progress":
			var p protocol.SessionProgress
			json.Unmarshal(msg.Payload, &p)
			fmt.Printf("  → %s\n", p.Message)

		case "show_proposal":
			var sp protocol.ShowProposal
			json.Unmarshal(msg.Payload, &sp)

			fmt.Printf("\n╔══════ 第%d轮方案 (预算 ¥%.0f) ══════╗\n", sp.Round, sp.Budget)
			keys := make([]string, 0, len(sp.Items))
			for k := range sp.Items {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, item := range keys {
				qty := sp.Items[item]
				price := sp.Prices[item]
				fmt.Printf("║  %-10s ×%d = ¥%.2f\n", item, qty, price*float64(qty))
			}
			fmt.Printf("╠══════════════════════════╣\n")
			fmt.Printf("║  总价: ¥%.2f (结余 ¥%.2f)\n", sp.Total, sp.Budget-sp.Total)
			fmt.Printf("╚══════════════════════════╝\n")

			var decision protocol.UserDecision
			for {
				fmt.Print("是否接受？(y/是/行=接受 / n/不=拒绝，或直接说建议)\n> ")
				line, err := reader.ReadString('\n')
				if err != nil {
					return
				}
				line = strings.TrimSpace(line)
				if line == "" {
					continue
				}
				lower := strings.ToLower(line)
				switch lower {
				case "y", "yes", "ok", "是", "行", "好", "对", "可以":
					decision.Accepted = true
				case "n", "no", "不", "否", "不行", "不好":
					decision.Accepted = false
					decision.Feedback = "需要调整"
				default:
					decision.Accepted = false
					if strings.HasPrefix(lower, "n ") {
						decision.Feedback = strings.TrimSpace(line[len("n "):])
					} else if strings.HasPrefix(lower, "n") && len(line) > 1 {
						decision.Feedback = strings.TrimSpace(line[1:])
					} else if strings.HasPrefix(line, "不 ") {
						decision.Feedback = strings.TrimSpace(line[len("不 "):])
					} else {
						decision.Feedback = line
					}
				}
				break
			}

			payload, _ = json.Marshal(decision)
			protocol.Send(conn, protocol.Message{Type: "user_decision", Payload: payload})

		case "result":
			var r protocol.PlanResult
			json.Unmarshal(msg.Payload, &r)

			fmt.Printf("\n╔══════ 最终方案 ══════╗\n")
			keys := make([]string, 0, len(r.Items))
			for k := range r.Items {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, item := range keys {
				qty := r.Items[item]
				price := r.Prices[item]
				fmt.Printf("║  %-10s ×%d = ¥%.2f\n", item, qty, price*float64(qty))
			}
			fmt.Printf("╠═══════════════════════╣\n")
			fmt.Printf("║  总额 ¥%.2f / 预算 ¥%.0f\n", r.Total, r.Budget)
			fmt.Printf("║  %s\n", r.Summary)
			fmt.Printf("╚═══════════════════════╝\n")

		case "done":
			return
		}
	}
}
