package balancer

import (
	"crypto/tls"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"lbc/internal/config"
)

type LoadBalancer struct {
	config     *config.Config
	mu         sync.RWMutex
	roundRobin map[string]*uint32
	startTime  time.Time
}

func New(cfg *config.Config) *LoadBalancer {
	lb := &LoadBalancer{
		config:     cfg,
		roundRobin: make(map[string]*uint32),
		startTime:  time.Now(),
	}

	for _, server := range cfg.Server {
		var counter uint32
		lb.roundRobin[server.Entrance] = &counter
	}

	return lb
}

func (lb *LoadBalancer) Start() error {
	var wg sync.WaitGroup

	for _, server := range lb.config.Server {
		wg.Add(1)
		go func(srv config.Server) {
			defer wg.Done()
			lb.startHealthCheck(srv)
			if err := lb.startServer(srv); err != nil {
				log.Printf("[ERROR] Server %s failed: %v", srv.Entrance, err)
			}
		}(server)
	}

	wg.Wait()
	return nil
}

func (lb *LoadBalancer) startHealthCheck(server config.Server) {
	for i := range server.Export {
		export := &server.Export[i]
		go lb.healthChecker(export)
	}
}

func (lb *LoadBalancer) healthChecker(export *config.Export) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	lb.checkHealth(export)

	for range ticker.C {
		lb.checkHealth(export)
	}
}

func (lb *LoadBalancer) checkHealth(export *config.Export) {
	atomic.StoreInt64(&export.LastCheck, time.Now().Unix())

	if export.Health == "" {
		export.SetHealthy(true)
		return
	}

	client := &http.Client{
		Timeout: 5 * time.Second,
	}

	resp, err := client.Get(export.Health)
	if err != nil {
		export.SetHealthy(false)
		log.Printf("[HEALTH] %s (%s) is unhealthy: %v", export.Name, export.Endpoint, err)
		return
	}
	defer resp.Body.Close()

	healthy := resp.StatusCode == http.StatusOK
	export.SetHealthy(healthy)

	if healthy {
		log.Printf("[HEALTH] %s (%s) is healthy", export.Name, export.Endpoint)
	} else {
		log.Printf("[HEALTH] %s (%s) is unhealthy: status %d", export.Name, export.Endpoint, resp.StatusCode)
	}
}

func (lb *LoadBalancer) startServer(server config.Server) error {
	listener, err := net.Listen("tcp", server.Entrance)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", server.Entrance, err)
	}
	defer listener.Close()

	log.Printf("[START] Load balancer listening on %s", server.Entrance)

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("[ERROR] Failed to accept connection: %v", err)
			continue
		}

		go lb.handleConnection(conn, server)
	}
}

func (lb *LoadBalancer) handleConnection(clientConn net.Conn, server config.Server) {
	defer clientConn.Close()

	backend := lb.selectBackend(server)
	if backend == nil {
		log.Printf("[ERROR] No healthy backends available for %s", server.Entrance)
		return
	}

	backend.IncrConnections()
	defer backend.DecrConnections()

	protocol := backend.GetProtocol()
	address := backend.GetAddress()

	log.Printf("[PROXY] Forwarding connection from %s to %s (%s) via %s protocol",
		clientConn.RemoteAddr(), backend.Name, backend.Endpoint, protocol)

	switch protocol {
	case "http", "https":
		lb.handleHTTPProxy(clientConn, backend, address, protocol)
	default:
		lb.handleTCPProxy(clientConn, backend, address)
	}
}

func (lb *LoadBalancer) handleTCPProxy(clientConn net.Conn, backend *config.Export, address string) {
	// Add default port 80 if missing for TCP
	if !strings.Contains(address, ":") {
		address = address + ":80"
		log.Printf("[TCP] No port specified, using default :80")
	}

	backendConn, err := net.Dial("tcp", address)
	if err != nil {
		log.Printf("[ERROR] Failed to connect to TCP backend %s: %v", address, err)
		return
	}
	defer backendConn.Close()

	log.Printf("[TCP] Connected to backend %s", address)

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		n, err := io.Copy(backendConn, clientConn)
		backend.AddBytesSent(n)
		if err != nil && !strings.Contains(err.Error(), "use of closed network connection") {
			log.Printf("[TCP] Error copying to backend: %v", err)
		}
		backendConn.(*net.TCPConn).CloseWrite()
	}()

	go func() {
		defer wg.Done()
		n, err := io.Copy(clientConn, backendConn)
		backend.AddBytesRecv(n)
		if err != nil && !strings.Contains(err.Error(), "use of closed network connection") {
			log.Printf("[TCP] Error copying from backend: %v", err)
		}
		clientConn.(*net.TCPConn).CloseWrite()
	}()

	wg.Wait()
	log.Printf("[TCP] Connection closed for %s", address)
}

func (lb *LoadBalancer) handleHTTPProxy(clientConn net.Conn, backend *config.Export, address string, protocol string) {
	// For HTTP/HTTPS, we treat it as TCP proxy but connect to the appropriate port
	var backendConn net.Conn
	var err error

	// Add default port if missing
	if !strings.Contains(address, ":") {
		if protocol == "https" {
			address = address + ":443"
		} else {
			address = address + ":80"
		}
	}

	log.Printf("[HTTP] Connecting to backend %s via %s", address, protocol)

	// For both HTTP and HTTPS, use plain TCP connection
	// This preserves TLS SNI for HTTPS and works transparently for HTTP
	backendConn, err = net.Dial("tcp", address)

	if err != nil {
		log.Printf("[ERROR] Failed to connect to %s backend %s: %v", protocol, address, err)
		return
	}
	defer backendConn.Close()

	log.Printf("[HTTP] Successfully connected to %s", address)

	// Bidirectional copy
	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		n, err := io.Copy(backendConn, clientConn)
		backend.AddBytesSent(n)
		if err != nil && !strings.Contains(err.Error(), "use of closed network connection") {
			log.Printf("[HTTP] Error copying to backend: %v", err)
		}
		if tcpConn, ok := backendConn.(*net.TCPConn); ok {
			tcpConn.CloseWrite()
		}
	}()

	go func() {
		defer wg.Done()
		n, err := io.Copy(clientConn, backendConn)
		backend.AddBytesRecv(n)
		if err != nil && !strings.Contains(err.Error(), "use of closed network connection") {
			log.Printf("[HTTP] Error copying from backend: %v", err)
		}
		if tcpConn, ok := clientConn.(*net.TCPConn); ok {
			tcpConn.CloseWrite()
		}
	}()

	wg.Wait()
	log.Printf("[HTTP] Connection closed for %s", address)
}

func (lb *LoadBalancer) selectBackend(server config.Server) *config.Export {
	healthyBackends := make([]*config.Export, 0)

	for i := range server.Export {
		if server.Export[i].IsHealthy() {
			healthyBackends = append(healthyBackends, &server.Export[i])
		}
	}

	if len(healthyBackends) == 0 {
		return nil
	}

	counter := atomic.AddUint32(lb.roundRobin[server.Entrance], 1)
	index := (counter - 1) % uint32(len(healthyBackends))

	return healthyBackends[index]
}

func (lb *LoadBalancer) GetConfig() *config.Config {
	lb.mu.RLock()
	defer lb.mu.RUnlock()
	return lb.config
}

func (lb *LoadBalancer) GetUptime() time.Duration {
	return time.Since(lb.startTime)
}