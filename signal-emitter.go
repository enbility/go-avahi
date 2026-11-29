package avahi

import (
	"sync"

	dbus "github.com/godbus/dbus/v5"
)

// channelCloser coordinates an emitter's sends and Free.
type channelCloser struct {
	done   chan struct{}
	once   sync.Once
	mutex  sync.Mutex
	closed bool
}

func newChannelCloser() channelCloser {
	return channelCloser{done: make(chan struct{})}
}

func (c *channelCloser) free(closeChannels func(), object dbus.BusObject, method string) {
	c.once.Do(func() {
		// Cancel an in-flight send before waiting to close its channels.
		close(c.done)
		c.mutex.Lock()
		c.closed = true
		closeChannels()
		c.mutex.Unlock()

		object.Call(method, 0)
	})
}

func sendSignal[T any](c *channelCloser, ch chan<- T, value T) {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	if c.closed {
		return
	}

	select {
	case ch <- value:
	case <-c.done:
	}
}

func (c *Server) signalEmitterFree(e SignalEmitter) {
	o := e.GetObjectPath()

	c.mutex.Lock()
	defer c.mutex.Unlock()

	_, ok := c.signalEmitters[o]
	if ok {
		delete(c.signalEmitters, o)
	}

	e.Free()
}
