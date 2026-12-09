package p2p

import (
	"errors"
	"time"
)

// Options reúne os prazos da camada de rede. Os três primeiros formam o
// detector de falhas: o par manda sinal de vida a cada HeartbeatInterval;
// calado por mais de SuspectAfter, fica suspeito; calado por mais de
// DeadAfter, a conexão é derrubada e o nó volta a tentar conectar.
type Options struct {
	HeartbeatInterval time.Duration
	SuspectAfter      time.Duration
	DeadAfter         time.Duration

	HandshakeTimeout time.Duration
	DialTimeout      time.Duration
	WriteTimeout     time.Duration

	MinBackoff time.Duration
	MaxBackoff time.Duration

	InboxSize int
}

// DefaultOptions são valores para uma rede local: tolera a perda de dois
// batimentos antes de suspeitar e de cinco antes de desistir.
func DefaultOptions() Options {
	return Options{
		HeartbeatInterval: 1 * time.Second,
		SuspectAfter:      3 * time.Second,
		DeadAfter:         6 * time.Second,
		HandshakeTimeout:  3 * time.Second,
		DialTimeout:       2 * time.Second,
		WriteTimeout:      2 * time.Second,
		MinBackoff:        200 * time.Millisecond,
		MaxBackoff:        5 * time.Second,
		InboxSize:         256,
	}
}

func (o Options) validate() error {
	switch {
	case o.HeartbeatInterval <= 0:
		return errors.New("p2p: HeartbeatInterval precisa ser positivo")
	case o.SuspectAfter <= o.HeartbeatInterval:
		return errors.New("p2p: SuspectAfter precisa ser maior que HeartbeatInterval")
	case o.DeadAfter <= o.SuspectAfter:
		return errors.New("p2p: DeadAfter precisa ser maior que SuspectAfter")
	case o.HandshakeTimeout <= 0, o.DialTimeout <= 0, o.WriteTimeout <= 0:
		return errors.New("p2p: prazos de apresentação, discagem e escrita precisam ser positivos")
	case o.MinBackoff <= 0 || o.MaxBackoff < o.MinBackoff:
		return errors.New("p2p: backoff inválido")
	case o.InboxSize < 0:
		return errors.New("p2p: InboxSize não pode ser negativo")
	}
	return nil
}
