<script setup>
import { ref, onMounted, onUnmounted } from 'vue'

const sensors = ref([])
const alerts = ref([])
const connected = ref(false)
const lastUpdate = ref('')
const intervening = ref({})
let eventSource = null
let reconnectTimer = null

function safeNumber(val) {
  if (typeof val === 'number' && !isNaN(val) && isFinite(val)) return val
  const n = parseFloat(val)
  return (typeof n === 'number' && !isNaN(n) && isFinite(n)) ? n : 0
}

function formatWidth(val) {
  return safeNumber(val).toFixed(3)
}

function formatTime(iso) {
  if (!iso || typeof iso !== 'string') return '-'
  const d = new Date(iso)
  if (isNaN(d.getTime())) return iso
  return d.toLocaleString('zh-CN', { hour12: false })
}

function trendClass(trend) {
  if (trend === 'widening') return 'trend-widening'
  if (trend === 'narrowing') return 'trend-narrowing'
  return 'trend-stable'
}

function trendLabel(trend) {
  if (trend === 'widening') return '↑ 扩大中'
  if (trend === 'narrowing') return '↓ 缩小中'
  return '→ 稳定'
}

function sortSensors(list) {
  return list.slice().sort((a, b) => {
    if (a.alert !== b.alert) return a.alert ? -1 : 1
    return safeNumber(b.current_width) - safeNumber(a.current_width)
  })
}

function normalizeSensor(data) {
  if (!data || typeof data !== 'object') return null
  return {
    sensor_id: data.sensor_id || 'UNKNOWN',
    sensor_name: data.sensor_name || '未知监测点',
    current_width: safeNumber(data.current_width),
    last_update: data.last_update || '',
    alert: !!data.alert,
    alert_reason: data.alert_reason || '',
    trend: data.trend || 'stable',
    intervened: !!data.intervened,
    intervened_at: data.intervened_at || ''
  }
}

function normalizeAlert(data) {
  if (!data || typeof data !== 'object') return null
  return {
    sensor_id: data.sensor_id || 'UNKNOWN',
    sensor_name: data.sensor_name || '未知监测点',
    crack_width: safeNumber(data.crack_width),
    alert_reason: data.alert_reason || '',
    timestamp: data.timestamp || ''
  }
}

function handleMessage(event) {
  try {
    const msg = JSON.parse(event.data)
    if (!msg || typeof msg !== 'object' || !msg.type) return

    if (msg.type === 'reading') {
      const sensor = normalizeSensor(msg.data)
      if (!sensor) return
      const idx = sensors.value.findIndex(s => s.sensor_id === sensor.sensor_id)
      if (idx >= 0) {
        sensors.value[idx] = sensor
      } else {
        sensors.value.push(sensor)
      }
      sensors.value = sortSensors(sensors.value)
      lastUpdate.value = new Date().toLocaleTimeString('zh-CN', { hour12: false })
    } else if (msg.type === 'alert') {
      const alert = normalizeAlert(msg.data)
      if (!alert) return
      const existing = alerts.value.find(a => a.sensor_id === alert.sensor_id)
      if (!existing) {
        alerts.value.unshift(alert)
        if (alerts.value.length > 10) alerts.value.pop()
      } else {
        Object.assign(existing, alert)
      }
    }
  } catch (e) {
    console.error('SSE parse error:', e, 'raw data:', event.data)
  }
}

function connectSSE() {
  if (eventSource) eventSource.close()

  const proto = window.location.protocol === 'https:' ? 'https' : 'http'
  const host = window.location.hostname || 'localhost'
  const port = window.location.port || '8080'
  const url = `${proto}://${host}:${port}/api/stream`

  eventSource = new EventSource(url)

  eventSource.onopen = () => {
    connected.value = true
    console.log('SSE connected')
  }

  eventSource.onmessage = handleMessage

  eventSource.onerror = () => {
    connected.value = false
    console.log('SSE disconnected, retrying in 3s...')
    if (reconnectTimer) clearTimeout(reconnectTimer)
    reconnectTimer = setTimeout(connectSSE, 3000)
  }
}

function fetchInitial() {
  const proto = window.location.protocol === 'https:' ? 'https' : 'http'
  const host = window.location.hostname || 'localhost'
  const port = window.location.port || '8080'
  fetch(`${proto}://${host}:${port}/api/sensors`)
    .then(r => r.json())
    .then(data => {
      if (!Array.isArray(data)) return
      const normalized = data.map(normalizeSensor).filter(Boolean)
      sensors.value = sortSensors(normalized)
    })
    .catch(e => console.error('Fetch error:', e))
}

