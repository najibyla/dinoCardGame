package protocol

import (
	"encoding/json"
	"testing"
)

// Un aller-retour encodage/decodage doit rendre la charge utile intacte.
func TestEncodeDecodeRoundTrip(t *testing.T) {
	in := PlayCardPayload{CardID: "raptor_01", Zone: "attack"}

	env, err := Encode(TypePlayCard, in)
	if err != nil {
		t.Fatalf("Encode a echoue : %v", err)
	}
	if env.Type != TypePlayCard {
		t.Errorf("type = %q, attendu %q", env.Type, TypePlayCard)
	}

	out, err := DecodePayload[PlayCardPayload](env)
	if err != nil {
		t.Fatalf("DecodePayload a echoue : %v", err)
	}
	if out != in {
		t.Errorf("charge utile = %+v, attendu %+v", out, in)
	}
}

// Un message sans charge utile reste valide : end_turn et ping n'en ont pas.
func TestEncodeNilPayload(t *testing.T) {
	env, err := Encode(TypeEndTurn, nil)
	if err != nil {
		t.Fatalf("Encode a echoue : %v", err)
	}
	if len(env.Payload) != 0 {
		t.Errorf("payload = %q, attendu vide", env.Payload)
	}

	// Le champ doit disparaitre du JSON, pas valoir null.
	raw, _ := json.Marshal(env)
	if string(raw) != `{"type":"end_turn"}` {
		t.Errorf("JSON = %s", raw)
	}
}

// Une charge utile malformee doit remonter une erreur, pas une valeur vide.
func TestDecodePayloadMalformed(t *testing.T) {
	env := Envelope{Type: TypeJoin, Payload: json.RawMessage(`{"room":`)}
	if _, err := DecodePayload[JoinPayload](env); err == nil {
		t.Fatal("erreur attendue sur du JSON tronque")
	}
}

// Seuls les types envoyes par un client doivent etre acceptes : un message
// "state" fabrique ne doit jamais atteindre la logique de jeu.
func TestIsClientType(t *testing.T) {
	cases := map[Type]bool{
		TypeJoin:     true,
		TypePlayCard: true,
		TypeEndTurn:  true,
		TypePing:     true,
		TypeState:    false,
		TypeJoined:   false,
		TypeError:    false,
		TypePong:     false,
		Type("hack"): false,
	}
	for typ, want := range cases {
		if got := IsClientType(typ); got != want {
			t.Errorf("IsClientType(%q) = %v, attendu %v", typ, got, want)
		}
	}
}
