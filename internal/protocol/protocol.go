// Package protocol definit les messages echanges entre le client LOVE 2D
// et le serveur. Le transport est du TCP avec un message JSON par ligne,
// ce qui evite d'ajouter une dependance WebSocket cote Lua : LOVE embarque
// deja luasocket, qui sait lire et ecrire des lignes.
package protocol

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Type identifie la nature d'un message. Le champ "type" est le seul que
// l'on decode systematiquement : il determine comment lire le reste.
type Type string

// Messages envoyes par le client vers le serveur.
const (
	TypeJoin     Type = "join"      // rejoindre ou creer un salon
	TypePlayCard Type = "play_card" // jouer une carte depuis sa main
	TypeEndTurn  Type = "end_turn"  // passer la main a l'adversaire
	TypePing     Type = "ping"      // maintien de connexion
)

// Messages envoyes par le serveur vers le client.
const (
	TypeJoined Type = "joined" // confirmation d'entree dans un salon
	TypeState  Type = "state"  // etat complet de la partie
	TypeError  Type = "error"  // refus d'une action, avec un motif
	TypePong   Type = "pong"   // reponse au ping
)

// Envelope est la forme commune de tout message. La charge utile reste brute
// tant que le type n'a pas ete lu : c'est ce qui permet de decoder en deux
// temps sans connaitre la structure a l'avance.
type Envelope struct {
	Type    Type            `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// ErrUnknownType signale un message dont le type n'est pas reconnu. Le
// serveur repond par une erreur plutot que de fermer la connexion : un
// client plus recent peut envoyer des types que cette version ignore.
var ErrUnknownType = errors.New("protocol: type de message inconnu")

// --- charges utiles client ---

// JoinPayload accompagne un message join. Un code de salon vide demande au
// serveur d'en creer un nouveau et de renvoyer son code.
type JoinPayload struct {
	Room string `json:"room,omitempty"`
	Name string `json:"name"`
}

// PlayCardPayload designe la carte jouee et la zone visee. Le client
// n'envoie que des identifiants : c'est le serveur qui verifie que la carte
// est bien dans la main du joueur et que la zone est legale.
type PlayCardPayload struct {
	CardID string `json:"card_id"`
	Zone   string `json:"zone"`
}

// --- charges utiles serveur ---

// JoinedPayload confirme l'entree dans un salon et attribue un identifiant
// de joueur, que le client replace dans l'etat recu ensuite.
type JoinedPayload struct {
	Room     string `json:"room"`
	PlayerID string `json:"player_id"`
	Seat     int    `json:"seat"` // 0 ou 1
}

// ErrorPayload porte un motif lisible par une machine. Le client choisit
// lui-meme comment l'afficher, le serveur ne fait pas de mise en forme.
type ErrorPayload struct {
	Reason string `json:"reason"`
}

// Encode fabrique une enveloppe a partir d'un type et d'une charge utile.
// Passer nil comme charge utile produit un message sans champ payload.
func Encode(t Type, payload any) (Envelope, error) {
	if payload == nil {
		return Envelope{Type: t}, nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return Envelope{}, fmt.Errorf("protocol: encodage de %s: %w", t, err)
	}
	return Envelope{Type: t, Payload: raw}, nil
}

// DecodePayload relit la charge utile dans la structure attendue. Elle est
// generique pour eviter d'ecrire une fonction par type de message.
func DecodePayload[T any](e Envelope) (T, error) {
	var out T
	if len(e.Payload) == 0 {
		return out, nil // un message sans charge utile reste valide
	}
	if err := json.Unmarshal(e.Payload, &out); err != nil {
		return out, fmt.Errorf("protocol: decodage de %s: %w", e.Type, err)
	}
	return out, nil
}

// IsClientType indique si un type peut legitimement venir d'un client. Le
// serveur rejette les autres : rien n'empeche un client modifie d'envoyer
// un message "state" pour tenter de reecrire la partie.
func IsClientType(t Type) bool {
	switch t {
	case TypeJoin, TypePlayCard, TypeEndTurn, TypePing:
		return true
	default:
		return false
	}
}
