# Automatic dead-stone detection

When both players pass, GonzaGo decides which stones are dead and goes
straight to the result: players never mark stones by hand. This document
explains how the decision is made, why, and how well it works.

## Summary

| | |
|---|---|
| Method | One forward pass of KataGo's **b6c96** network (ownership head), run in the client |
| Fallback | Benson pass-alive + enclosure heuristic (`scoring.DeadStones`) |
| Where it runs | Browser (WebAssembly) and desktop, never on the server |
| Model | `web/models/b6c96-ownership.bin`, 2.0 MB, downloaded when the first game starts |
| Cost | Once per game. WebAssembly: 0.17 s (9×9), 0.38 s (13×13), 0.88 s (19×19). Native: 0.04 / 0.09 / 0.20 s. Measured on a desktop CPU, one thread |
| Rules | Japanese (territory) scoring, unchanged |

## Results

Benchmark: 2,396 KGS games between 4-dan and stronger players (July 2018 to
April 2019, from the [u-go.net archive](https://u-go.net/gamerecords/)) that
ended by counting. KGS stores the dead stones the players agreed on as
territory markup (`TB`/`TW`) in the last node. For 2,324 of the games (97%), that
agreed dead-stone set reproduces the recorded result exactly under the game's
rules. Those 2,324 games are the test set.

For each method: the share of games where the dead stones match the agreed
ones exactly, where the final score is exact, and where the winner is right.

**All games (2,324)**

| Method | Exact dead stones | Exact score | Correct winner |
|---|---|---|---|
| Benson only | 13.2% | 14.3% | 74.8% |
| Benson + enclosure heuristic (previous) | 62.2% | 64.5% | 87.1% |
| **b6c96 network** | **87.7%** | **87.8%** | **98.7%** |

**Japanese-rules games (345)**, the rules GonzaGo uses:

| Method | Exact dead stones | Exact score | Correct winner |
|---|---|---|---|
| Benson only | 0.9% | 2.0% | 50.4% |
| Benson + enclosure heuristic (previous) | 75.4% | 78.0% | 87.2% |
| **b6c96 network** | **96.8%** | **96.8%** | **99.4%** |

Human-vs-human games alone (2,093, no bots) give the same picture: 86.9%
exact score and 98.6% correct winner for the network, against 65.0% and 87.3%
for the previous method.

Japanese-rules games score higher because players finish them more
carefully. Under Chinese rules on KGS, games often end with unsettled
borders that no dead-stone method can fix.

A chain is dead when the mean ownership logit over its stones, from its own
point of view, is below a threshold. Thresholds 0, 0.5, 1 and 2 were
measured: 0 (the net's own verdict) was best for exact score, and higher
thresholds miss more dead stones than they save.

Reproduce with:

```bash
go run ./cmd/scorebench -model web/models/b6c96-ownership.bin <dir with KGS .sgf files>
```

## Why a network, and why this one

The previous method (Benson's pass-alive algorithm plus a heuristic that
counts eye space by influence) is deterministic and has no dependencies, but
it only understands simple shapes. It got the score right in roughly two games
out of three on real endgame positions.

A small network trained on self-play learns life and death from millions
of games, and KataGo's ownership head predicts exactly what we need: who
ends up owning each point. The candidates:

- **KataGo b6c96** (6 blocks, 96 channels, about 1M parameters). It is the
  smallest KataGo network and already far better than any heuristic here.
  It belongs to the `g170` run, which is released under **CC0**
  ([license](https://katagotraining.org/network_license/)), so it can be
  shipped with the app.
- Larger KataGo nets (b10c128 and up) are 4× or more the compute and size.
  This benchmark doesn't need them.
- GNU Go: poor accuracy, and a native binary that can't run in the browser.
- KataGo with search: needs a GPU, and a search isn't deterministic across
  machines.

## Running it in the client

The server (Render free tier) only serves the model file. All inference
happens on the players' devices:

- **Pure Go, no ONNX/TF.js.** The network is implemented in
  `internal/katago` (a few hundred lines) and compiled into the same
  WASM and desktop binaries as the rest of the game. WebGL/WebGPU runtimes
  don't give the same bits on every GPU, and we need both players to compute
  exactly the same result.
- **Small model.** Only the trunk and the ownership head are kept (no policy
  head, no value MLP). Conv weights are stored as float16: 2.0 MB instead of
  the original 4.9 MB text model. Against the official KataGo binary, the
  float16 model is as close as the full float32 one (mean difference 0.002
  per point for both).
- **Lazy loading.** The model is downloaded in the background when the first
  game of the session starts, never at page load, and it is kept in memory.
- **One pass.** One evaluation, identity symmetry, no search, at the moment
  both players pass.

### Both players get the same result

Each client runs the network on its own, so the output has to be bit-identical
across platforms:

- Float32 arithmetic in a fixed order, and every product is rounded explicitly
  (`s += float32(w * a)`). Go is allowed to fuse `a*b+c` into one FMA
  instruction, and it does on arm64 (Apple Silicon desktops), which changes
  the last bits. The explicit conversion forbids that.
- No `exp`/`tanh`: chains are judged on the logit, before `tanh`, and Go's
  assembly versions of those functions differ between architectures.
- `TestDeterministic` pins a hash of the network's raw output bits. It passes
  on amd64, 386 and WebAssembly under Node (CI runs the WASM case), and the
  arm64 build was checked to contain no FMA instructions.

A client that failed to download the model must not silently use a
different method from its opponent. So every pass message carries the
scorer the sender has loaded (`p2p.GameMessage.Scorer`). At the end, the
network is used only if both final passes name the same model. Otherwise
both clients use the heuristic. Both clients see the same two pass messages,
so they always make the same choice.

### Fidelity to KataGo

The input features follow KataGo's V7 encoding for Japanese rules with the
move history hidden (what KataGo itself does when a pass would end the game):
stones, liberties, ladder status (a port of KataGo's ladder search), komi
and rules. On simple positions the output matches the official KataGo
binary to 10⁻⁶. On the 300 real endgame positions checked against KataGo
1.16.4 the mean difference is 0.003 per point. A few points differ more,
traced to small differences in how some atari and ladder positions are
encoded. This doesn't affect the benchmark above, which was measured with
this implementation.

## Rules: why not Chinese scoring

Area (Chinese) scoring has one real advantage here: if a player disagrees with
the automatic verdict, they can play it out before passing at no cost,
whereas under territory scoring each move inside your own territory costs a
point. It was not adopted, because the benchmark shows the problem was
detection, not the rules. With the network, Japanese-rules games come out
exact 96.8% of the time. Switching would change komi, scores stored in the
database and the score card for little gain. The network does not depend on
the scoring rule: it only decides which stones are dead.

## Known limitations

- About 3% of Japanese-rules games and about 12% of all KGS games don't get the
  exact score, mostly because borders were left unfinished or a group is
  borderline (seki, unsettled corners). The winner is still right in
  98.7% of all games.
- The benchmark only has 19×19 games (the KGS archive has no 9×9/13×13 records).
  KataGo nets are trained on every size from 7×7 to 19×19.
- Desktop clients download the model from the server too, so an offline local
  game uses the heuristic.
