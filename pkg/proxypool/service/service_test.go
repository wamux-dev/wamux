package proxy_pool_service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/wamux-dev/wamux/pkg/config"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	instance_repository "github.com/wamux-dev/wamux/pkg/instance/repository"
	proxy_pool_model "github.com/wamux-dev/wamux/pkg/proxypool/model"
	proxy_pool_repository "github.com/wamux-dev/wamux/pkg/proxypool/repository"
	"github.com/wamux-dev/wamux/pkg/webhooksign"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type fakeInstanceRepo struct {
	instance_repository.InstanceRepository
	instances map[string]*instance_model.Instance
	updates   map[string]int
}

func newFakeInstanceRepo(instances ...*instance_model.Instance) *fakeInstanceRepo {
	r := &fakeInstanceRepo{instances: map[string]*instance_model.Instance{}, updates: map[string]int{}}
	for _, inst := range instances {
		r.instances[inst.Id] = inst
	}
	return r
}

func (r *fakeInstanceRepo) GetInstanceByID(id string) (*instance_model.Instance, error) {
	if inst, ok := r.instances[id]; ok {
		return inst, nil
	}
	return nil, errors.New("not found")
}

func (r *fakeInstanceRepo) UpdateProxy(id, proxy string) error {
	r.updates[id]++
	if inst, ok := r.instances[id]; ok {
		inst.Proxy = proxy
		return nil
	}
	r.instances[id] = &instance_model.Instance{Id: id, Proxy: proxy}
	return nil
}

func newTestService(t *testing.T, fallback string, instances ...*instance_model.Instance) (*Service, proxy_pool_repository.ProxyPoolRepository, *fakeInstanceRepo, []byte) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/pool.db"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&proxy_pool_model.ProxyPoolEntry{}, &proxy_pool_model.ProxyPoolAssignment{}); err != nil {
		t.Fatal(err)
	}
	key, err := webhooksign.DeriveEncryptionKey("proxy-pool-test-secret")
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{DataEncryptionKey: key, ProxyPoolFallback: fallback, GlobalApiKey: "admin"}
	repo := proxy_pool_repository.NewProxyPoolRepository(db)
	instRepo := newFakeInstanceRepo(instances...)
	svc := NewService(repo, instRepo, cfg)
	svc.encryptTest = webhooksign.Encrypt
	return svc, repo, instRepo, key
}

func createEntry(t *testing.T, svc *Service, url string, max int) EntryView {
	t.Helper()
	view, err := svc.Create(context.Background(), &CreateInput{Label: "p", ProxyURL: url, MaxDevices: max})
	if err != nil {
		t.Fatalf("Create(%s): %v", url, err)
	}
	return *view
}

func TestCreateMasksPasswordAndEncryptsAtRest(t *testing.T) {
	svc, repo, _, key := newTestService(t, "block")
	view := createEntry(t, svc, "socks5://proxyuser:super-secret@203.0.113.10:1080", 2)
	if view.ProxyURL != "socks5://proxyuser:xxxxx@203.0.113.10:1080" {
		t.Fatalf("masked proxy_url = %q", view.ProxyURL)
	}
	if strings.Contains(view.ProxyURL, "super-secret") {
		t.Fatal("response leaks the proxy password")
	}
	if !view.HasPassword || view.MaxDevices != 2 || !view.Enabled || view.AssignedCount != 0 {
		t.Fatalf("view = %+v", view)
	}

	entries, err := repo.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	stored := entries[0].PasswordEnc
	if stored == "" || stored == "super-secret" {
		t.Fatalf("stored password %q must be encrypted", stored)
	}
	plain, err := webhooksign.Decrypt(key, stored)
	if err != nil || plain != "super-secret" {
		t.Fatalf("stored password decrypts to %q (%v)", plain, err)
	}
}

func TestCreateValidationAndDefaults(t *testing.T) {
	svc, _, _, _ := newTestService(t, "block")
	for _, in := range []*CreateInput{
		{ProxyURL: "ftp://host:21"},
		{ProxyURL: "http://host"},
		{Host: "host", Port: "notaport"},
		{Host: "host", Port: "8080", MaxDevices: -1},
	} {
		if _, err := svc.Create(context.Background(), in); !errors.Is(err, ErrInvalidProxy) {
			t.Errorf("Create(%+v) err = %v, want ErrInvalidProxy", in, err)
		}
	}
	view, err := svc.Create(context.Background(), &CreateInput{Host: "203.0.113.20", Port: "8080", Username: "u", Password: "p"})
	if err != nil {
		t.Fatalf("create with fields: %v", err)
	}
	if view.MaxDevices != 1 || view.ProxyURL != "http://u:xxxxx@203.0.113.20:8080" {
		t.Fatalf("view = %+v", view)
	}
}

