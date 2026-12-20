package game

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/najibyla/dinoCardGame/internal/protocol"
)

// fakeClient remplace une vraie connexion. C'est tout l'interet de
// l'interface Client : la salle se teste sans ouvrir un seul socket.
type fakeClient struct {
	received chan protocol.Envelope
}

func newFakeClient() *fakeClient {
	return &fakeClient{received: make(chan protocol.Envelope, 32)}
}

func (f *fakeClient) WriteMessage(t protocol.Type, payload any) error {
	env, err := protocol.Encode(t, payload)
	if err != nil {
		return err
	}
	select {
	case f.received <- env:
	default: // tampon plein : le test ne lit pas assez vite, on ignore
	}
	return nil
}

func (f *fakeClient) Close() error { return nil }

// await attend un message d'un type donne, en ignorant les autres.
func (f *fakeClient) await(t *testing.T, want protocol.Type) protocol.Envelope {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case env := <-f.received:
			if env.Type == want {
				return env
			}
		case <-deadline:
			t.Fatalf("aucun message de type %q recu avant expiration", want)
		}
	}
}

// awaitState attend un message d'etat qui satisfait une condition. Les
// etats precedents sont ignores : un joueur en recoit un a chaque
// evenement de la salle, et le test ne s'interesse qu'a l'un d'eux.
func (f *fakeClient) awaitState(t *testing.T, cond func(map[string]any) bool) map[string]any {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case env := <-f.received:
			if env.Type != protocol.TypeState {
				continue
			}
			view, err := protocol.DecodePayload[map[string]any](env)
			if err != nil {
				t.Fatalf("etat illisible : %v", err)
			}
			if cond(view) {
				return view
			}
		case <-deadline:
			t.Fatal("aucun etat conforme recu avant expiration")
		}
	}
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// Deux joueurs entrent, la partie passe d'elle-meme en phase playing.
func TestRoomStartsWhenFull(t *testing.T) {
	room := NewRoom("TEST", testLogger())
	defer room.Close()

	c1, c2 := newFakeClient(), newFakeClient()

	seat1, _, err := room.Join("alice", c1)
	if err != nil || seat1 != SeatOne {
		t.Fatalf("premier join = (%d, %v)", seat1, err)
	}
	seat2, _, err := room.Join("bob", c2)
	if err != nil || seat2 != SeatTwo {
		t.Fatalf("deuxieme join = (%d, %v)", seat2, err)
	}

	// Le premier etat recu correspond a l'entree d'alice, ou la phase est
	// encore "waiting" ; on attend celui qui suit l'entree de bob.
	view := c1.awaitState(t, func(v map[string]any) bool {
		return v["phase"] == string(PhasePlaying)
	})
	players, ok := view["players"].([]any)
	if !ok || len(players) != MaxSeats {
		t.Errorf("la vue devrait contenir %d joueurs, obtenu %v", MaxSeats, view["players"])
	}
}

// La table ne contient que deux places.
func TestRoomRejectsThirdPlayer(t *testing.T) {
	room := NewRoom("TEST", testLogger())
	defer room.Close()

	_, _, _ = room.Join("alice", newFakeClient())
	_, _, _ = room.Join("bob", newFakeClient())

	if _, _, err := room.Join("carol", newFakeClient()); err == nil {
		t.Fatal("un troisieme joueur a ete accepte")
	}
}

// Jouer hors de son tour doit etre refuse, et l'erreur n'aller qu'au
// fautif.
func TestPlayCardOutOfTurnIsRefused(t *testing.T) {
	room := NewRoom("TEST", testLogger())
	defer room.Close()

	c1, c2 := newFakeClient(), newFakeClient()
	_, _, _ = room.Join("alice", c1)
	seat2, _, _ := room.Join("bob", c2)

	env, _ := protocol.Encode(protocol.TypePlayCard, protocol.PlayCardPayload{CardID: "raptor"})
	if err := room.Submit(Command{Seat: seat2, Message: env}); err != nil {
		t.Fatalf("Submit a echoue : %v", err)
	}

	got := c2.await(t, protocol.TypeError)
	payload, _ := protocol.DecodePayload[protocol.ErrorPayload](got)
	if payload.Reason != "not_your_turn" {
		t.Errorf("motif = %q, attendu \"not_your_turn\"", payload.Reason)
	}
}

// Le controle central contre la triche : annoncer une carte qu'on n'a pas
// doit etre refuse, meme pendant son propre tour.
func TestPlayCardNotInHandIsRefused(t *testing.T) {
	room := NewRoom("TEST", testLogger())
	defer room.Close()

	c1 := newFakeClient()
	seat1, _, _ := room.Join("alice", c1)
	_, _, _ = room.Join("bob", newFakeClient())

	env, _ := protocol.Encode(protocol.TypePlayCard, protocol.PlayCardPayload{CardID: "carte_inventee"})
	_ = room.Submit(Command{Seat: seat1, Message: env})

	got := c1.await(t, protocol.TypeError)
	payload, _ := protocol.DecodePayload[protocol.ErrorPayload](got)
	if payload.Reason != "card_not_in_hand" {
		t.Errorf("motif = %q, attendu \"card_not_in_hand\"", payload.Reason)
	}
}

// Passer son tour donne la main a l'adversaire.
func TestEndTurnPassesTurn(t *testing.T) {
	room := NewRoom("TEST", testLogger())
	defer room.Close()

	c1 := newFakeClient()
	seat1, _, _ := room.Join("alice", c1)
	_, _, _ = room.Join("bob", newFakeClient())

	env, _ := protocol.Encode(protocol.TypeEndTurn, nil)
	_ = room.Submit(Command{Seat: seat1, Message: env})

	c1.awaitState(t, func(v map[string]any) bool {
		turn, ok := v["turn"].(float64)
		return ok && int(turn) == int(SeatTwo)
	})
}

// Un ping recoit un pong : le maintien de connexion fonctionne meme avant
// que la partie ne commence.
func TestPingPong(t *testing.T) {
	room := NewRoom("TEST", testLogger())
	defer room.Close()

	c1 := newFakeClient()
	seat1, _, _ := room.Join("alice", c1)

	env, _ := protocol.Encode(protocol.TypePing, nil)
	_ = room.Submit(Command{Seat: seat1, Message: env})
	c1.await(t, protocol.TypePong)
}
