package avahi

import (
	"reflect"
	"testing"
	"testing/synctest"

	dbus "github.com/godbus/dbus/v5"
)

// fakeBusObject stands in for the Avahi D-Bus object so that Free() can
// be exercised without a running daemon.
type fakeBusObject struct {
	dbus.BusObject
}

func (fakeBusObject) Call(string, dbus.Flags, ...any) *dbus.Call {
	return &dbus.Call{}
}

func (fakeBusObject) Path() dbus.ObjectPath {
	return "/test"
}

type emitterTestCase struct {
	name string
	// new returns a fresh emitter with its D-Bus object replaced by a fake,
	// and the channels its consumers read from.
	new func() (SignalEmitter, []any)
	// signals returns one valid signal per member the emitter forwards.
	signals func(e SignalEmitter) []*dbus.Signal
	// buffered is the capacity of the emitter's channels.
	buffered int
}

func signal(e SignalEmitter, iface, member string, body ...any) *dbus.Signal {
	return &dbus.Signal{
		Path: e.GetObjectPath(),
		Name: "org.freedesktop.Avahi." + iface + "." + member,
		Body: body,
	}
}

var emitterTestCases = []emitterTestCase{
	{
		name: "AddressResolver",
		new: func() (SignalEmitter, []any) {
			emitter, _ := AddressResolverNew(nil, "/test")
			c := emitter.(*AddressResolver)
			c.object = fakeBusObject{}
			return c, []any{c.FoundChannel()}
		},
		signals: func(e SignalEmitter) []*dbus.Signal {
			return []*dbus.Signal{
				signal(e, "AddressResolver", "Found", int32(0), int32(0), int32(0), "a", "n", uint32(0)),
			}
		},
	},
	{
		name: "DomainBrowser",
		new: func() (SignalEmitter, []any) {
			emitter, _ := DomainBrowserNew(nil, "/test")
			c := emitter.(*DomainBrowser)
			c.object = fakeBusObject{}
			return c, []any{c.AddChannel, c.RemoveChannel}
		},
		signals: func(e SignalEmitter) []*dbus.Signal {
			return []*dbus.Signal{
				signal(e, "DomainBrowser", "ItemNew", int32(0), int32(0), "d", uint32(0)),
				signal(e, "DomainBrowser", "ItemRemove", int32(0), int32(0), "d", uint32(0)),
			}
		},
	},
	{
		name: "EntryGroup",
		new: func() (SignalEmitter, []any) {
			emitter, _ := EntryGroupNew(nil, "/test")
			c := emitter.(*EntryGroup)
			c.object = fakeBusObject{}
			return c, []any{c.StateChangeChannel}
		},
		signals: func(e SignalEmitter) []*dbus.Signal {
			return []*dbus.Signal{
				signal(e, "EntryGroup", "StateChanged", int32(0), ""),
			}
		},
		buffered: 10,
	},
	{
		name: "HostNameResolver",
		new: func() (SignalEmitter, []any) {
			emitter, _ := HostNameResolverNew(nil, "/test")
			c := emitter.(*HostNameResolver)
			c.object = fakeBusObject{}
			return c, []any{c.FoundChannel()}
		},
		signals: func(e SignalEmitter) []*dbus.Signal {
			return []*dbus.Signal{
				signal(e, "HostNameResolver", "Found", int32(0), int32(0), "n", int32(0), "a", uint32(0)),
			}
		},
	},
	{
		name: "RecordBrowser",
		new: func() (SignalEmitter, []any) {
			emitter, _ := RecordBrowserNew(nil, "/test")
			c := emitter.(*RecordBrowser)
			c.object = fakeBusObject{}
			return c, []any{c.AddChannel(), c.RemoveChannel()}
		},
		signals: func(e SignalEmitter) []*dbus.Signal {
			return []*dbus.Signal{
				signal(e, "RecordBrowser", "ItemNew", int32(0), int32(0), "n", uint16(0), uint16(0), []byte{}, uint32(0)),
				signal(e, "RecordBrowser", "ItemRemove", int32(0), int32(0), "n", uint16(0), uint16(0), []byte{}, uint32(0)),
			}
		},
	},
	{
		name: "ServiceResolver",
		new: func() (SignalEmitter, []any) {
			emitter, _ := ServiceResolverNew(nil, "/test")
			c := emitter.(*ServiceResolver)
			c.object = fakeBusObject{}
			return c, []any{c.FoundChannel()}
		},
		signals: func(e SignalEmitter) []*dbus.Signal {
			return []*dbus.Signal{
				signal(e, "ServiceResolver", "Found", int32(0), int32(0), "n", "t", "d", "h",
					int32(0), "a", uint16(0), [][]byte{}, uint32(0)),
			}
		},
	},
	{
		name: "ServiceTypeBrowser",
		new: func() (SignalEmitter, []any) {
			emitter, _ := ServiceTypeBrowserNew(nil, "/test")
			c := emitter.(*ServiceTypeBrowser)
			c.object = fakeBusObject{}
			return c, []any{c.AddChannel(), c.RemoveChannel()}
		},
		signals: func(e SignalEmitter) []*dbus.Signal {
			return []*dbus.Signal{
				signal(e, "ServiceTypeBrowser", "ItemNew", int32(0), int32(0), "t", "d", uint32(0)),
				signal(e, "ServiceTypeBrowser", "ItemRemove", int32(0), int32(0), "t", "d", uint32(0)),
			}
		},
	},
}

