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

// --- la vue d'un joueur sur la partie ---

// Card est un exemplaire de carte tel qu'il circule sur le reseau. Le type
// vit dans protocol parce que c'est avant tout une forme de message : le
// serveur et le client doivent s'accorder dessus, et le client ne doit pas
// avoir a deviner les noms de champs.
type Card struct {
	ID    string `json:"id"`
	DefID string `json:"def_id"`
	Name  string `json:"name"`

	Strength int `json:"strength"`
	CostFood int `json:"cost_food,omitempty"`
	CostAmi  int `json:"cost_ami,omitempty"`
}

// PlayerView est ce qu'un joueur apprend sur un participant, lui-meme
// inclus.
type PlayerView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Seat      int    `json:"seat"`
	Board     []Card `json:"board"`
	Connected bool   `json:"connected"`
	HandSize  int    `json:"hand_size"`

	// Hand est un pointeur et non une tranche : seul son proprietaire doit
	// recevoir ce champ, et un pointeur nil disparait du JSON alors qu'une
	// tranche vide produirait "hand":[]. La difference est exactement
	// celle entre "tu ne sais pas" et "sa main est vide".
	Hand *[]Card `json:"hand,omitempty"`
}

// StateView est l'etat tel qu'un joueur donne a le droit de le voir.
type StateView struct {
	Room    string       `json:"room"`
	Phase   string       `json:"phase"`
	Turn    int          `json:"turn"`
	You     int          `json:"you"`
	Players []PlayerView `json:"players"`
	Winner  *int         `json:"winner,omitempty"`
}
