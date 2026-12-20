// Package hub tient le registre des salons ouverts et distribue les codes
// que les joueurs s'echangent pour se retrouver.
package hub

import (
	"crypto/rand"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/najibyla/dinoCardGame/internal/game"
)

// codeAlphabet exclut I, O, 0 et 1 : un code se lit a voix haute ou se
// recopie depuis un ecran, et ces caracteres se confondent.
const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// codeLength de 4 donne plus d'un million de combinaisons, largement assez
// pour des salons ephemeres.
const codeLength = 4

// Hub protege la carte des salons par un mutex. Contrairement a l'etat
// d'une partie, ce registre est touche par toutes les goroutines de
// connexion, donc un proprietaire unique n'aurait pas de sens ici.
type Hub struct {
	mu    sync.Mutex
	rooms map[string]*game.Room
	rules game.Rules
	log   *slog.Logger
}

// New cree un hub vide. Les regles, paquet compris, sont les memes pour
// toutes les parties ouvertes par ce hub.
func New(log *slog.Logger, rules game.Rules) *Hub {
	return &Hub{
		rooms: make(map[string]*game.Room),
		rules: rules,
		log:   log,
	}
}

// Create ouvre un salon avec un code neuf.
func (h *Hub) Create() (*game.Room, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	// Dix tentatives suffisent : la table serait deja pleine a 99 % avant
	// d'echouer, et mieux vaut une erreur claire qu'une boucle infinie.
	for attempt := 0; attempt < 10; attempt++ {
		code, err := newCode()
		if err != nil {
			return nil, err
		}
		if _, taken := h.rooms[code]; taken {
			continue
		}
		room := game.NewRoom(code, h.rules, h.log)
		h.rooms[code] = room
		h.log.Info("salon cree", "room", code, "total", len(h.rooms))
		return room, nil
	}
	return nil, fmt.Errorf("hub: aucun code libre apres 10 tentatives")
}

// Get retrouve un salon. La comparaison ignore la casse : un joueur qui
// tape son code en minuscules doit arriver au bon endroit.
func (h *Hub) Get(code string) (*game.Room, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	room, ok := h.rooms[strings.ToUpper(strings.TrimSpace(code))]
	return room, ok
}

// Remove ferme un salon et le retire du registre.
func (h *Hub) Remove(code string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if room, ok := h.rooms[code]; ok {
		room.Close()
		delete(h.rooms, code)
		h.log.Info("salon ferme", "room", code, "total", len(h.rooms))
	}
}

// Count sert aux journaux et aux tests.
func (h *Hub) Count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.rooms)
}

// newCode tire un code au hasard. crypto/rand plutot que math/rand : un
// code previsible laisserait un tiers rejoindre une partie privee.
func newCode() (string, error) {
	buf := make([]byte, codeLength)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("hub: tirage du code: %w", err)
	}
	out := make([]byte, codeLength)
	for i, b := range buf {
		out[i] = codeAlphabet[int(b)%len(codeAlphabet)]
	}
	return string(out), nil
}
