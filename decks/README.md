# Decks

A deck is plain JSON. The server knows no cards of its own: it loads them
from a file at startup, so changing the game means changing the file, not
recompiling the server.

`sample.json` is a small invented deck, here so the server runs out of the
box and so the tests have something to shuffle. It is not the deck of any
published game.

## Format

```json
{
  "name": "Sample deck",
  "cards": [
    { "id": "fern", "name": "Fern Gatherer", "qty": 4, "strength": 0, "cost_ami": 1 }
  ]
}
```

| Field | Meaning |
|---|---|
| `id` | unique per deck; copies become `fern#1`, `fern#2`, … |
| `name` | shown to players |
| `qty` | how many copies; absent means one |
| `strength` | used to hunt or fight |
| `cost_food` | food tokens to buy |
| `cost_ami` | friend tokens to buy |

Duplicate `id` values are rejected at load time. Two definitions sharing an
id would make instance ids ambiguous, and the "is this card really in your
hand" check would silently stop working.

## Using your own deck

```bash
./bin/server -deck /path/to/your-deck.json
```

Keep decks derived from published games out of version control.
