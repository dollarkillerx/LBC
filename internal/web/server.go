package web

import (
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"time"

	"lbc/internal/balancer"
)

type Server struct {
	lb       *balancer.LoadBalancer
	address  string
	template *template.Template
}

type StatusData struct {
	Uptime  string
	Servers []ServerStatus
}

type ServerStatus struct {
	Entrance string
	Backends []BackendStatus
}

type BackendStatus struct {
	Name        string
	Endpoint    string
	Health      string
	Healthy     bool
	Connections int64
	BytesSent   string
	BytesRecv   string
	LastCheck   string
}

func New(lb *balancer.LoadBalancer, address string) *Server {
	return &Server{
		lb:      lb,
		address: address,
	}
}

func (s *Server) Start() error {
	tmpl, err := template.New("status").Parse(statusTemplate)
	if err != nil {
		return fmt.Errorf("failed to parse template: %w", err)
	}
	s.template = tmpl

	http.HandleFunc("/", s.handleStatus)
	http.HandleFunc("/api/status", s.handleAPIStatus)
	http.HandleFunc("/health", s.handleHealth)

	log.Printf("[WEB] Status interface listening on %s", s.address)
	return http.ListenAndServe(s.address, nil)
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	data := s.getStatusData()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.template.Execute(w, data); err != nil {
		http.Error(w, "Failed to render template", http.StatusInternalServerError)
	}
}

func (s *Server) handleAPIStatus(w http.ResponseWriter, r *http.Request) {
	data := s.getStatusData()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

func (s *Server) getStatusData() StatusData {
	cfg := s.lb.GetConfig()
	uptime := s.lb.GetUptime()

	data := StatusData{
		Uptime:  formatDuration(uptime),
		Servers: make([]ServerStatus, 0, len(cfg.Server)),
	}

	for _, server := range cfg.Server {
		serverStatus := ServerStatus{
			Entrance: server.Entrance,
			Backends: make([]BackendStatus, 0, len(server.Export)),
		}

		for _, export := range server.Export {
			connections, bytesSent, bytesRecv := export.GetStats()
			lastCheck := time.Unix(export.LastCheck, 0)

			backendStatus := BackendStatus{
				Name:        export.Name,
				Endpoint:    export.Endpoint,
				Health:      export.Health,
				Healthy:     export.IsHealthy(),
				Connections: connections,
				BytesSent:   formatBytes(bytesSent),
				BytesRecv:   formatBytes(bytesRecv),
				LastCheck:   lastCheck.Format("15:04:05"),
			}
			serverStatus.Backends = append(serverStatus.Backends, backendStatus)
		}

		data.Servers = append(data.Servers, serverStatus)
	}

	return data
}

func formatDuration(d time.Duration) string {
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	minutes := int(d.Minutes()) % 60
	seconds := int(d.Seconds()) % 60

	if days > 0 {
		return fmt.Sprintf("%dd %dh %dm %ds", days, hours, minutes, seconds)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh %dm %ds", hours, minutes, seconds)
	}
	if minutes > 0 {
		return fmt.Sprintf("%dm %ds", minutes, seconds)
	}
	return fmt.Sprintf("%ds", seconds)
}

func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

const statusTemplate = `
<!DOCTYPE html>
<html>
<head>
    <title>Load Balancer Status</title>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <style>
        * {
            margin: 0;
            padding: 0;
            box-sizing: border-box;
        }
        body {
            font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif;
            background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
            min-height: 100vh;
            padding: 20px;
        }
        .container {
            max-width: 1200px;
            margin: 0 auto;
        }
        .header {
            background: rgba(255, 255, 255, 0.95);
            border-radius: 12px;
            padding: 30px;
            margin-bottom: 30px;
            box-shadow: 0 10px 30px rgba(0, 0, 0, 0.1);
        }
        h1 {
            color: #333;
            font-size: 2.5rem;
            margin-bottom: 10px;
        }
        .uptime {
            color: #666;
            font-size: 1.1rem;
        }
        .server-card {
            background: rgba(255, 255, 255, 0.95);
            border-radius: 12px;
            padding: 25px;
            margin-bottom: 20px;
            box-shadow: 0 10px 30px rgba(0, 0, 0, 0.1);
        }
        .server-title {
            color: #333;
            font-size: 1.5rem;
            margin-bottom: 20px;
            padding-bottom: 10px;
            border-bottom: 2px solid #f0f0f0;
        }
        .backend-grid {
            display: grid;
            grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
            gap: 15px;
        }
        .backend-card {
            background: #f8f9fa;
            border-radius: 8px;
            padding: 15px;
            border-left: 4px solid #ccc;
            transition: all 0.3s ease;
        }
        .backend-card:hover {
            transform: translateY(-2px);
            box-shadow: 0 5px 15px rgba(0, 0, 0, 0.1);
        }
        .backend-card.healthy {
            border-left-color: #28a745;
        }
        .backend-card.unhealthy {
            border-left-color: #dc3545;
        }
        .backend-name {
            font-weight: bold;
            color: #333;
            margin-bottom: 8px;
            font-size: 1.1rem;
        }
        .backend-info {
            display: flex;
            justify-content: space-between;
            margin-bottom: 5px;
            font-size: 0.9rem;
        }
        .backend-info label {
            color: #666;
        }
        .backend-info span {
            color: #333;
            font-weight: 500;
        }
        .status-badge {
            display: inline-block;
            padding: 4px 10px;
            border-radius: 12px;
            font-size: 0.8rem;
            font-weight: bold;
            text-transform: uppercase;
        }
        .status-badge.healthy {
            background: #d4edda;
            color: #155724;
        }
        .status-badge.unhealthy {
            background: #f8d7da;
            color: #721c24;
        }
        .refresh-notice {
            text-align: center;
            color: rgba(255, 255, 255, 0.9);
            margin-top: 30px;
            font-size: 0.9rem;
        }
    </style>
    <script>
        setTimeout(function() {
            location.reload();
        }, 5000);
    </script>
</head>
<body>
    <div class="container">
        <div class="header">
            <h1>🔄 Load Balancer Status</h1>
            <div class="uptime">Uptime: {{.Uptime}}</div>
        </div>

        {{range .Servers}}
        <div class="server-card">
            <h2 class="server-title">📡 {{.Entrance}}</h2>
            <div class="backend-grid">
                {{range .Backends}}
                <div class="backend-card {{if .Healthy}}healthy{{else}}unhealthy{{end}}">
                    <div class="backend-name">{{.Name}}</div>
                    <div class="backend-info">
                        <label>Endpoint:</label>
                        <span>{{.Endpoint}}</span>
                    </div>
                    <div class="backend-info">
                        <label>Status:</label>
                        <span class="status-badge {{if .Healthy}}healthy{{else}}unhealthy{{end}}">
                            {{if .Healthy}}Healthy{{else}}Unhealthy{{end}}
                        </span>
                    </div>
                    <div class="backend-info">
                        <label>Connections:</label>
                        <span>{{.Connections}}</span>
                    </div>
                    <div class="backend-info">
                        <label>Data Sent:</label>
                        <span>{{.BytesSent}}</span>
                    </div>
                    <div class="backend-info">
                        <label>Data Received:</label>
                        <span>{{.BytesRecv}}</span>
                    </div>
                    <div class="backend-info">
                        <label>Last Check:</label>
                        <span>{{.LastCheck}}</span>
                    </div>
                </div>
                {{end}}
            </div>
        </div>
        {{end}}

        <div class="refresh-notice">
            Page auto-refreshes every 5 seconds
        </div>
    </div>
</body>
</html>
`