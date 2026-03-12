package memory_test

import (
	"testing"

	"github.com/didi/corerpc/registry"
	"github.com/didi/corerpc/registry/memory"
)

func TestRegisterAndSelect(t *testing.T) {
	reg := memory.New()
	info := registry.ServiceInfo{Name: "TestSvc", Address: "127.0.0.1:9000"}
	if err := reg.Register(info); err != nil {
		t.Fatalf("Register: %v", err)
	}

	got, err := reg.Select("TestSvc")
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if got.Address != info.Address {
		t.Errorf("Address: got %q, want %q", got.Address, info.Address)
	}
}

func TestSelectNotFound(t *testing.T) {
	reg := memory.New()
	_, err := reg.Select("missing")
	if err != registry.ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestDeregister(t *testing.T) {
	reg := memory.New()
	_ = reg.Register(registry.ServiceInfo{Name: "Svc", Address: ":1234"})
	if err := reg.Deregister("Svc"); err != nil {
		t.Fatalf("Deregister: %v", err)
	}
	_, err := reg.Select("Svc")
	if err != registry.ErrNotFound {
		t.Errorf("expected ErrNotFound after deregister, got %v", err)
	}
}

func TestSelectMultipleInstances(t *testing.T) {
	reg := memory.New()
	for i := 0; i < 5; i++ {
		_ = reg.Register(registry.ServiceInfo{Name: "Multi", Address: "addr"})
	}
	// Should not panic or error with multiple instances.
	for i := 0; i < 20; i++ {
		_, err := reg.Select("Multi")
		if err != nil {
			t.Fatalf("Select iteration %d: %v", i, err)
		}
	}
}

func TestConcurrentRegisterSelect(t *testing.T) {
	reg := memory.New()
	done := make(chan struct{})

	go func() {
		for i := 0; i < 100; i++ {
			reg.Register(registry.ServiceInfo{Name: "Concurrent", Address: ":1"})
		}
		close(done)
	}()

	for i := 0; i < 100; i++ {
		reg.Select("Concurrent") // may return ErrNotFound, that's fine
	}
	<-done
}
