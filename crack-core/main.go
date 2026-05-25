package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"
)

type SensorReading struct {
	SensorID    string  `json:"sensor_id"`
	SensorName  string  `json:"sensor_name"`
	CrackWidth  float64 `json:"crack_width"`
	Timestamp   string  `json:"timestamp"`
}

type SensorState struct {
	SensorID      string  `json:"sensor_id"`
	SensorName    string  `json:"sensor_name"`
	CurrentWidth  float64 `json:"current_width"`
	LastUpdate    string  `json:"last_update"`
	Alert         bool    `json:"alert"`
	AlertReason   string  `json:"alert_reason,omitempty"`
	Trend         string  `json:"trend"`
	Intervened    bool    `json:"intervened"`
	IntervenedAt  string  `json:"intervened_at,omitempty"`
}

type StreamMessage struct {
	Type string      `json:"type"`
	Data interface{} `json:"data"`
}

type readingRecord struct {
	Width     float64
	Timestamp time.Time
}

var (
	sensorMu   sync.RWMutex
	sensorMap  = make(map[string]*SensorState)
	clientsMu  sync.RWMutex
	clients    = make(map[chan StreamMessage]bool)
	historyMap = make(map[string][]readingRecord)
	agentURL   = "http://localhost:9090/broadcast"
)

const alertWindow = 30 * time.Minute