func TestStickyLeastLoadedAssignmentAndFallback(t *testing.T) {
	ctx := context.Background()
	svc, _, instRepo, key := newTestService(t, "block")
	first := createEntry(t, svc, "socks5://u1:pass1@203.0.113.1:1080", 1)
	second := createEntry(t, svc, "socks5://u2:pass2@203.0.113.2:1080", 2)

	inst1 := &instance_model.Instance{Id: "inst-1", Proxy: "null"}
	res1, err := svc.EnsureAssigned(ctx, inst1)
	if err != nil {
		t.Fatalf("assign inst1: %v", err)
	}
	if !res1.Assigned || res1.ProxyID != first.ID {
		t.Fatalf("inst1 assignment = %+v, want oldest entry %s", res1, first.ID)
	}
	if strings.Contains(res1.ProxyJSON, "pass1") {
		t.Fatalf("assigned instance proxy JSON must not contain plaintext password: %s", res1.ProxyJSON)
	}
	var proxyJSON struct {
		Host        string `json:"host"`
		PasswordEnc string `json:"password_enc"`
	}
	if err := json.Unmarshal([]byte(res1.ProxyJSON), &proxyJSON); err != nil {
		t.Fatal(err)
	}
	if proxyJSON.Host != "203.0.113.1" {
		t.Fatalf("host = %q", proxyJSON.Host)
	}
	plain, err := webhooksign.Decrypt(key, proxyJSON.PasswordEnc)
	if err != nil || plain != "pass1" {
		t.Fatalf("instance proxy password decrypts to %q (%v)", plain, err)
	}

	// Sticky: same instance gets the pointer it already holds without a new slot.
	updatesBefore := instRepo.updates["inst-1"]
	res1b, err := svc.EnsureAssigned(ctx, inst1)
	if err != nil {
		t.Fatalf("reassign inst1: %v", err)
	}
	if res1b.ProxyID != first.ID || instRepo.updates["inst-1"] != updatesBefore {
		t.Fatalf("sticky reassign changed proxy or rewrote row: %+v updates=%d", res1b, instRepo.updates["inst-1"])
	}

	// First is full, so the next instance goes to the second (least loaded).
	inst2 := &instance_model.Instance{Id: "inst-2", Proxy: "null"}
	res2, err := svc.EnsureAssigned(ctx, inst2)
	if err != nil || res2.ProxyID != second.ID {
		t.Fatalf("inst2 = %+v err=%v, want %s", res2, err, second.ID)
	}
	inst3 := &instance_model.Instance{Id: "inst-3", Proxy: "null"}
	res3, err := svc.EnsureAssigned(ctx, inst3)
	if err != nil || res3.ProxyID != second.ID {
		t.Fatalf("inst3 = %+v err=%v, want %s", res3, err, second.ID)
	}

	// Everything full: block returns ErrPoolExhausted and saves nothing.
	inst4 := &instance_model.Instance{Id: "inst-4", Proxy: "null"}
	if _, err := svc.EnsureAssigned(ctx, inst4); !errors.Is(err, ErrPoolExhausted) {
		t.Fatalf("full pool err = %v, want ErrPoolExhausted", err)
	}
	if inst4.Proxy != "null" {
		t.Fatalf("blocked instance proxy changed to %q", inst4.Proxy)
	}
	views, err := svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int64{}
	for _, v := range views {
		counts[v.ID] = v.AssignedCount
	}
	if counts[first.ID] != 1 || counts[second.ID] != 2 {
		t.Fatalf("counts = %+v", counts)
	}

	// Raising first's capacity lets the blocked instance get a slot.
	max2 := 2
	if _, err := svc.Update(ctx, first.ID, &UpdateInput{MaxDevices: &max2}); err != nil {
		t.Fatalf("update capacity: %v", err)
	}
	res4, err := svc.EnsureAssigned(ctx, inst4)
	if err != nil || res4.ProxyID != first.ID {
		t.Fatalf("inst4 = %+v err=%v, want %s", res4, err, first.ID)
	}
}

