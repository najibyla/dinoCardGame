// Package transport lit et ecrit des enveloppes JSON sur une connexion TCP,
// a raison d'un message par ligne. Il ne connait rien aux regles du jeu :
// son seul role est de transformer un flux d'octets en messages, et
// inversement.
package transport

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/najibyla/dinoCardGame/internal/protocol"
)

// maxLineBytes borne la taille d'un message. Sans cette limite, un client
// malveillant peut envoyer une ligne infinie et epuiser la memoire du
// serveur avant meme d'avoir rejoint une partie.
const maxLineBytes = 64 * 1024

// Conn enveloppe une connexion TCP. Les ecritures sont protegees par un
// mutex : la boucle de partie et le minuteur de ping peuvent ecrire depuis
// deux goroutines differentes, et deux ecritures entrelacees produiraient
// une ligne JSON invalide.
type Conn struct {
	raw    net.Conn
	reader *bufio.Reader
	mu     sync.Mutex
	closed bool
}

// New enveloppe une connexion TCP acceptee par le serveur.
func New(raw net.Conn) *Conn {
	return &Conn{
		raw:    raw,
		reader: bufio.NewReaderSize(raw, maxLineBytes),
	}
}

// Read bloque jusqu'au prochain message complet. Elle renvoie io.EOF quand
// le pair a ferme proprement, ce que l'appelant doit distinguer d'une
// erreur reelle.
func (c *Conn) Read() (protocol.Envelope, error) {
	line, err := c.reader.ReadBytes('\n')
	if err != nil {
		if err == io.EOF && len(line) == 0 {
			return protocol.Envelope{}, io.EOF
		}
		if err != io.EOF {
			return protocol.Envelope{}, fmt.Errorf("transport: lecture: %w", err)
		}
		// EOF avec des octets en attente : la derniere ligne n'avait pas de
		// saut de ligne final, on la traite quand meme.
	}
	if len(line) > maxLineBytes {
		return protocol.Envelope{}, fmt.Errorf("transport: message trop long (%d octets)", len(line))
	}

	var env protocol.Envelope
	if err := json.Unmarshal(trimNewline(line), &env); err != nil {
		return protocol.Envelope{}, fmt.Errorf("transport: JSON invalide: %w", err)
	}
	return env, nil
}

// Write serialise une enveloppe et l'envoie suivie d'un saut de ligne.
func (c *Conn) Write(env protocol.Envelope) error {
	payload, err := json.Marshal(env)
	if err != nil {
		return fmt.Errorf("transport: encodage: %w", err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return fmt.Errorf("transport: connexion deja fermee")
	}

	// Un pair qui ne lit plus bloquerait l'ecriture indefiniment et
	// retiendrait la goroutine de la partie. Le delai la libere.
	_ = c.raw.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.raw.Write(append(payload, '\n')); err != nil {
		return fmt.Errorf("transport: ecriture: %w", err)
	}
	return nil
}

// WriteMessage est le raccourci habituel : encoder puis envoyer.
func (c *Conn) WriteMessage(t protocol.Type, payload any) error {
	env, err := protocol.Encode(t, payload)
	if err != nil {
		return err
	}
	return c.Write(env)
}

// Close ferme la connexion. Appeler Close deux fois est sans effet, ce qui
// simplifie les chemins d'erreur de l'appelant.
func (c *Conn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	return c.raw.Close()
}

// RemoteAddr sert uniquement aux journaux.
func (c *Conn) RemoteAddr() string {
	if c.raw == nil {
		return "?"
	}
	return c.raw.RemoteAddr().String()
}

// trimNewline retire le saut de ligne final et un eventuel retour chariot,
// pour accepter les clients qui envoient des fins de ligne Windows.
func trimNewline(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r') {
		b = b[:len(b)-1]
	}
	return b
}
