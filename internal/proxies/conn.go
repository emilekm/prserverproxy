package proxies

import (
	"encoding/json"
	"fmt"
	"net"

	"github.com/emilekm/go-prserverproxy/internal/protocol"
	"github.com/emilekm/go-prserverproxy/internal/types"
)

type packetWriter interface {
	WriteToUDP(b []byte, addr *net.UDPAddr) (int, error)
}

type serverConn struct {
	w packetWriter
}

func newServerConn(w packetWriter) *serverConn {
	return &serverConn{
		w: w,
	}
}

func (c *serverConn) SendAuthOK(addr *net.UDPAddr, keyHash, sKey string) error {
	msg := fmt.Sprintf("\\uok\\\\cd\\%s\\skey\\%s", keyHash, sKey)
	encoded := protocol.XorGameSpy([]byte(msg))
	_, err := c.w.WriteToUDP(encoded, addr)
	return err
}
func (c *serverConn) SendAuthDenied(addr *net.UDPAddr, keyHash, sKey string) error {
	msg := fmt.Sprintf("\\unok\\\\cd\\%s\\skey\\%s\\errmsg\\Invalid Session", keyHash, sKey)
	encoded := protocol.XorGameSpy([]byte(msg))
	_, err := c.w.WriteToUDP(encoded, addr)
	return err
}
func (c *serverConn) SendJoinDeniedReport(addr *net.UDPAddr, data map[string]any) error {
	if addr == nil {
		return fmt.Errorf("python_addr_nil")
	}
	jsonData, err := json.Marshal(data)
	if err != nil {
		return err
	}

	msg := append([]byte("\\denied\\\\"), jsonData...)
	_, err = c.w.WriteToUDP(msg, addr)
	return err
}
func (c *serverConn) SendPlayerData(addr *net.UDPAddr, p *types.Player) error {
	playerJSON, err := json.Marshal(p)
	if err != nil {
		return err
	}

	packet := append([]byte(`\playerdata\\`), playerJSON...)
	_, err = c.w.WriteToUDP(packet, addr)
	return err
}
