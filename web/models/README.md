# Models

`b6c96-ownership.bin` is KataGo's network `b6c96-s175395328-d26788732`
(g170 run, published at https://katagotraining.org/networks/ as
`kata1-b6c96-s175395328-d26788732`), reduced to the trunk and ownership head
with float16 weights by `go run ./cmd/nnconvert`.

The g170 networks are released under CC0 (public domain):
https://katagotraining.org/network_license/

The file name is also the scorer ID both P2P clients compare at the end of a
game (`internal/ui/netmodel.go`): a different model needs a different name.
