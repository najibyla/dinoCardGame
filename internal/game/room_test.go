package game

import (
	"io"
	"log/slog"
	"strings"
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

// testRules fournit un paquet minuscule et une main de 2 cartes : assez
// pour verifier la distribution, assez petit pour epuiser la pioche a
// volonte.
func testRules() Rules {
	deck, err := LoadDeck(strings.NewReader(`{
		"name": "test",
		"cards": [
			{"id": "alpha", "name": "Alpha", "qty": 3, "strength": 1},
			{"id": "beta",  "name": "Beta",  "qty": 3, "strength": 2}
		]
	}`))
	if err != nil {
		panic(err) // un paquet de test invalide est une erreur de programmation
	}
	return Rules{Deck: deck, HandSize: 2}
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// Deux joueurs entrent, la partie passe d'elle-meme en phase playing.
func TestRoomStartsWhenFull(t *testing.T) {
	room := NewRoom("TEST", testRules(), testLogger())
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
	room := NewRoom("TEST", testRules(), testLogger())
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
	room := NewRoom("TEST", testRules(), testLogger())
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
	room := NewRoom("TEST", testRules(), testLogger())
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
	room := NewRoom("TEST", testRules(), testLogger())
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
	room := NewRoom("TEST", testRules(), testLogger())
	defer room.Close()

	c1 := newFakeClient()
	seat1, _, _ := room.Join("alice", c1)

	env, _ := protocol.Encode(protocol.TypePing, nil)
	_ = room.Submit(Command{Seat: seat1, Message: env})
	c1.await(t, protocol.TypePong)
}

// Au demarrage, chaque joueur recoit sa main et la pioche diminue
// d'autant. C'est le jalon 3 : hand_size cesse d'etre a zero.
func TestOpeningHandsAreDealt(t *testing.T) {
	rules := testRules()
	total := rules.Deck.Len()

	room := NewRoom("TEST", rules, testLogger())
	defer room.Close()

	c1, c2 := newFakeClient(), newFakeClient()
	_, _, _ = room.Join("alice", c1)
	_, _, _ = room.Join("bob", c2)

	view := c1.awaitState(t, func(v map[string]any) bool {
		return v["phase"] == string(PhasePlaying)
	})
	players, _ := view["players"].([]any)
	if len(players) != MaxSeats {
		t.Fatalf("vue a %d joueurs, attendu %d", len(players), MaxSeats)
	}

	me, _ := players[0].(map[string]any)
	hand, ok := me["hand"].([]any)
	if !ok || len(hand) != rules.HandSize {
		t.Errorf("main = %v, attendu %d cartes", me["hand"], rules.HandSize)
	}

	// L'adversaire : on connait la taille de sa main, jamais son contenu.
	them, _ := players[1].(map[string]any)
	if _, leaked := them["hand"]; leaked {
		t.Error("la main de l'adversaire a ete divulguee")
	}
	if size, _ := them["hand_size"].(float64); int(size) != rules.HandSize {
		t.Errorf("hand_size adverse = %v, attendu %d", them["hand_size"], rules.HandSize)
	}

	// La distribution puise bien dans la copie de cette salle.
	if total != rules.Deck.Len() {
		t.Errorf("le paquet partage a ete entame : %d puis %d", total, rules.Deck.Len())
	}
}

// Deux salles ouvertes avec les memes regles ne doivent pas se disputer
// les cartes : chacune travaille sur sa propre copie.
func TestRoomsDoNotShareDeck(t *testing.T) {
	rules := testRules()

	for _, code := range []string{"A", "B"} {
		room := NewRoom(code, rules, testLogger())
		defer room.Close()

		c := newFakeClient()
		_, _, _ = room.Join("alice", c)
		_, _, _ = room.Join("bob", newFakeClient())

		view := c.awaitState(t, func(v map[string]any) bool {
			return v["phase"] == string(PhasePlaying)
		})
		players, _ := view["players"].([]any)
		me, _ := players[0].(map[string]any)
		if hand, _ := me["hand"].([]any); len(hand) != rules.HandSize {
			t.Fatalf("salle %s : main de %d cartes, attendu %d", code, len(hand), rules.HandSize)
		}
	}
}

// Une carte reellement en main doit pouvoir etre jouee : elle quitte la
// main et apparait sur le plateau.
func TestPlayCardFromHandSucceeds(t *testing.T) {
	room := NewRoom("TEST", testRules(), testLogger())
	defer room.Close()

	c1 := newFakeClient()
	seat1, _, _ := room.Join("alice", c1)
	_, _, _ = room.Join("bob", newFakeClient())

	view := c1.awaitState(t, func(v map[string]any) bool {
		return v["phase"] == string(PhasePlaying)
	})
	players, _ := view["players"].([]any)
	me, _ := players[0].(map[string]any)
	hand, _ := me["hand"].([]any)
	first, _ := hand[0].(map[string]any)
	cardID, _ := first["id"].(string)

	env, _ := protocol.Encode(protocol.TypePlayCard, protocol.PlayCardPayload{CardID: cardID, Zone: "attack"})
	_ = room.Submit(Command{Seat: seat1, Message: env})

	after := c1.awaitState(t, func(v map[string]any) bool {
		ps, _ := v["players"].([]any)
		if len(ps) == 0 {
			return false
		}
		p, _ := ps[0].(map[string]any)
		board, _ := p["board"].([]any)
		return len(board) == 1
	})
	ps, _ := after["players"].([]any)
	p, _ := ps[0].(map[string]any)
	if h, _ := p["hand"].([]any); len(h) != 1 {
		t.Errorf("main = %d cartes apres avoir joue, attendu 1", len(h))
	}
}

// Passer son tour fait piocher : la main se reconstitue.
func TestEndTurnDrawsACard(t *testing.T) {
	room := NewRoom("TEST", testRules(), testLogger())
	defer room.Close()

	c1 := newFakeClient()
	seat1, _, _ := room.Join("alice", c1)
	_, _, _ = room.Join("bob", newFakeClient())
	c1.awaitState(t, func(v map[string]any) bool { return v["phase"] == string(PhasePlaying) })

	env, _ := protocol.Encode(protocol.TypeEndTurn, nil)
	_ = room.Submit(Command{Seat: seat1, Message: env})

	c1.awaitState(t, func(v map[string]any) bool {
		ps, _ := v["players"].([]any)
		if len(ps) == 0 {
			return false
		}
		p, _ := ps[0].(map[string]any)
		h, _ := p["hand"].([]any)
		return len(h) == 3 // 2 distribuees + 1 piochee
	})
}
