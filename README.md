# dinoCardGame

An authoritative multiplayer server for a two-player card game. The client
renders; the server decides.

It was written for a LÖVE 2D card game of mine, but it knows nothing about
that game: cards are loaded from a JSON file at startup, and the repository
ships only a small invented sample deck.

![two players, one server](demo/demo.gif)

*Left: alice. Right: bob. Neither client holds a rule, and neither is ever
sent the other's hand — `main : 5 cartes, contenu inconnu` is a fact about
what crossed the wire, not about what the display chooses to show.*

```
   LÖVE 2D client (Lua)                 server (Go)
   ────────────────────                 ───────────
   rendering, input, animation  ←──→    authoritative game state
   no game rules at all                 rules, deck, turn order
                                        one goroutine per match
```

## Motivation

I wrote the single-player version of my card game in Lua, and the rules lived
inside the client because there was nobody else to disagree with them. The
moment a second player is on another machine, that stops working: whoever
holds the rules holds the truth, and a client you shipped to a stranger is not
a place to keep the truth.

So the server owns the game. The client sends **intentions** — "I want to play
this card" — and receives state. It never computes an outcome, and it is never
told anything it should not know: a player's hand is sent only to that player,
and the deck is sent to nobody.

That constraint is what made this a Go project rather than more Lua. A match is
a long-lived, stateful conversation between two sockets, and the obvious way to
model it is one goroutine per match that owns its state outright, with channels
as the only way in. No mutex guards the game rules, because nothing else can
reach them.

## Quick Start

Requires Go 1.25 or later.

```bash
git clone https://github.com/najibyla/dinoCardGame.git
cd dinoCardGame
make build
```

Three terminals — one server, two players:

```bash
./bin/server                              # listens on :7777
./bin/client -name alice                  # creates a room, prints its code
./bin/client -name bob -room XXXX         # joins it
```

Prefer `./bin/server` over `go run`: `go run` compiles to a temporary binary
and launches it as a child, so killing the parent leaves the child holding the
port.

## Usage

### Running the server

```bash
./bin/server -addr :7777                  # listen address
./bin/server -deck decks/sample.json      # which deck to load
./bin/server -hand 5                      # cards dealt to each player
./bin/server -debug                       # verbose logs
```

The deck is read once at startup, so an unreadable file stops the server
immediately instead of failing at the first match. Each room gets its own
shuffled copy.

### The terminal client

```bash
./bin/client -name alice                  # create a room
./bin/client -name bob -room CH3R         # join one
```

```
  Salon CH3R   VOTRE TOUR
  ──────────────────────────────────────────────────────────
  alice        connecte   main : 5 cartes, contenu inconnu
  plateau : Pack Leader
  ──────────────────────────────────────────────────────────
  bob (vous)
  plateau : —

   [1] River Forager      force 1   nourriture 2
   [2] Stone Carver       force 2   ami 3
   [3] Fire Keeper        force 2   nourriture 3

  jouer <n>   passer   ping   quitter
```

Commands: `jouer <n>`, `passer`, `ping`, `quitter`.

The client is deliberately thin — it renders exactly what the server sends and
nothing else. That is what makes `main : 5 cartes, contenu inconnu` visible:
the opponent's hand is not hidden by the display, it never arrives.

The server shuts down cleanly on `Ctrl+C` or `SIGTERM`: the listener closes and
matches in progress are allowed to finish.

### The protocol

TCP, one JSON object per line. LÖVE already bundles **luasocket**, which reads
and writes lines, so the client needs no extra dependency.

**Client → server**

| Type | Payload | Meaning |
|---|---|---|
| `join` | `{"name":"alice","room":"X7K2"}` | join a room; omit `room` to create one |
| `play_card` | `{"card_id":"raptor_01","zone":"attack"}` | play a card from hand |
| `end_turn` | — | pass the turn |
| `ping` | — | keep-alive |

**Server → client**

| Type | Payload | Meaning |
|---|---|---|
| `joined` | `{"room":"X7K2","player_id":"...","seat":0}` | you are in, here is your seat |
| `state` | the full view *for you* | sent after every change |
| `error` | `{"reason":"not_your_turn"}` | your last action was refused |
| `pong` | — | reply to `ping` |

`joined` always arrives before the first `state`, because both are sent from
the match's own goroutine.

### What the server refuses

Every rejection is an answer to "what would a modified client try?"

| Reason | Trigger |
|---|---|
| `join_required` | first message was not a `join` |
| `room_not_found` | unknown room code |
| `room_full` | a third player tried to sit down |
| `not_your_turn` | acting during the opponent's turn |
| `card_not_in_hand` | playing a card the server never dealt you |
| `unsupported_message` | a server-only type such as `state`, or an unknown type |
| `malformed_payload` | the payload does not parse |
| `server_busy` | the match's command queue is saturated |

Room codes come from `crypto/rand`, not `math/rand`: a predictable code would
let a stranger walk into a private match. The alphabet omits `I`, `O`, `0` and
`1`, because codes get read aloud.

## Project layout

| Path | Role |
|---|---|
| `cmd/server/` | entry point, flags, signal handling |
| `cmd/client/` | terminal client, also used to exercise the server |
| `decks/` | deck files; `sample.json` is a small invented one |
| `internal/protocol/` | message types and two-stage JSON decoding |
| `internal/transport/` | line-delimited JSON over TCP, and the listener |
| `internal/hub/` | room registry and code generation |
| `internal/game/` | game state, and the one goroutine that owns it |

`internal/game` never imports `internal/transport`. The match talks to an
interface with two methods, which is why it can be tested without opening a
single socket.

## Contributing

### Clone the repo

```bash
git clone https://github.com/najibyla/dinoCardGame.git
cd dinoCardGame
```

### Run the test suite

```bash
make test     # go test ./... -race
```

The race detector is not optional here. A game server is mostly concurrency,
and a data race that shows up once in a thousand matches is the worst kind of
bug to ship.

### Check formatting and vet

```bash
make lint     # gofmt -l . && go vet ./...
make check    # both, which is what CI runs
```

### Submit a pull request

Fork the repository and open a pull request against `main`. Anything that
changes the protocol needs three things in the same change: the table in this
README, a test in `internal/transport`, and a matching change on the client.

## Decks

The server knows no cards of its own. Cards are **data**, loaded from a JSON
file at startup — see [`decks/README.md`](decks/README.md). Changing the game
means changing the file, not recompiling, and decks derived from published
games stay out of version control.

## Status

Milestone 3 of 5: rooms, seating, turn order, authoritative card play, deck
loading, shuffling and dealing are in place, and a terminal client plays
against the server. Still to come: card powers, reconnection after a dropped
socket, and deployment.

## License

MIT
