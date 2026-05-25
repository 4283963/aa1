package main

import "time"

type Store interface {
	Insert(sensorID, sensorName string, crackWidth float64, ts time.Time)
	QueryHistory(sensorID string, limit int) []map[string]interface{}
}

var dbStore Store

func initStore() {
	dbStore = newMemoryStore()
}

type memoryStore struct {
	data []map[string]interface{}
}

func newMemoryStore() *memoryStore {
	return &memoryStore{
		data: make([]map[string]interface{}, 0),
	}
}

func (m *memoryStore) Insert(sensorID, sensorName string, crackWidth float64, ts time.Time) {
	m.data = append(m.data, map[string]interface{}{
		"sensor_id":   sensorID,
		"sensor_name": sensorName,
		"crack_width": crackWidth,
		"timestamp":   ts.Format(time.RFC3339),
	})
}

func (m *memoryStore) QueryHistory(sensorID string, limit int) []map[string]interface{} {
	result := make([]map[string]interface{}, 0)
	for i := len(m.data) - 1; i >= 0 && len(result) < limit; i-- {
		if m.data[i]["sensor_id"] == sensorID {
			result = append(result, m.data[i])
		}
	}
	return result
}
