package protocol

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
)

type Message struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// --- Consultant ↔ Planner ---

type PlanningContext struct {
	Budget float64            `json:"budget"`
	People int                `json:"people"`
	Prefs  string             `json:"prefs"`
	Prices map[string]float64 `json:"prices"`
	Items  []string           `json:"items"`
}

type PlannerProposal struct {
	Round   int            `json:"round"`
	Items   map[string]int `json:"items"`
	Thought string         `json:"thought"`
}

// --- CLI ↔ Consultant ---

type PlanRequest struct {
	Budget float64 `json:"budget"`
	People int     `json:"people"`
	Prefs  string  `json:"prefs"`
}

type SessionProgress struct {
	Message string `json:"message"`
}

type ShowProposal struct {
	Round  int                `json:"round"`
	Items  map[string]int     `json:"items"`
	Prices map[string]float64 `json:"prices"`
	Total  float64            `json:"total"`
	Budget float64            `json:"budget"`
}

type UserDecision struct {
	Accepted bool   `json:"accepted"`
	Feedback string `json:"feedback,omitempty"`
}

type PlanResult struct {
	Round   int                `json:"round"`
	Items   map[string]int     `json:"items"`
	Prices  map[string]float64 `json:"prices"`
	Total   float64            `json:"total"`
	Budget  float64            `json:"budget"`
	Summary string             `json:"summary"`
}

// --- Shared ---

type Feedback struct {
	Approved   bool    `json:"approved"`
	Total      float64 `json:"total"`
	Thought    string  `json:"thought"`
	Suggestion string  `json:"suggestion,omitempty"`
}

func Send(conn net.Conn, msg Message) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(conn, "%s\n", string(data))
	return err
}

func Recv(conn net.Conn) (Message, error) {
	reader := bufio.NewReader(conn)
	line, err := reader.ReadString('\n')
	if err != nil {
		return Message{}, err
	}
	var msg Message
	err = json.Unmarshal([]byte(line), &msg)
	return msg, err
}
