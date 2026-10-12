// Package p2p wraps pion/webrtc for the GonzaGo game DataChannel.
package p2p

import (
	"encoding/json"
	"fmt"
	"log"
	"sync"

	"github.com/pion/webrtc/v4"
)

// defaultICEServers uses Google's public STUN only.
// TURN can be added later by appending to this slice.
var defaultICEServers = []webrtc.ICEServer{
	{URLs: []string{"stun:stun.l.google.com:19302"}},
}

// ICECandidateJSON is the wire format for trickle ICE over the signaling channel.
type ICECandidateJSON struct {
	Candidate     string `json:"candidate"`
	SDPMid        string `json:"sdpMid"`
	SDPMLineIndex uint16 `json:"sdpMLineIndex"`
}

// Peer wraps a pion PeerConnection and the game DataChannel.
type Peer struct {
	pc      *webrtc.PeerConnection
	dc      *webrtc.DataChannel   // non-nil once the DataChannel is open
	recv    chan GameMessage      // inbound messages from the remote peer
	ready   chan struct{}         // closed when DataChannel is open
	IceCand chan ICECandidateJSON // outbound ICE candidates to send via signaling

	done     chan struct{} // closed when the connection fails or closes
	doneOnce sync.Once

	iceMu      sync.Mutex
	remoteSet  bool                      // remote description applied
	pendingICE []webrtc.ICECandidateInit // candidates received before it
}

// NewPeer creates a PeerConnection with STUN.
// extraICE allows adding TURN servers at runtime.
func NewPeer(extraICE []webrtc.ICEServer) (*Peer, error) {
	servers := append(defaultICEServers, extraICE...)
	cfg := webrtc.Configuration{ICEServers: servers}

	pc, err := webrtc.NewPeerConnection(cfg)
	if err != nil {
		return nil, fmt.Errorf("NewPeerConnection: %w", err)
	}

	p := &Peer{
		pc:      pc,
		recv:    make(chan GameMessage, 64),
		ready:   make(chan struct{}),
		IceCand: make(chan ICECandidateJSON, 64),
		done:    make(chan struct{}),
	}

	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		if s == webrtc.PeerConnectionStateFailed || s == webrtc.PeerConnectionStateClosed {
			p.markDone()
		}
	})

	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		j := c.ToJSON()
		cand := ICECandidateJSON{
			Candidate:     j.Candidate,
			SDPMid:        *j.SDPMid,
			SDPMLineIndex: *j.SDPMLineIndex,
		}
		select {
		case p.IceCand <- cand:
		default:
		}
	})

	return p, nil
}

// CreateOffer creates the DataChannel and an SDP offer (Black/creator side).
func (p *Peer) CreateOffer() (string, error) {
	dc, err := p.pc.CreateDataChannel("game", &webrtc.DataChannelInit{
		Ordered: boolPtr(true),
	})
	if err != nil {
		return "", fmt.Errorf("CreateDataChannel: %w", err)
	}
	p.setupDC(dc)

	offer, err := p.pc.CreateOffer(nil)
	if err != nil {
		return "", fmt.Errorf("CreateOffer: %w", err)
	}
	if err := p.pc.SetLocalDescription(offer); err != nil {
		return "", fmt.Errorf("SetLocalDescription: %w", err)
	}
	return offer.SDP, nil
}

// HandleOffer processes a remote SDP offer and returns an answer (White/joiner side).
func (p *Peer) HandleOffer(sdp string) (string, error) {
	// White side receives the DataChannel via OnDataChannel.
	p.pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		p.setupDC(dc)
	})

	offer := webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: sdp}
	if err := p.setRemote(offer); err != nil {
		return "", fmt.Errorf("SetRemoteDescription: %w", err)
	}
	answer, err := p.pc.CreateAnswer(nil)
	if err != nil {
		return "", fmt.Errorf("CreateAnswer: %w", err)
	}
	if err := p.pc.SetLocalDescription(answer); err != nil {
		return "", fmt.Errorf("SetLocalDescription: %w", err)
	}
	return answer.SDP, nil
}

// HandleAnswer processes a remote SDP answer (Black side, after HandleOffer on White).
func (p *Peer) HandleAnswer(sdp string) error {
	answer := webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: sdp}
	return p.setRemote(answer)
}

// setRemote applies the remote description and then the ICE candidates that
// arrived before it (the peer may send candidates ahead of its answer).
func (p *Peer) setRemote(desc webrtc.SessionDescription) error {
	p.iceMu.Lock()
	defer p.iceMu.Unlock()
	if err := p.pc.SetRemoteDescription(desc); err != nil {
		return err
	}
	p.remoteSet = true
	for _, c := range p.pendingICE {
		if err := p.pc.AddICECandidate(c); err != nil {
			log.Printf("p2p: add buffered ICE candidate: %v", err)
		}
	}
	p.pendingICE = nil
	return nil
}

// AddICECandidate adds a trickle ICE candidate received from the signaling server.
func (p *Peer) AddICECandidate(cand ICECandidateJSON) error {
	mid := cand.SDPMid
	idx := cand.SDPMLineIndex
	init := webrtc.ICECandidateInit{
		Candidate:     cand.Candidate,
		SDPMid:        &mid,
		SDPMLineIndex: &idx,
	}
	p.iceMu.Lock()
	defer p.iceMu.Unlock()
	if !p.remoteSet {
		p.pendingICE = append(p.pendingICE, init)
		return nil
	}
	return p.pc.AddICECandidate(init)
}

// Ready returns a channel closed when the DataChannel is open and ready to use.
func (p *Peer) Ready() <-chan struct{} {
	return p.ready
}

// Done returns a channel closed when the connection to the remote peer fails
// or the DataChannel/PeerConnection is closed (by either side).
func (p *Peer) Done() <-chan struct{} {
	return p.done
}

func (p *Peer) markDone() {
	p.doneOnce.Do(func() { close(p.done) })
}

// Recv returns the channel for inbound GameMessages from the remote peer.
func (p *Peer) Recv() <-chan GameMessage {
	return p.recv
}

// Send transmits a GameMessage over the DataChannel. Blocks until the DC is open.
func (p *Peer) Send(m GameMessage) error {
	<-p.ready
	data, err := Encode(m)
	if err != nil {
		return err
	}
	return p.dc.Send(data)
}

// Close tears down the PeerConnection.
func (p *Peer) Close() error {
	return p.pc.Close()
}

func (p *Peer) setupDC(dc *webrtc.DataChannel) {
	p.dc = dc
	dc.OnOpen(func() {
		log.Printf("p2p: DataChannel '%s' abierto", dc.Label())
		close(p.ready)
	})
	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		gm, err := Decode(msg.Data)
		if err != nil {
			log.Printf("p2p: decode error: %v", err)
			return
		}
		select {
		case p.recv <- gm:
		default:
			log.Println("p2p: recv queue full, dropping message")
		}
	})
	dc.OnClose(func() {
		log.Printf("p2p: DataChannel '%s' cerrado", dc.Label())
		p.markDone()
	})
}

// marshalICE is a helper to marshal ICECandidateInit as JSON for signaling.
func marshalICE(c ICECandidateJSON) ([]byte, error) {
	return json.Marshal(c)
}

func boolPtr(b bool) *bool { return &b }
