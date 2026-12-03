package ws

import (
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/csdesk/im-server/internal/hub"
	"github.com/csdesk/im-server/internal/protocol"
	"github.com/google/uuid"
	"github.com/panjf2000/gnet/v2"
)

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// GnetServer is a gnet-powered WebSocket IM gateway.
type GnetServer struct {
	gnet.BuiltinEventEngine
	eng      gnet.Engine
	hub      *hub.Hub
	addr     string
	conns    sync.Map // connID -> *gnetConn
	connSeq  atomic.Uint64
}

type gnetConn struct {
	id        string
	gc        gnet.Conn
	upgraded  bool
	role      string
	userID    string
	userName  string
	csID      string
	sendMu    sync.Mutex
	fragBuf   []byte
	fragOp    byte
}

func (c *gnetConn) ID() string { return c.id }

func (c *gnetConn) Send(b []byte) error {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	frame := encodeTextFrame(b)
	return c.gc.AsyncWrite(frame, nil)
}

func (c *gnetConn) Close() error {
	return c.gc.Close()
}

func NewGnetServer(addr string, h *hub.Hub) *GnetServer {
	return &GnetServer{hub: h, addr: addr}
}

func (s *GnetServer) Run() error {
	log.Printf("gnet websocket IM listening on %s", s.addr)
	return gnet.Run(s, s.addr,
		gnet.WithMulticore(true),
		gnet.WithReusePort(true),
		gnet.WithTCPKeepAlive(time.Minute),
	)
}

func (s *GnetServer) OnBoot(eng gnet.Engine) gnet.Action {
	s.eng = eng
	return gnet.None
}

func (s *GnetServer) OnOpen(c gnet.Conn) ([]byte, gnet.Action) {
	id := fmt.Sprintf("gnet-%d-%s", s.connSeq.Add(1), uuid.NewString()[:8])
	gc := &gnetConn{id: id, gc: c}
	c.SetContext(gc)
	s.conns.Store(id, gc)
	return nil, gnet.None
}

func (s *GnetServer) OnClose(c gnet.Conn, err error) gnet.Action {
	if ctx, ok := c.Context().(*gnetConn); ok {
		s.hub.Unregister(ctx.id)
		s.conns.Delete(ctx.id)
	}
	return gnet.None
}

func (s *GnetServer) OnTraffic(c gnet.Conn) gnet.Action {
	ctx, ok := c.Context().(*gnetConn)
	if !ok {
		return gnet.Close
	}
	buf, _ := c.Next(-1)
	if len(buf) == 0 {
		return gnet.None
	}

	if !ctx.upgraded {
		rest, err := s.upgrade(ctx, buf)
		if err != nil {
			log.Printf("ws upgrade failed: %v", err)
			return gnet.Close
		}
		if len(rest) == 0 {
			return gnet.None
		}
		buf = rest
	}

	return s.consumeFrames(ctx, buf)
}

func (s *GnetServer) upgrade(ctx *gnetConn, data []byte) ([]byte, error) {
	if len(ctx.fragBuf) > 0 {
		data = append(ctx.fragBuf, data...)
		ctx.fragBuf = nil
	}
	// Need full HTTP headers
	idx := bytes.Index(data, []byte("\r\n\r\n"))
	if idx < 0 {
		ctx.fragBuf = append([]byte{}, data...)
		return nil, nil
	}
	header := string(data[:idx])
	rest := data[idx+4:]

	if !strings.Contains(strings.ToUpper(header), "UPGRADE: WEBSOCKET") {
		return nil, errors.New("not a websocket upgrade")
	}
	key := headerValue(header, "Sec-WebSocket-Key")
	if key == "" {
		return nil, errors.New("missing Sec-WebSocket-Key")
	}

	// parse query from request line
	firstLine := strings.SplitN(header, "\r\n", 2)[0]
	path := "/"
	parts := strings.Fields(firstLine)
	if len(parts) >= 2 {
		path = parts[1]
	}
	role, userID, userName, csID, groupID, skill, isAdmin := parseQuery(path)

	accept := computeAccept(key)
	resp := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n\r\n"
	if err := ctx.gc.AsyncWrite([]byte(resp), nil); err != nil {
		return nil, err
	}

	ctx.upgraded = true
	ctx.role = role
	ctx.userID = userID
	ctx.userName = userName
	ctx.csID = csID
	if ctx.userID == "" {
		ctx.userID = uuid.NewString()
	}
	if ctx.userName == "" {
		if role == protocol.RoleCS {
			ctx.userName = "客服"
		} else {
			ctx.userName = "访客"
		}
	}
	if role == "" {
		role = protocol.RoleUser
		ctx.role = role
	}

	remoteIP := ""
	if ctx.gc != nil {
		remoteIP = ctx.gc.RemoteAddr().String()
		if host, _, err := net.SplitHostPort(remoteIP); err == nil {
			remoteIP = host
		}
	}
	client := &hub.Client{
		Conn:     ctx,
		UserID:   ctx.userID,
		UserName: ctx.userName,
		Role:     ctx.role,
		CSID:     ctx.csID,
		GroupID:  groupID,
		Skill:    skill,
		IsAdmin:  isAdmin,
		ClientIP: remoteIP,
		Sessions: map[string]struct{}{},
	}
	s.hub.Register(client)
	return rest, nil
}

