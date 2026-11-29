package avahi

import (
	"fmt"

	dbus "github.com/godbus/dbus/v5"
)

// An AddressResolver resolves Address to IP addresses
type AddressResolver struct {
	object       dbus.BusObject
	foundChannel chan Address
	closer       channelCloser
}

// AddressResolverNew creates a new AddressResolver
func AddressResolverNew(conn *dbus.Conn, path dbus.ObjectPath) (AddressResolverInterface, error) {
	c := new(AddressResolver)

	c.object = conn.Object("org.freedesktop.Avahi", path)
	c.foundChannel = make(chan Address)
	c.closer = newChannelCloser()

	return c, nil
}

var _ AddressResolverInterface = (*AddressResolver)(nil)

func (c *AddressResolver) FoundChannel() chan Address {
	return c.foundChannel
}

func (c *AddressResolver) interfaceForMember(method string) string {
	return fmt.Sprintf("%s.%s", "org.freedesktop.Avahi.AddressResolver", method)
}

func (c *AddressResolver) Free() {
	c.closer.free(func() {
		close(c.foundChannel)
	}, c.object, c.interfaceForMember("Free"))
}

func (c *AddressResolver) GetObjectPath() dbus.ObjectPath {
	return c.object.Path()
}

func (c *AddressResolver) DispatchSignal(signal *dbus.Signal) error {
	if signal.Name == c.interfaceForMember("Found") {
		var address Address
		err := dbus.Store(signal.Body, &address.Interface, &address.Protocol,
			&address.Aprotocol, &address.Address, &address.Name,
			&address.Flags)
		if err != nil {
			return err
		}

		sendSignal(&c.closer, c.foundChannel, address)
	}

	return nil
}
