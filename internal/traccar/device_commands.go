package traccar

import (
	"context"
	"fmt"

	"github.com/ostoul/ostoul-api/internal/devices"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// DeviceCommands adapts Traccar clients + Mapper to devices.CommandPort.
type DeviceCommands struct {
	Mapper  devices.Mapper
	Client  CommandClient
	Devices DeviceClient
}

func (c *DeviceCommands) Send(ctx context.Context, ostoulDeviceID, commandType string, attrs map[string]any) (string, error) {
	if c == nil || c.Client == nil {
		return "", apperr.Unavailable("traccar api token not configured")
	}
	if _, ok := c.Client.(NoopCommandClient); ok {
		return "", apperr.Unavailable("traccar api token not configured")
	}
	m, err := c.Mapper.TraccarID(ctx, ostoulDeviceID)
	if err != nil {
		return "", err
	}
	id, err := c.Client.SendCommand(ctx, m.TraccarDeviceID, commandType, attrs)
	if err != nil {
		return "", fmt.Errorf("traccar command %s: %w", commandType, err)
	}
	return id, nil
}

func (c *DeviceCommands) EnsureDevice(ctx context.Context, uniqueID, name string) (string, error) {
	if c == nil || c.Devices == nil {
		return "", apperr.Unavailable("traccar api token not configured")
	}
	id, err := c.Devices.EnsureDevice(ctx, uniqueID, name)
	if err != nil {
		return "", apperr.Unavailable(err.Error())
	}
	return id, nil
}
