package transport

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"time"

	"github.com/najibyla/dinoCardGame/internal/game"
	"github.com/najibyla/dinoCardGame/internal/hub"
	"github.com/najibyla/dinoCardGame/internal/protocol"
)

// joinTimeout borne le temps dont dispose un client pour envoyer son
// message join. Sans cela, une connexion ouverte et muette consommerait
// une goroutine indefiniment.
const joinTimeout = 10 * time.Second

// Server accepte les connexions TCP et confie chacune a une goroutine.
type Server struct {
	hub *hub.Hub
	log *slog.Logger
}

// NewServer assemble le serveur.
func NewServer(h *hub.Hub, log *slog.Logger) *Server {
	return &Server{hub: h, log: log}
}

// Listen accepte les connexions jusqu'a l'annulation du contexte.
func (s *Server) Listen(ctx context.Context, addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	s.log.Info("serveur a l'ecoute", "addr", ln.Addr().String())

	// Fermer l'ecouteur debloque Accept, qui renverra une erreur : c'est la
	// facon idiomatique d'arreter une boucle d'acceptation en Go.
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()

	for {
		raw, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil // arret demande, pas une panne
			}
			return err
		}
		go s.handle(ctx, New(raw))
	}
}

// handle gere le cycle de vie d'une connexion : rejoindre un salon, puis
// relayer les intentions jusqu'a la deconnexion.
func (s *Server) handle(ctx context.Context, c *Conn) {
	defer c.Close()
	log := s.log.With("peer", c.RemoteAddr())

	room, seat, err := s.waitForJoin(c)
	if err != nil {
		log.Info("connexion abandonnee avant join", "err", err)
		return
	}
	defer room.Leave(seat)

	for {
		if ctx.Err() != nil {
			return
		}
		env, err := c.Read()
		if err != nil {
			if !errors.Is(err, io.EOF) {
				log.Info("lecture interrompue", "err", err)
			}
			return
		}
		// Un client ne peut envoyer que des types de client. Refuser ici
		// evite qu'un message "state" force fabrique atteigne la salle.
		if !protocol.IsClientType(env.Type) {
			_ = c.WriteMessage(protocol.TypeError, protocol.ErrorPayload{Reason: "unsupported_message"})
			continue
		}
		if err := room.Submit(game.Command{Seat: seat, Message: env}); err != nil {
			_ = c.WriteMessage(protocol.TypeError, protocol.ErrorPayload{Reason: "server_busy"})
		}
	}
}

// waitForJoin lit le premier message, qui doit etre un join, et place le
// joueur dans un salon existant ou nouveau.
func (s *Server) waitForJoin(c *Conn) (*game.Room, game.Seat, error) {
	_ = c.raw.SetReadDeadline(time.Now().Add(joinTimeout))
	env, err := c.Read()
	if err != nil {
		return nil, 0, err
	}
	// Le delai ne vaut que pour cette etape : ensuite un joueur a le droit
	// de reflechir longuement avant de jouer.
	_ = c.raw.SetReadDeadline(time.Time{})

	if env.Type != protocol.TypeJoin {
		_ = c.WriteMessage(protocol.TypeError, protocol.ErrorPayload{Reason: "join_required"})
		return nil, 0, errors.New("premier message different de join")
	}
	payload, err := protocol.DecodePayload[protocol.JoinPayload](env)
	if err != nil {
		_ = c.WriteMessage(protocol.TypeError, protocol.ErrorPayload{Reason: "malformed_payload"})
		return nil, 0, err
	}

	var room *game.Room
	if payload.Room == "" {
		room, err = s.hub.Create()
		if err != nil {
			_ = c.WriteMessage(protocol.TypeError, protocol.ErrorPayload{Reason: "cannot_create_room"})
			return nil, 0, err
		}
	} else {
		var ok bool
		room, ok = s.hub.Get(payload.Room)
		if !ok {
			_ = c.WriteMessage(protocol.TypeError, protocol.ErrorPayload{Reason: "room_not_found"})
			return nil, 0, errors.New("salon introuvable")
		}
	}

	seat, id, err := room.Join(payload.Name, c)
	if err != nil {
		_ = c.WriteMessage(protocol.TypeError, protocol.ErrorPayload{Reason: "room_full"})
		return nil, 0, err
	}
	// La confirmation joined est emise par la salle, pas ici : seule sa
	// goroutine peut garantir qu'elle precede le premier etat.
	_ = id
	return room, seat, nil
}
