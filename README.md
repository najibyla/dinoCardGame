# dinoCardGame

An authoritative multiplayer server for **the card game**, a dinosaur card
battler written in Lua with LÖVE 2D. The client renders; the server decides.

<!-- DEMO: replace with a GIF of two clients playing a turn against each other -->

```
   LÖVE 2D client (Lua)                 server (Go)
   ────────────────────                 ───────────
   rendering, input, animation  ←──→    authoritative game state
   no game rules at all                 rules, deck, turn order
                                        one goroutine per match
```

## Motivation

I wrote the single-player version of the card game in Lua, and the rules lived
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
go run ./cmd/server -addr :7777
```

Then connect two clients. Any TCP tool works — the protocol is one JSON object
per line:

```bash
# terminal 1 — creates a room and prints its code
printf '{"type":"join","payload":{"name":"alice"}}\n' | nc localhost 7777

# terminal 2 — joins with that code
printf '{"type":"join","payload":{"name":"bob","room":"X7K2"}}\n' | nc localhost 7777
```

## Usage

### Running the server

```bash
go run ./cmd/server -addr :7777      # listen address
go run ./cmd/server -debug           # verbose logs
make run                             # the same, shorter
```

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

## Status

Milestone 2 of 5: rooms, seating, turn order and authoritative card play are in
place. Still to come: porting the card powers from the Lua client, reconnection
after a dropped socket, and deployment.

## License

MIT
