//go:build linux

package dash

import (
	"context"
	"ctrz/cgroup"
	"ctrz/network"
	"ctrz/proc"
	"ctrz/runtime"
	"ctrz/spec"
	"ctrz/utils"
	"embed"
	_ "embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

//go:embed assets/*
var assets embed.FS

func Start() error {
	ctx := context.TODO()

	assetFS, err := fs.Sub(assets, "assets")
	if err != nil {
		return fmt.Errorf("embedded assets: %w", err)
	}

	dir, err := utils.CtrzStateDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	socket := filepath.Join(dir, "dashboard.sock")

	var s spec.DashboardServer
	if err := utils.ReadFromSocket(socket, 10, &s); err != nil {
		return fmt.Errorf("reading from socket: %w", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", Home)
	mux.HandleFunc("GET /cont/{name}", ContStats)
	mux.HandleFunc("GET /api/cont/{name}", ContEvents)
	mux.HandleFunc("GET /api/cont", AllContainer)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(assetFS)))

	server := &http.Server{
		Addr:              s.Address,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errc := make(chan error, 1)
	go func() { errc <- server.ListenAndServe() }()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}

func Home(w http.ResponseWriter, r *http.Request) {
	page, err := assets.ReadFile("assets/index.html")
	if err != nil {
		http.Error(w, "Could not load index file", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	_, err = w.Write(page)
	if err != nil {
		log.Printf("Error writing dashboard: %v", err)
	}
}

func AllContainer(w http.ResponseWriter, r *http.Request) {
	conts, err := runtime.RetrieveAllContainers()
	if err != nil {
		log.Printf("Error loading containers: %v", err)
		http.Error(w, "Could not load containers", http.StatusInternalServerError)
		return
	}
	containers := make([]container, 0, len(conts))

	for _, c := range conts {
		status := "unknown"
		if containerData, err := runtime.GetContainerDataFromName(c); err == nil {
			cStats, statsErr := proc.ProcessStats(containerData.PID)
			switch {
			case proc.IsProcActive(containerData.PID, containerData.StartTime):
				status = "running"
			case statsErr == nil:
				status = fmt.Sprintf("stopped (%d)", cStats.Exit_code)
			default:
				status = "dangling"
			}
		}
		containers = append(containers, container{Name: c, Status: status})
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(containers); err != nil {
		log.Printf("Error writing containers: %v", err)
	}
}

func ContStats(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")

	_, err := newDashboard(name)
	if err != nil {
		http.Error(w, "Container not found", http.StatusNotFound)
		return
	}

	page, err := assets.ReadFile("assets/dashboard.html")
	if err != nil {
		http.Error(w, "Could not load dashboard", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	_, err = w.Write(page)
	if err != nil {
		log.Printf("Error writing dashboard: %v", err)
	}
}

func newDashboard(name string) (*dashboard, error) {
	containerData, err := runtime.GetContainerDataFromName(name)
	if err != nil {
		return nil, err
	}

	cg := cgroup.New()

	path, err := cg.Path(containerData.PID)
	if err != nil {
		return nil, err
	}

	containerData.Spec.Environment = []string{"***redacted***"}

	ctrls, err := cg.EnabledControllers()
	if err != nil {
		return nil, err
	}

	return &dashboard{
		name:        name,
		pid:         containerData.PID,
		cgroupPath:  path,
		controllers: ctrls,
		container:   containerData,
	}, nil
}

func ContEvents(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")

	dashboard, err := newDashboard(name)
	if err != nil {
		http.Error(w, "Could not initialize container dashboard",
			http.StatusInternalServerError)
		return
	}

	dashboard.Events(w, r)
}

func (d *dashboard) Events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	var prev previous

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		stats := d.collect(&prev)

		data, err := json.Marshal(stats)
		if err != nil {
			return
		}

		// SSE message format.
		if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
			return
		}

		flusher.Flush()

		// Stop when the browser disconnects.
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
	}
}

func (d *dashboard) collect(p *previous) spec.Stats {
	now := time.Now()

	stats := spec.Stats{
		Name:      d.name,
		Timestamp: now,
		PID:       d.pid,
		Cgroup:    d.cgroupPath,
		Container: d.container,
	}

	// CPU
	if d.controllers["cpu"] {
		cpu, err := cgroup.ReadCPUStat(d.cgroupPath)

		if err != nil {
			stats.Errors = append(stats.Errors, "CPU: "+err.Error())
		} else {
			var usagePercent float64

			if p.haveCPU {
				elapsed := now.Sub(p.cpuTime).Microseconds()

				if elapsed > 0 && cpu.UsageUsec >= p.cpuUsec {
					percent := float64(cpu.UsageUsec-p.cpuUsec) /
						float64(elapsed) * 100

					usagePercent = percent
				}
			}

			p.cpuUsec = cpu.UsageUsec
			p.cpuTime = now
			p.haveCPU = true

			stats.CPU = &spec.CPUStats{
				UsagePercent:  fmt.Sprintf("%.2f%%", usagePercent),
				UsageUsec:     cpu.UsageUsec,
				NrThrottled:   cpu.NrThrottled,
				ThrottledUsec: cpu.ThrottledUsec,
			}
		}
	}

	// Memory
	if d.controllers["memory"] {
		mem, err := cgroup.ReadMemStat(d.cgroupPath)

		if err != nil {
			stats.Errors = append(stats.Errors, "Memory: "+err.Error())
		} else {
			max := "unlimited"

			if mem.Max != 0 && mem.Max <= uint64(1<<63-1) {
				max = utils.ConvertBytesToFittingUnit(mem.Max)
			}

			stats.Memory = &spec.MemoryStats{
				Current: utils.ConvertBytesToFittingUnit(mem.Current),
				Max:     max,
			}
		}
	}

	// Network
	sockets, err := network.ResolveSockets(d.pid)

	if err != nil {
		stats.Errors = append(stats.Errors, "Network: "+err.Error())
	} else {
		var received, sent uint64
		var receivedRate, sentRate uint64

		if len(sockets) > 0 {
			received, err = strconv.ParseUint(
				sockets[0].ReceivedBytes, 10, 64,
			)
			if err != nil {
				stats.Errors = append(stats.Errors, "Invalid received byte counter")
			}

			sent, err = strconv.ParseUint(
				sockets[0].SentBytes, 10, 64,
			)
			if err != nil {
				stats.Errors = append(stats.Errors, "Invalid sent byte counter")
			}

			if p.haveNetwork {
				elapsed := now.Sub(p.networkTime)

				if elapsed > 0 {
					if received >= p.received {
						receivedRate = uint64(
							float64(received-p.received) / elapsed.Seconds(),
						)
					}

					if sent >= p.sent {
						sentRate = uint64(
							float64(sent-p.sent) / elapsed.Seconds(),
						)
					}
				}
			}

			if received >= p.received || !p.haveNetwork {
				p.received = received
			}

			if sent >= p.sent || !p.haveNetwork {
				p.sent = sent
			}

			p.networkTime = now
			p.haveNetwork = true
		}

		connections := make([]spec.Connection, 0)

		for i, s := range sockets {
			if i >= 6 {
				break
			}

			connections = append(connections, spec.Connection{
				State:      s.State,
				Proto:      s.Proto,
				LocalAddr:  s.LocalAddr,
				RemoteAddr: s.RemoteAddr,
				Inode:      s.Inode,
			})
		}

		stats.Network = &spec.NetworkStats{
			TotalConnections:  len(sockets),
			ReceivedPerSecond: utils.ConvertBytesToFittingUnit(receivedRate) + "/s",
			ReceivedTotal:     utils.ConvertBytesToFittingUnit(received),
			SentPerSecond:     utils.ConvertBytesToFittingUnit(sentRate) + "/s",
			SentTotal:         utils.ConvertBytesToFittingUnit(sent),
			Connections:       connections,
		}
	}

	//Process Stats
	procStats, _ := proc.ProcessStats(d.pid)
	stats.Container.ProcStats = procStats

	return stats
}
