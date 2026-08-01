package traccar_test

import (
	"context"
	"testing"

	"github.com/ostoul/ostoul-api/internal/devices"
	"github.com/ostoul/ostoul-api/internal/traccar"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

type stubMapper struct {
	byOstoul map[string]devices.Mapping
}

func (m stubMapper) OstoulID(_ context.Context, traccarDeviceID string) (devices.Mapping, error) {
	return devices.Mapping{}, apperr.NotFound("device mapping")
}
func (m stubMapper) TraccarID(_ context.Context, ostoulDeviceID string) (devices.Mapping, error) {
	if v, ok := m.byOstoul[ostoulDeviceID]; ok {
		return v, nil
	}
	return devices.Mapping{}, apperr.NotFound("device mapping")
}
func (m stubMapper) Upsert(context.Context, devices.Mapping) error { return nil }

type captureClient struct {
	lastType string
	calls    int
}

func (c *captureClient) SendCommand(_ context.Context, _ string, commandType string, _ map[string]any) (string, error) {
	c.calls++
	c.lastType = commandType
	return "cmd-1", nil
}

func TestDeviceCommands_NoopUnavailable(t *testing.T) {
	port := &traccar.DeviceCommands{
		Mapper: stubMapper{},
		Client: traccar.NoopCommandClient{},
	}
	_, err := port.Send(context.Background(), "dev_1", "deviceReboot", nil)
	if err == nil {
		t.Fatal("expected unavailable error")
	}
	ae, ok := err.(*apperr.Error)
	if !ok || ae.Code != apperr.CodeUnavailable {
		t.Fatalf("want unavailable, got %v", err)
	}
}

func TestDeviceCommands_SendsViaClient(t *testing.T) {
	client := &captureClient{}
	port := &traccar.DeviceCommands{
		Mapper: stubMapper{byOstoul: map[string]devices.Mapping{
			"dev_1": {OstoulDeviceID: "dev_1", TraccarDeviceID: "42", TenantID: "org"},
		}},
		Client: client,
	}
	id, err := port.Send(context.Background(), "dev_1", "deviceReboot", nil)
	if err != nil {
		t.Fatal(err)
	}
	if id != "cmd-1" {
		t.Fatalf("want command id cmd-1, got %q", id)
	}
	if client.calls != 1 || client.lastType != "deviceReboot" {
		t.Fatalf("unexpected send: %+v", client)
	}
}