func TestFallbackDirectAndEmptyPool(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _ := newTestService(t, "direct")
	if res, err := svc.EnsureAssigned(ctx, &instance_model.Instance{Id: "empty", Proxy: "null"}); err != nil || res != nil {
		t.Fatalf("empty pool = %+v, %v; want no assignment", res, err)
	}
	disabled := false
	entryView, err := svc.Create(ctx, &CreateInput{Host: "203.0.113.9", Port: "8080", Enabled: &disabled})
	if err != nil {
		t.Fatal(err)
	}
	if res, err := svc.EnsureAssigned(ctx, &instance_model.Instance{Id: "only-disabled", Proxy: "null"}); err != nil || res != nil {
		t.Fatalf("disabled-only pool = %+v, %v; want no assignment", res, err)
	}

	// Enable with capacity 1, fill it, then verify direct fallback and retry later.
	enabled := true
	one := 1
	if _, err := svc.Update(ctx, entryView.ID, &UpdateInput{Enabled: &enabled, MaxDevices: &one}); err != nil {
		t.Fatal(err)
	}
	inst1 := &instance_model.Instance{Id: "i1", Proxy: "null"}
	if res, err := svc.EnsureAssigned(ctx, inst1); err != nil || res == nil || !res.Assigned {
		t.Fatalf("i1 assign = %+v, %v", res, err)
	}
	inst2 := &instance_model.Instance{Id: "i2", Proxy: "null"}
	if res, err := svc.EnsureAssigned(ctx, inst2); err != nil || res != nil {
		t.Fatalf("fallback direct = %+v, %v; want nil,nil", res, err)
	}
	if inst2.Proxy != "null" {
		t.Fatalf("direct fallback saved proxy %q", inst2.Proxy)
	}
	two := 2
	if _, err := svc.Update(ctx, entryView.ID, &UpdateInput{MaxDevices: &two}); err != nil {
		t.Fatal(err)
	}
	if res, err := svc.EnsureAssigned(ctx, inst2); err != nil || res == nil || !res.Assigned {
		t.Fatalf("i2 after capacity = %+v, %v", res, err)
	}
}

func TestExplicitProxyUntouchedAndRelease(t *testing.T) {
	ctx := context.Background()
	explicit := `{"protocol":"http","host":"explicit.example","port":"8080","username":"u","password":"pw"}`
	inst := &instance_model.Instance{Id: "explicit", Proxy: explicit}
	svc, _, instRepo, _ := newTestService(t, "block", inst)
	createEntry(t, svc, "socks5://u:p@203.0.113.1:1080", 2)

	if res, err := svc.EnsureAssigned(ctx, inst); err != nil || res != nil {
		t.Fatalf("explicit instance = %+v, %v; want untouched", res, err)
	}
	if inst.Proxy != explicit || instRepo.updates["explicit"] != 0 {
		t.Fatalf("explicit proxy changed: %q updates=%d", inst.Proxy, instRepo.updates["explicit"])
	}
	views, _ := svc.List(ctx)
	if len(views) != 1 || views[0].AssignedCount != 0 {
		t.Fatalf("explicit instance consumed a pool slot: %+v", views)
	}

	pooled := &instance_model.Instance{Id: "pooled", Proxy: "null"}
	instRepo.instances["pooled"] = pooled
	if res, err := svc.EnsureAssigned(ctx, pooled); err != nil || res == nil {
		t.Fatalf("assign pooled: %+v %v", res, err)
	}
	if err := svc.Release(ctx, "pooled"); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if pooled.Proxy != "" || instRepo.updates["pooled"] < 2 {
		t.Fatalf("release did not clear proxy: %q updates=%d", pooled.Proxy, instRepo.updates["pooled"])
	}
	if err := svc.Release(ctx, "pooled"); !errors.Is(err, ErrAssignmentNotFound) {
		t.Fatalf("second Release err = %v, want ErrAssignmentNotFound", err)
	}
}

