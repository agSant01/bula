package tunnel

import "errors"

// ErrBusy means the provider is limiting new tunnels, so trying again at once
// does not help.
var ErrBusy = errors.New("the tunnel provider is limiting new tunnels")
