package wormhole

import "errors"

// ErrHelperWait means TCP to the helper worked, but ok never arrived.
// The other Bula did not join, this reach already has its one peer, or
// the volunteer helper is stalled.
var ErrHelperWait = errors.New("the Magic Wormhole helper did not pair another Bula. This reach is one other Bula only. The other computer may be on this Wi-Fi, blocked from the volunteer helper (transit.magic-wormhole.io:4001), or already connected")

// ErrOnePeer means the helper dropped this side because the token already
// has its two sides, or the spare connection was discarded.
var ErrOnePeer = errors.New("this Wormhole reach is one other Bula only")