func assertClosed(t *testing.T, ch any) {
	t.Helper()
	v := reflect.ValueOf(ch)
	for {
		value, ok := v.TryRecv()
		if !ok {
			if !value.IsValid() {
				t.Fatal("channel is still open")
			}
			return
		}
	}
}

func dispatch(t *testing.T, e SignalEmitter, s *dbus.Signal) {
	t.Helper()
	if err := e.DispatchSignal(s); err != nil {
		t.Errorf("DispatchSignal(%s): %v", s.Name, err)
	}
}

func TestSignalEmitterFreeClosesChannels(t *testing.T) {
	for _, tc := range emitterTestCases {
		t.Run(tc.name, func(t *testing.T) {
			e, channels := tc.new()
			e.Free()
			for _, ch := range channels {
				assertClosed(t, ch)
			}
			e.Free()
		})
	}
}

func TestSignalEmitterFreeWithPendingDispatch(t *testing.T) {
	for _, tc := range emitterTestCases {
		t.Run(tc.name, func(t *testing.T) {
			probe, _ := tc.new()
			for i := range tc.signals(probe) {
				synctest.Test(t, func(t *testing.T) {
					e, channels := tc.new()
					sig := tc.signals(e)[i]
					for j := 0; j < tc.buffered; j++ {
						dispatch(t, e, sig)
					}

					done := make(chan struct{})
					go func() {
						dispatch(t, e, sig)
						close(done)
					}()
					synctest.Wait()
					select {
					case <-done:
						t.Fatal("dispatch returned before a receiver was ready")
					default:
					}

					e.Free()
					<-done
					dispatch(t, e, sig)
					for _, ch := range channels {
						assertClosed(t, ch)
					}
				})
			}
		})
	}
}

func TestServerShutdownWithPendingDispatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, channels := emitterTestCases[0].new()
		s := &Server{
			signalChannel: make(chan *dbus.Signal),
			quitChannel:   make(chan struct{}),
			signalEmitters: map[dbus.ObjectPath]SignalEmitter{
				e.GetObjectPath(): e,
			},
		}
		go s.handleSignals(s.signalChannel, s.quitChannel)
		s.signalChannel <- signal(e, "AddressResolver", "Found", int32(0), int32(0), int32(0), "a", "n", uint32(0))
		synctest.Wait()

		s.Shutdown()
		s.Shutdown()
		for _, ch := range channels {
			assertClosed(t, ch)
		}
	})
}

func TestServiceBrowserDeliversQueuedEventsAndLeavesChannelsOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		events := make(chan Service)
		browser, _ := ServiceBrowserNew(events, events, nil, "/test")
		browser.(*ServiceBrowser).object = fakeBusObject{}

		dispatch(t, browser, signal(browser, "ServiceBrowser", "ItemNew", int32(0), int32(0), "added", "t", "d", uint32(0)))
		dispatch(t, browser, signal(browser, "ServiceBrowser", "ItemRemove", int32(0), int32(0), "removed", "t", "d", uint32(0)))

		for _, name := range []string{"added", "removed"} {
			if event := <-events; event.Name != name {
				t.Errorf("got event %q, want %q", event.Name, name)
			}
		}

		browser.Free()
		browser.Free()
		dispatch(t, browser, signal(browser, "ServiceBrowser", "ItemNew", int32(0), int32(0), "late", "t", "d", uint32(0)))
		synctest.Wait()

		select {
		case event, ok := <-events:
			if !ok {
				t.Fatal("Free closed a caller-owned channel")
			}
			t.Fatalf("received event after Free: %v", event)
		default:
		}
	})
}
