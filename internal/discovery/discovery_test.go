package discovery

import (
	"encoding/json"
	"net"
	"testing"
	"time"
)

func TestAnswersOnlyTheProbe(t *testing.T) {
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	go Answer(conn, func() Announcement { return Announcement{ID: "abc", Name: "nas", Port: 4550, Version: "1.2.3"} })

	client, err := net.DialUDP("udp", nil, conn.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	client.Write([]byte("who is JellyfinServer?"))
	client.Write([]byte(Probe))
	client.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 512)
	n, err := client.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	var got Announcement
	if err := json.Unmarshal(buf[:n], &got); err != nil {
		t.Fatal(err)
	}
	if got != (Announcement{ID: "abc", Name: "nas", Port: 4550, Version: "1.2.3"}) {
		t.Fatalf("reply = %+v", got)
	}
	client.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if _, err := client.Read(buf); err == nil {
		t.Fatal("answered twice; only the probe should get a reply")
	}
}
