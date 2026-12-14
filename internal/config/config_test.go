package config

import (
	"os"
	"testing"
)

// Every orOS USB stick has the host name "oros"; the session names the
// device instead (DEV-ID), and a saved name still wins.
func TestDeviceFromTheEnvironment(t *testing.T) {
	t.Setenv("OROS_DRIVE_CONFIG", t.TempDir())
	t.Setenv(DeviceEnv, "")
	h, _ := os.Hostname()
	if want := CleanName(h); want != "" && DefaultDevice() != want {
		t.Fatalf("without %s: %q, want %q", DeviceEnv, DefaultDevice(), want)
	}
	t.Setenv(DeviceEnv, " orOS USB 3f2a/ ")
	if got := DefaultDevice(); got != "orOS USB 3f2a" {
		t.Fatalf("got %q", got)
	}
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if s.Device != "orOS USB 3f2a" {
		t.Fatalf("new settings: %q", s.Device)
	}
	s.Device = "Studio"
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if s, _ = Load(); s.Device != "Studio" {
		t.Fatalf("saved name lost: %q", s.Device)
	}
}