function dismissAlert(sensorId) {
  alerts.value = alerts.value.filter(a => a.sensor_id !== sensorId)
}

function triggerIntervene(sensorId, sensorName) {
  if (intervening.value[sensorId]) return
  intervening.value[sensorId] = true

  const proto = window.location.protocol === 'https:' ? 'https' : 'http'
  const host = window.location.hostname || 'localhost'
  const port = window.location.port || '8080'

  fetch(`${proto}://${host}:${port}/api/alert/intervene`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ sensor_id: sensorId })
  })
    .then(r => r.json())
    .then(data => {
      if (data.status === 'ok') {
        console.log(`已触发 ${sensorName} 现场喊话`)
      }
    })
    .catch(e => console.error('喊话失败:', e))
    .finally(() => {
      delete intervening.value[sensorId]
    })
}

onMounted(() => {
  fetchInitial()
  connectSSE()
})

onUnmounted(() => {
  if (eventSource) eventSource.close()
  if (reconnectTimer) clearTimeout(reconnectTimer)
})
</script>

<template>
  <div class="dashboard">
    <header class="header">
      <div class="header-left">
        <h1>后山泥石流·山体滑坡监测系统</h1>
        <div class="subtitle">防汛办实时监控大屏</div>
      </div>
      <div class="header-right">
        <div class="status">
          <span class="status-dot" :class="{ 'online': connected, 'offline': !connected }"></span>
          <span>{{ connected ? '实时连接中' : '连接断开' }}</span>
        </div>
        <div class="update-time">更新: {{ lastUpdate || '--:--:--' }}</div>
      </div>
    </header>

    <div v-if="alerts.length > 0" class="alert-bar" :class="{ 'alert-flash': alerts.length > 0 }">
      <div class="alert-bar-title">
        <span class="alert-icon">⚠</span>
        紧急告警 ({{ alerts.length }})
      </div>
      <div class="alert-list">
        <div v-for="alert in alerts" :key="alert.sensor_id" class="alert-item">
          <span class="alert-sensor">{{ alert.sensor_name }}</span>
          <span class="alert-msg">{{ alert.alert_reason }}</span>
          <span class="alert-width">当前裂缝: {{ formatWidth(alert.crack_width) }}mm</span>
          <button class="alert-dismiss" @click="dismissAlert(alert.sensor_id)">×</button>
        </div>
      </div>
    </div>

    <main class="main-content">
      <div class="sensor-grid">
        <div
          v-for="sensor in sensors"
          :key="sensor.sensor_id"
          class="sensor-card"
          :class="{ 'sensor-alert': sensor.alert }"
        >
          <div class="sensor-header">
            <div class="sensor-id">{{ sensor.sensor_id }}</div>
            <div class="sensor-trend" :class="trendClass(sensor.trend)">
              {{ trendLabel(sensor.trend) }}
            </div>
          </div>
          <div class="sensor-name">{{ sensor.sensor_name }}</div>
          <div class="sensor-width">
            <span class="width-value">{{ formatWidth(sensor.current_width) }}</span>
            <span class="width-unit">mm</span>
          </div>
          <div class="sensor-footer">
            <span class="sensor-time">{{ formatTime(sensor.last_update) }}</span>
            <span v-if="sensor.alert" class="alert-badge">告警</span>
          </div>
          <div v-if="sensor.alert" class="sensor-alert-msg">
            {{ sensor.alert_reason }}
          </div>
          <div v-if="sensor.alert" class="sensor-actions">
            <button
              v-if="!sensor.intervened"
              class="intervene-btn"
              :disabled="intervening[sensor.sensor_id]"
              @click="triggerIntervene(sensor.sensor_id, sensor.sensor_name)"
            >
              <span class="intervene-icon">📢</span>
              {{ intervening[sensor.sensor_id] ? '喊话中...' : '一键开启现场大喇叭喊话' }}
            </button>
            <div v-else class="intervened-badge">
              ✅ 已人工介入 · {{ formatTime(sensor.intervened_at) }}
            </div>
          </div>
        </div>
      </div>

      <div v-if="sensors.length === 0" class="empty-state">
        <div class="empty-icon">📡</div>
        <div>等待监测点数据接入...</div>
        <div class="empty-hint">请确保 crack-agent 已启动</div>
      </div>
    </main>

    <footer class="footer">
      <span>crack-monitor v1.0 | crack-agent → crack-core → crack-ui</span>
    </footer>
  </div>
</template>