func handleCrackPost(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var reading SensorReading
	if err := json.NewDecoder(r.Body).Decode(&reading); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	ts, err := time.Parse(time.RFC3339, reading.Timestamp)
	if err != nil {
		ts = time.Now().UTC()
	}

	if dbStore != nil {
		dbStore.Insert(reading.SensorID, reading.SensorName, reading.CrackWidth, ts)
	}

	sensorMu.Lock()
	historyMap[reading.SensorID] = append(historyMap[reading.SensorID], readingRecord{
		Width:     reading.CrackWidth,
		Timestamp: ts,
	})

	cutoff := time.Now().Add(-alertWindow)
	filtered := historyMap[reading.SensorID][:0]
	for _, rec := range historyMap[reading.SensorID] {
		if rec.Timestamp.After(cutoff) {
			filtered = append(filtered, rec)
		}
	}
	historyMap[reading.SensorID] = filtered

	alert, reason := evaluateAlert(reading.SensorID, filtered)

	state, exists := sensorMap[reading.SensorID]
	if !exists {
		state = &SensorState{SensorID: reading.SensorID}
		sensorMap[reading.SensorID] = state
	}
	state.SensorName = reading.SensorName
	state.CurrentWidth = reading.CrackWidth
	state.LastUpdate = ts.Format(time.RFC3339)
	state.Alert = alert
	state.AlertReason = reason
	state.Trend = computeTrend(filtered)
	sensorMu.Unlock()

	broadcast(StreamMessage{
		Type: "reading",
		Data: state,
	})

	if alert {
		broadcast(StreamMessage{
			Type: "alert",
			Data: map[string]interface{}{
				"sensor_id":    reading.SensorID,
				"sensor_name":  reading.SensorName,
				"crack_width":  reading.CrackWidth,
				"alert_reason": reason,
				"timestamp":    ts.Format(time.RFC3339),
			},
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func evaluateAlert(sensorID string, records []readingRecord) (bool, string) {
	if len(records) < 3 {
		return false, ""
	}

	increasingCount := 0
	for i := 1; i < len(records); i++ {
		if records[i].Width > records[i-1].Width {
			increasingCount++
		}
	}

	ratio := float64(increasingCount) / float64(len(records)-1)

	if ratio >= 0.7 {
		first := records[0].Width
		last := records[len(records)-1].Width
		growthPct := ((last - first) / first) * 100
		if growthPct > 5.0 {
			return true, fmt.Sprintf("裂缝在过去30分钟内持续扩大 %.1f%%，存在山体滑坡风险", growthPct)
		}
	}

	return false, ""
}

func computeTrend(records []readingRecord) string {
	if len(records) < 2 {
		return "stable"
	}
	first := records[0].Width
	last := records[len(records)-1].Width
	diff := last - first
	if diff > 0.1 {
		return "widening"
	} else if diff < -0.1 {
		return "narrowing"
	}
	return "stable"
}

func handleSensorsGet(w http.ResponseWriter, r *http.Request) {
	sensorMu.RLock()
	defer sensorMu.RUnlock()

	states := make([]*SensorState, 0, len(sensorMap))
	for _, s := range sensorMap {
		states = append(states, s)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(states)
}

func handleHistoryGet(w http.ResponseWriter, r *http.Request) {
	sensorID := r.URL.Query().Get("sensor_id")
	if sensorID == "" {
		http.Error(w, "sensor_id required", http.StatusBadRequest)
		return
	}

	if dbStore != nil {
		items := dbStore.QueryHistory(sensorID, 100)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(items)
		return
	}

	sensorMu.RLock()
	records := historyMap[sensorID]
	sensorMu.RUnlock()

	type HistoryItem struct {
		Width     float64 `json:"crack_width"`
		Timestamp string  `json:"timestamp"`
	}
	items := make([]HistoryItem, len(records))
	for i, r := range records {
		items[i] = HistoryItem{
			Width:     r.Width,
			Timestamp: r.Timestamp.Format(time.RFC3339),
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

func handleStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	ch := make(chan StreamMessage, 100)
	clientsMu.Lock()
	clients[ch] = true
	clientsMu.Unlock()

	defer func() {
		clientsMu.Lock()
		delete(clients, ch)
		clientsMu.Unlock()
		close(ch)
	}()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			data, _ := json.Marshal(msg)
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		}
	}
}

func broadcast(msg StreamMessage) {
	clientsMu.RLock()
	defer clientsMu.RUnlock()
	for ch := range clients {
		select {
		case ch <- msg:
		default:
		}
	}
}

func handleIntervene(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		SensorID string `json:"sensor_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.SensorID == "" {
		http.Error(w, "sensor_id required", http.StatusBadRequest)
		return
	}

	sensorMu.Lock()
	state, exists := sensorMap[req.SensorID]
	if !exists {
		sensorMu.Unlock()
		http.Error(w, "sensor not found", http.StatusNotFound)
		return
	}
	state.Intervened = true
	state.IntervenedAt = time.Now().UTC().Format(time.RFC3339)
	sensorMu.Unlock()

	broadcast(StreamMessage{
		Type: "reading",
		Data: state,
	})

	go func() {
		payload, _ := json.Marshal(map[string]string{
			"sensor_id":   state.SensorID,
			"sensor_name": state.SensorName,
		})
		resp, err := http.Post(agentURL, "application/json", bytes.NewReader(payload))
		if err != nil {
			log.Printf("转发喊话指令到 agent 失败: %v", err)
			return
		}
		resp.Body.Close()
		log.Printf("已向 %s 转发现场喊话指令 -> HTTP %d", state.SensorID, resp.StatusCode)
	}()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func main() {
	initStore()

	http.HandleFunc("/api/crack", handleCrackPost)
	http.HandleFunc("/api/sensors", handleSensorsGet)
	http.HandleFunc("/api/cracks/history", handleHistoryGet)
	http.HandleFunc("/api/stream", handleStream)
	http.HandleFunc("/api/alert/intervene", handleIntervene)

	fs := http.FileServer(http.Dir("../crack-ui/dist"))
	http.Handle("/", fs)

	log.Println("=== crack-core 启动 ===")
	log.Println("REST API:  http://localhost:8080/api/")
	log.Println("SSE 流:    http://localhost:8080/api/stream")
	log.Println("前端页面:  http://localhost:8080/")
	log.Println("监听端口:  :8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
