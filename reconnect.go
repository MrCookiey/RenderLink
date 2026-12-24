package main

import (
	"context"
	"net"
	"regexp"
	"sync/atomic"
	"time"
)

var looking atomic.Bool
var simpleName = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9-]{0,62}$")

func reconnect(p Pair) {
	if !simpleName.MatchString(p.Name) || !looking.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer looking.Store(false)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		ips, _ := net.DefaultResolver.LookupIP(ctx, "ip4", p.Name)
		for _, ip := range ips {
			if adoptAddress(p, ip.String(), status) {
				return
			}
		}
	}()
}
func adoptAddress(old Pair, ip string, probe func(Pair) (string, bool)) bool {
	next := old
	next.IP = ip
	if !valid(next) || next == old {
		return false
	}
	// The same pinned key, token and CUDA checks apply to every new address.
	if _, ok := probe(next); !ok {
		return false
	}
	mu.Lock()
	defer mu.Unlock()
	if peer != old || save(next) != nil {
		return false
	}
	peer = next
	disconnect()
	note = "Reconnected to " + ip
	return true
}
