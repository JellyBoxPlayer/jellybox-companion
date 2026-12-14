package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"strings"
)

const Probe = "who is JellyboxCompanion?"

type Announcement struct {
	ID      string `json:"Id"`
	Name    string `json:"Name"`
	Port    int    `json:"Port"`
	Version string `json:"Version"`
}

func Serve(ctx context.Context, port int, log *slog.Logger, announce func() Announcement) {
	if port == 0 {
		return
	}
	conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: port})
	if err != nil {
		log.Warn("JellyBox can't find the companion on its own; enter its address in JellyBox", "udp_port", port, "err", err)
		return
	}
	go func() {
		<-ctx.Done()
		conn.Close()
	}()
	Answer(conn, announce)
}

func Answer(conn *net.UDPConn, announce func() Announcement) {
	buf := make([]byte, 512)
	for {
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		if strings.TrimSpace(string(buf[:n])) != Probe {
			continue
		}
		reply, _ := json.Marshal(announce())
		conn.WriteToUDP(reply, from)
	}
}
