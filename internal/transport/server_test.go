package transport

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/najibyla/dinoCardGame/internal/game"
	"github.com/najibyla/dinoCardGame/internal/hub"
	"github.com/najibyla/dinoCardGame/internal/protocol"
)

// startServer lance un serveur sur un port libre choisi par le systeme et
// renvoie son adresse. Le serveur s'arrete a la fin du test.
func startServer(t *testing.T) string {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ecoute impossible : %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close() // on relache le port, Listen le reprendra juste apres

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	srv := NewServer(hub.New(log, game.Rules{}), log)
	ready := make(chan struct{})
	go func() {
		close(ready)
		_ = srv.Listen(ctx, addr)
	}()
	<-ready

	// Le serveur met quelques instants a ouvrir son ecouteur ; on sonde
	// plutot que de dormir une duree arbitraire.
	for i := 0; i < 100; i++ {
		c, err := net.Dial("tcp", addr)
		if err == nil {
			_ = c.Close()
			return addr
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("le serveur n'ecoute pas sur %s", addr)
	return ""
}

// client est un client de test minimal, qui parle le meme protocole que le
// client LOVE 2D : une ligne JSON par message.
type client struct {
	conn net.Conn
	r    *bufio.Reader
}

func dial(t *testing.T, addr string) *client {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("connexion impossible : %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return &client{conn: conn, r: bufio.NewReader(conn)}
}

func (c *client) send(t *testing.T, typ protocol.Type, payload any) {
	t.Helper()
	env, err := protocol.Encode(typ, payload)
	if err != nil {
		t.Fatalf("encodage : %v", err)
	}
	raw, _ := json.Marshal(env)
	if _, err := c.conn.Write(append(raw, '\n')); err != nil {
		t.Fatalf("envoi : %v", err)
	}
}

func (c *client) await(t *testing.T, want protocol.Type) protocol.Envelope {
	t.Helper()
	_ = c.conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		line, err := c.r.ReadBytes('\n')
		if err != nil {
			t.Fatalf("lecture (attendu %q) : %v", want, err)
		}
		var env protocol.Envelope
		if err := json.Unmarshal(line, &env); err != nil {
			t.Fatalf("JSON invalide recu : %s", line)
		}
		if env.Type == want {
			return env
		}
	}
}

// Le parcours complet : un joueur cree un salon, un second le rejoint avec
// le code, et les deux recoivent un etat ou la partie a commence.
func TestTwoClientsJoinSameRoom(t *testing.T) {
	addr := startServer(t)

	alice := dial(t, addr)
	alice.send(t, protocol.TypeJoin, protocol.JoinPayload{Name: "alice"})
	joined, err := protocol.DecodePayload[protocol.JoinedPayload](alice.await(t, protocol.TypeJoined))
	if err != nil {
		t.Fatalf("joined illisible : %v", err)
	}
	if joined.Room == "" || joined.Seat != 0 {
		t.Fatalf("joined = %+v, attendu un code et la place 0", joined)
	}

	bob := dial(t, addr)
	bob.send(t, protocol.TypeJoin, protocol.JoinPayload{Name: "bob", Room: joined.Room})
	joinedBob, _ := protocol.DecodePayload[protocol.JoinedPayload](bob.await(t, protocol.TypeJoined))
	if joinedBob.Room != joined.Room || joinedBob.Seat != 1 {
		t.Fatalf("bob = %+v, attendu le salon %s et la place 1", joinedBob, joined.Room)
	}

	view, _ := protocol.DecodePayload[map[string]any](bob.await(t, protocol.TypeState))
	if view["phase"] != "playing" {
		t.Errorf("phase = %v, attendu \"playing\"", view["phase"])
	}
}

// Un code inconnu doit donner une erreur explicite, pas une attente muette.
func TestJoinUnknownRoom(t *testing.T) {
	addr := startServer(t)

	c := dial(t, addr)
	c.send(t, protocol.TypeJoin, protocol.JoinPayload{Name: "alice", Room: "ZZZZ"})

	payload, _ := protocol.DecodePayload[protocol.ErrorPayload](c.await(t, protocol.TypeError))
	if payload.Reason != "room_not_found" {
		t.Errorf("motif = %q, attendu \"room_not_found\"", payload.Reason)
	}
}

// Le premier message doit etre un join : tout autre type est refuse.
func TestFirstMessageMustBeJoin(t *testing.T) {
	addr := startServer(t)

	c := dial(t, addr)
	c.send(t, protocol.TypeEndTurn, nil)

	payload, _ := protocol.DecodePayload[protocol.ErrorPayload](c.await(t, protocol.TypeError))
	if payload.Reason != "join_required" {
		t.Errorf("motif = %q, attendu \"join_required\"", payload.Reason)
	}
}

// Un client modifie qui envoie un message reserve au serveur doit etre
// refuse sans que la salle ne le voie jamais.
func TestServerOnlyMessageIsRejected(t *testing.T) {
	addr := startServer(t)

	c := dial(t, addr)
	c.send(t, protocol.TypeJoin, protocol.JoinPayload{Name: "alice"})
	c.await(t, protocol.TypeJoined)

	c.send(t, protocol.TypeState, map[string]any{"phase": "finished"})

	payload, _ := protocol.DecodePayload[protocol.ErrorPayload](c.await(t, protocol.TypeError))
	if payload.Reason != "unsupported_message" {
		t.Errorf("motif = %q, attendu \"unsupported_message\"", payload.Reason)
	}
}
