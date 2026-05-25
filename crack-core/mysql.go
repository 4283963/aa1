//go:build mysql

package main

import (
	"database/sql"
	"log"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

type mysqlStore struct {
	db *sql.DB
}

func newMySQLStore(dsn string) (*mysqlStore, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	if err = db.Ping(); err != nil {
		return nil, err
	}

	_, err = db.Exec(`
	CREATE TABLE IF NOT EXISTS crack_data (
		id BIGINT AUTO_INCREMENT PRIMARY KEY,
		sensor_id VARCHAR(32) NOT NULL,
		sensor_name VARCHAR(128) NOT NULL,
		crack_width DOUBLE NOT NULL,
		timestamp DATETIME NOT NULL,
		INDEX idx_sensor_time (sensor_id, timestamp)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;`)
	if err != nil {
		return nil, err
	}

	log.Println("MySQL 连接成功，crack_data 表已就绪")
	return &mysqlStore{db: db}, nil
}

func (m *mysqlStore) Insert(sensorID, sensorName string, crackWidth float64, ts time.Time) {
	m.db.Exec(
		"INSERT INTO crack_data (sensor_id, sensor_name, crack_width, timestamp) VALUES (?, ?, ?, ?)",
		sensorID, sensorName, crackWidth, ts,
	)
}

func (m *mysqlStore) QueryHistory(sensorID string, limit int) []map[string]interface{} {
	rows, err := m.db.Query(
		"SELECT sensor_id, sensor_name, crack_width, timestamp FROM crack_data WHERE sensor_id = ? ORDER BY timestamp DESC LIMIT ?",
		sensorID, limit,
	)
	if err != nil {
		return nil
	}
	defer rows.Close()

	result := make([]map[string]interface{}, 0)
	for rows.Next() {
		var sid, sname string
		var width float64
		var ts time.Time
		rows.Scan(&sid, &sname, &width, &ts)
		result = append(result, map[string]interface{}{
			"sensor_id":   sid,
			"sensor_name": sname,
			"crack_width": width,
			"timestamp":   ts.Format(time.RFC3339),
		})
	}
	return result
}

func init() {
	dsn := "root:123456@tcp(127.0.0.1:3306)/crack_monitor?parseTime=true&charset=utf8mb4"
	store, err := newMySQLStore(dsn)
	if err != nil {
		log.Printf("警告: MySQL 连接失败，使用内存存储 (%v)", err)
		return
	}
	dbStore = store
}