func TestUpdatePropagatesAddressToAssignedInstances(t *testing.T) {
	ctx := context.Background()
	svc, _, instRepo, key := newTestService(t, "block")
	view := createEntry(t, svc, "socks5://u:old@203.0.113.1:1080", 1)
	inst := &instance_model.Instance{Id: "i", Proxy: "null"}
	instRepo.instances["i"] = inst
	if _, err := svc.EnsureAssigned(ctx, inst); err != nil {
		t.Fatal(err)
	}
	newURL := "socks5://u2:new-secret@203.0.113.99:2080"
	updated, err := svc.Update(ctx, view.ID, &UpdateInput{ProxyURL: &newURL})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.ProxyURL != "socks5://u2:xxxxx@203.0.113.99:2080" {
		t.Fatalf("updated proxy_url = %q", updated.ProxyURL)
	}
	var got struct {
		Host        string `json:"host"`
		Port        string `json:"port"`
		Username    string `json:"username"`
		PasswordEnc string `json:"password_enc"`
		Password    string `json:"password"`
	}
	if err := json.Unmarshal([]byte(inst.Proxy), &got); err != nil {
		t.Fatal(err)
	}
	if got.Host != "203.0.113.99" || got.Port != "2080" || got.Username != "u2" {
		t.Fatalf("assigned instance proxy = %+v", got)
	}
	if got.Password != "" || strings.Contains(inst.Proxy, "new-secret") {
		t.Fatalf("assigned instance proxy leaks plaintext password: %s", inst.Proxy)
	}
	plain, err := webhooksign.Decrypt(key, got.PasswordEnc)
	if err != nil || plain != "new-secret" {
		t.Fatalf("new password decrypts to %q (%v)", plain, err)
	}
	if instRepo.updates["i"] < 2 {
		t.Fatalf("assigned instance was not updated: %d", instRepo.updates["i"])
	}
}

func TestUpdateCapacityBelowAssignedAndDeleteInUse(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _ := newTestService(t, "block")
	view := createEntry(t, svc, "socks5://u:p@203.0.113.1:1080", 2)
	for _, id := range []string{"a", "b"} {
		if _, err := svc.EnsureAssigned(ctx, &instance_model.Instance{Id: id, Proxy: "null"}); err != nil {
			t.Fatal(err)
		}
	}
	one := 1
	if _, err := svc.Update(ctx, view.ID, &UpdateInput{MaxDevices: &one}); !errors.Is(err, ErrCapacityBelowAssigned) {
		t.Fatalf("lower capacity err = %v, want ErrCapacityBelowAssigned", err)
	}
	if err := svc.Delete(ctx, view.ID); !errors.Is(err, ErrEntryInUse) {
		t.Fatalf("delete in use err = %v, want ErrEntryInUse", err)
	}
	if err := svc.Release(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, view.ID); !errors.Is(err, ErrEntryInUse) {
		t.Fatalf("delete with one left err = %v, want ErrEntryInUse", err)
	}
	if err := svc.Release(ctx, "b"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, view.ID); err != nil {
		t.Fatalf("delete free entry: %v", err)
	}
	if err := svc.Delete(ctx, view.ID); !errors.Is(err, ErrEntryNotFound) {
		t.Fatalf("delete missing err = %v, want ErrEntryNotFound", err)
	}
	if _, err := svc.Update(ctx, view.ID, &UpdateInput{Label: ptr("x")}); !errors.Is(err, ErrEntryNotFound) {
		t.Fatalf("update missing err = %v, want ErrEntryNotFound", err)
	}
}

func ptr[T any](v T) *T { return &v }

func TestGlobalProxyEnvSkipsPoolAssignment(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _ := newTestService(t, "block")
	createEntry(t, svc, "socks5://u:p@203.0.113.1:1080", 2)
	svc.config.ProxyHost = "global-proxy.example"
	svc.config.ProxyPort = "8080"
	inst := &instance_model.Instance{Id: "global", Proxy: "null"}
	res, err := svc.EnsureAssigned(ctx, inst)
	if err != nil || res != nil {
		t.Fatalf("global env EnsureAssigned = %+v, %v; want nil,nil", res, err)
	}
	if inst.Proxy != "null" {
		t.Fatalf("global env instance proxy changed to %q", inst.Proxy)
	}
	views, _ := svc.List(ctx)
	if len(views) != 1 || views[0].AssignedCount != 0 {
		t.Fatalf("pool slot consumed despite global proxy: %+v", views)
	}
}