func (s *GnetServer) consumeFrames(ctx *gnetConn, data []byte) gnet.Action {
	buf := data
	if len(ctx.fragBuf) > 0 && ctx.fragOp == 0 {
		// leftover incomplete frame header/body from previous OnTraffic
		buf = append(ctx.fragBuf, data...)
		ctx.fragBuf = nil
	}
	for len(buf) > 0 {
		payload, opcode, n, err := decodeFrame(buf)
		if err == errNeedMore {
			ctx.fragBuf = append([]byte{}, buf...)
			return gnet.None
		}
		if err != nil {
			log.Printf("frame decode error: %v", err)
			return gnet.Close
		}
		buf = buf[n:]
		switch opcode {
		case 0x1: // text
			s.hub.HandleMessage(ctx.id, payload)
		case 0x8: // close
			return gnet.Close
		case 0x9: // ping -> pong
			_ = ctx.gc.AsyncWrite(encodeControlFrame(0xA, payload), nil)
		case 0xA: // pong
		default:
			// ignore binary / continuation for this demo
		}
	}
	return gnet.None
}

func headerValue(headers, key string) string {
	for _, line := range strings.Split(headers, "\r\n") {
		if len(line) == 0 {
			continue
		}
		if i := strings.IndexByte(line, ':'); i > 0 {
			k := strings.TrimSpace(line[:i])
			if strings.EqualFold(k, key) {
				return strings.TrimSpace(line[i+1:])
			}
		}
	}
	return ""
}

func computeAccept(key string) string {
	h := sha1.New()
	h.Write([]byte(key + wsGUID))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

func parseQuery(path string) (role, userID, userName, csID, groupID, skill string, isAdmin bool) {
	role = protocol.RoleUser
	qIdx := strings.IndexByte(path, '?')
	if qIdx < 0 {
		return
	}
	q := path[qIdx+1:]
	for _, part := range strings.Split(q, "&") {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		k, v := kv[0], queryUnescape(kv[1])
		switch k {
		case "role":
			role = v
		case "userId":
			userID = v
		case "userName", "name":
			userName = v
		case "csId":
			csID = v
		case "groupId":
			groupID = v
		case "skill":
			skill = v
		case "isAdmin":
			isAdmin = v == "1" || strings.EqualFold(v, "true")
		}
	}
	return
}

func queryUnescape(s string) string {
	s = strings.ReplaceAll(s, "+", " ")
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '%' && i+2 < len(s) {
			var v byte
			ok := true
			for _, c := range []byte{s[i+1], s[i+2]} {
				v <<= 4
				switch {
				case c >= '0' && c <= '9':
					v |= c - '0'
				case c >= 'a' && c <= 'f':
					v |= c - 'a' + 10
				case c >= 'A' && c <= 'F':
					v |= c - 'A' + 10
				default:
					ok = false
				}
			}
			if ok {
				b.WriteByte(v)
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

var errNeedMore = errors.New("need more")

func decodeFrame(buf []byte) (payload []byte, opcode byte, n int, err error) {
	if len(buf) < 2 {
		return nil, 0, 0, errNeedMore
	}
	b0, b1 := buf[0], buf[1]
	opcode = b0 & 0x0f
	masked := b1&0x80 != 0
	plen := int(b1 & 0x7f)
	pos := 2
	switch plen {
	case 126:
		if len(buf) < 4 {
			return nil, 0, 0, errNeedMore
		}
		plen = int(binary.BigEndian.Uint16(buf[2:4]))
		pos = 4
	case 127:
		if len(buf) < 10 {
			return nil, 0, 0, errNeedMore
		}
		l := binary.BigEndian.Uint64(buf[2:10])
		if l > 1<<20 {
			return nil, 0, 0, errors.New("frame too large")
		}
		plen = int(l)
		pos = 10
	}
	var mask [4]byte
	if masked {
		if len(buf) < pos+4 {
			return nil, 0, 0, errNeedMore
		}
		copy(mask[:], buf[pos:pos+4])
		pos += 4
	}
	if len(buf) < pos+plen {
		return nil, 0, 0, errNeedMore
	}
	payload = make([]byte, plen)
	copy(payload, buf[pos:pos+plen])
	if masked {
		for i := 0; i < plen; i++ {
			payload[i] ^= mask[i%4]
		}
	}
	return payload, opcode, pos + plen, nil
}

func encodeTextFrame(payload []byte) []byte {
	return encodeFrame(0x1, payload)
}

func encodeControlFrame(opcode byte, payload []byte) []byte {
	return encodeFrame(opcode, payload)
}

func encodeFrame(opcode byte, payload []byte) []byte {
	plen := len(payload)
	var header []byte
	header = append(header, 0x80|opcode)
	switch {
	case plen < 126:
		header = append(header, byte(plen))
	case plen <= 65535:
		header = append(header, 126, byte(plen>>8), byte(plen))
	default:
		header = append(header, 127)
		tmp := make([]byte, 8)
		binary.BigEndian.PutUint64(tmp, uint64(plen))
		header = append(header, tmp...)
	}
	return append(header, payload...)
}
