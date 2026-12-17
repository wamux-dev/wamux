package instance_service

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	whatsmeow "github.com/polymorfa/hypermeow"
	"github.com/wamux-dev/wamux/pkg/config"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	instance_repository "github.com/wamux-dev/wamux/pkg/instance/repository"
	"github.com/wamux-dev/wamux/pkg/killswitch"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	proxy_pool_service "github.com/wamux-dev/wamux/pkg/proxypool/service"
	"github.com/wamux-dev/wamux/pkg/safemap"
	whatsmeow_service "github.com/wamux-dev/wamux/pkg/whatsmeow/service"
)

type proxyPoolInstanceRepo struct {
	instance_repository.InstanceRepository
	created  []*instance_model.Instance
	deleted  []string
	byID     map[string]*instance_model.Instance
	updates  int
	connect  map[string]interface{}
	updateID string
}

func (r *proxyPoolInstanceRepo) GetInstanceByName(string) (*instance_model.Instance, error) {
	return nil, errors.New("not found")
}

func (r *proxyPoolInstanceRepo) Create(inst instance_model.Instance) (*instance_model.Instance, error) {
	if inst.Id == "" {
		inst.Id = "generated-id"
	}
	copyInst := inst
	r.created = append(r.created, &copyInst)
	if r.byID == nil {
		r.byID = map[string]*instance_model.Instance{}
	}
	r.byID[copyInst.Id] = &copyInst
	return &copyInst, nil
}

func (r *proxyPoolInstanceRepo) Delete(id string) error {
	r.deleted = append(r.deleted, id)
	return nil
}

func (r *proxyPoolInstanceRepo) GetInstanceByID(id string) (*instance_model.Instance, error) {
	if inst, ok := r.byID[id]; ok {
		return inst, nil
	}
	return nil, errors.New("not found")
}

func (r *proxyPoolInstanceRepo) Update(inst *instance_model.Instance) error {
	r.updates++
	r.updateID = inst.Id
	if r.byID == nil {
		r.byID = map[string]*instance_model.Instance{}
	}
	r.byID[inst.Id] = inst
	return nil
}

func (r *proxyPoolInstanceRepo) UpdateConnectSettings(_ string, updates map[string]interface{}) error {
	r.connect = updates
	return nil
}

type fakeProxyPool struct {
	ensureCalls  int
	ensureInst   *instance_model.Instance
	ensureResult *proxy_pool_service.AssignmentResult
	ensureErr    error

	releaseCalls  int
	releaseIDs    []string
	releaseResult bool
	releaseErr    error
}

func (f *fakeProxyPool) EnsureAssigned(_ context.Context, inst *instance_model.Instance) (*proxy_pool_service.AssignmentResult, error) {
	f.ensureCalls++
	f.ensureInst = inst
	if f.ensureErr != nil {
		return nil, f.ensureErr
	}
	return f.ensureResult, nil
}

func (f *fakeProxyPool) ReleaseAssignment(_ context.Context, id string) (bool, error) {
	f.releaseCalls++
	f.releaseIDs = append(f.releaseIDs, id)
	return f.releaseResult, f.releaseErr
}

func newProxyPoolService(t *testing.T, pool ProxyPoolManager) (instances, *proxyPoolInstanceRepo, *logger_wrapper.LoggerManager) {
	t.Helper()
	cfg := &config.Config{LogDirectory: t.TempDir(), ClientName: "wamux"}
	logs := logger_wrapper.NewLoggerManager(cfg)
	t.Cleanup(func() { logs.Flush("inst") })
	repo := &proxyPoolInstanceRepo{byID: map[string]*instance_model.Instance{}}
	svc := instances{
		instanceRepository: repo,
		config:             cfg,
		loggerWrapper:      logs,
		proxyPool:          pool,
		clientPointer:      safemap.New[*whatsmeow.Client](),
		whatsmeowService:   &noReconnectWhatsm{},
	}
	t.Cleanup(func() {
		for _, id := range []string{"i1", "i2", "i3", "i4", "inst-1", "generated-id"} {
			logs.Flush(id)
		}
	})
	return svc, repo, logs
}

func TestCreateAssignsPoolProxyWhenNoExplicitProxy(t *testing.T) {
	pool := &fakeProxyPool{ensureResult: &proxy_pool_service.AssignmentResult{
		ProxyID:   "p1",
		ProxyJSON: `{"protocol":"socks5","port":"1080","host":"203.0.113.1","password_enc":"enc"}`,
		Assigned:  true,
	}}
	svc, repo, _ := newProxyPoolService(t, pool)
	created, err := svc.Create(&CreateStruct{Name: "ops", Token: "tok"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if pool.ensureCalls != 1 || pool.ensureInst != created {
		t.Fatalf("EnsureAssigned calls=%d inst=%p created=%p", pool.ensureCalls, pool.ensureInst, created)
	}
	if created.Proxy != pool.ensureResult.ProxyJSON {
		t.Fatalf("created proxy = %q, want pool proxy JSON", created.Proxy)
	}
	if len(repo.deleted) != 0 {
		t.Fatalf("created instance deleted: %v", repo.deleted)
	}
}

func TestCreateWithExplicitProxySkipsPool(t *testing.T) {
	pool := &fakeProxyPool{ensureResult: &proxy_pool_service.AssignmentResult{ProxyJSON: "pool"}}
	svc, _, _ := newProxyPoolService(t, pool)
	created, err := svc.Create(&CreateStruct{
		Name: "ops", Token: "tok",
		Proxy: &ProxyConfig{Host: "explicit.example", Port: "8080", Password: "pw"},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if pool.ensureCalls != 0 {
		t.Fatalf("EnsureAssigned called %d times for explicit proxy, want 0", pool.ensureCalls)
	}
	var cfg ProxyConfig
	if err := json.Unmarshal([]byte(created.Proxy), &cfg); err != nil || cfg.Host != "explicit.example" {
		t.Fatalf("explicit proxy = %q (%v)", created.Proxy, err)
	}
}

func TestCreateRollsBackWhenPoolIsExhausted(t *testing.T) {
	pool := &fakeProxyPool{ensureErr: proxy_pool_service.ErrPoolExhausted}
	svc, repo, _ := newProxyPoolService(t, pool)
	if _, err := svc.Create(&CreateStruct{Name: "ops", Token: "tok"}); !errors.Is(err, proxy_pool_service.ErrPoolExhausted) {
		t.Fatalf("Create err = %v, want ErrPoolExhausted", err)
	}
	if len(repo.created) != 1 || len(repo.deleted) != 1 || repo.deleted[0] != repo.created[0].Id {
		t.Fatalf("created=%v deleted=%v, want rollback of created instance", repo.created, repo.deleted)
	}
}

type proxyPoolWhatsm struct {
	whatsmeow_service.WhatsmeowService
	startData chan *whatsmeow_service.ClientData
}

func (p *proxyPoolWhatsm) UpdateInstanceSettings(string) error {
	return errors.New("not running")
}

func (p *proxyPoolWhatsm) StartClient(data *whatsmeow_service.ClientData) {
	select {
	case p.startData <- data:
	default:
	}
}

func (p *proxyPoolWhatsm) ClearInstanceCache(string, string) error   { return nil }
func (p *proxyPoolWhatsm) DeleteInstanceDevice(string, string) error { return nil }

func TestConnectAssignsPoolProxyBeforeStart(t *testing.T) {
	pool := &fakeProxyPool{ensureResult: &proxy_pool_service.AssignmentResult{
		ProxyID: "p1", ProxyJSON: `{"protocol":"socks5","port":"1080","host":"203.0.113.1","password_enc":"enc"}`, Assigned: true,
	}}
	svc, repo, logs := newProxyPoolService(t, pool)
	whatsm := &proxyPoolWhatsm{startData: make(chan *whatsmeow_service.ClientData, 1)}
	svc.whatsmeowService = whatsm
	svc.clientPointer = safemap.New[*whatsmeow.Client]()
	svc.killChannel = safemap.New[*killswitch.Switch]()
	repo.byID["inst-1"] = &instance_model.Instance{Id: "inst-1", Events: "MESSAGE", Integration: "WHATSAPP-BAILEYS", Proxy: "null"}
	instance := &instance_model.Instance{Id: "inst-1", Events: "MESSAGE", Integration: "WHATSAPP-BAILEYS", Proxy: "null"}

	got, _, _, err := svc.Connect(&ConnectStruct{}, instance)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if pool.ensureCalls != 1 {
		t.Fatalf("EnsureAssigned calls = %d, want 1", pool.ensureCalls)
	}
	if got.Proxy != pool.ensureResult.ProxyJSON {
		t.Fatalf("proxy = %q, want pool proxy", got.Proxy)
	}
	select {
	case data := <-whatsm.startData:
		if !data.IsProxy || data.Instance.Proxy != pool.ensureResult.ProxyJSON {
			t.Fatalf("StartClient data = %+v", data)
		}
	case <-time.After(time.Second):
		t.Fatal("StartClient was not called")
	}
	_ = logs
}

func TestConnectFailsWhenPoolBlocked(t *testing.T) {
	pool := &fakeProxyPool{ensureErr: proxy_pool_service.ErrPoolExhausted}
	svc, _, _ := newProxyPoolService(t, pool)
	instance := &instance_model.Instance{Id: "inst-1", Events: "MESSAGE", Integration: "WHATSAPP-BAILEYS", Proxy: "null"}
	if _, _, _, err := svc.Connect(&ConnectStruct{}, instance); !errors.Is(err, proxy_pool_service.ErrPoolExhausted) {
		t.Fatalf("Connect err = %v, want ErrPoolExhausted", err)
	}
	if pool.ensureCalls != 1 {
		t.Fatalf("EnsureAssigned calls = %d", pool.ensureCalls)
	}
}

func TestSetProxyReleasesPoolSlotAndDoesNotCarryPoolPassword(t *testing.T) {
	pooledProxy := `{"protocol":"socks5","port":"1080","host":"203.0.113.1","username":"pooluser","password_enc":"pool-cipher"}`
	pool := &fakeProxyPool{releaseResult: true}
	svc, repo, logs := newProxyPoolService(t, pool)
	inst := &instance_model.Instance{Id: "i1", Proxy: pooledProxy}
	repo.byID["i1"] = inst
	reconnect := &noReconnectWhatsm{done: make(chan struct{})}
	svc.whatsmeowService = reconnect
	if err := svc.SetProxy("i1", &ProxyConfig{Host: "explicit.example", Port: "8080", Username: "u"}); err != nil {
		t.Fatalf("SetProxy: %v", err)
	}
	if pool.releaseCalls != 1 || pool.releaseIDs[0] != "i1" {
		t.Fatalf("release calls = %d ids=%v", pool.releaseCalls, pool.releaseIDs)
	}
	var got ProxyConfig
	if err := json.Unmarshal([]byte(inst.Proxy), &got); err != nil {
		t.Fatal(err)
	}
	if got.Host != "explicit.example" || got.Password != "" {
		t.Fatalf("explicit proxy carried pool password: %+v", got)
	}
	<-reconnect.done
	_ = logs
}

func TestSetProxyReleaseFailureKeepsConfig(t *testing.T) {
	pool := &fakeProxyPool{releaseErr: errors.New("db down")}
	svc, repo, _ := newProxyPoolService(t, pool)
	inst := &instance_model.Instance{Id: "i2", Proxy: `{"host":"old","port":"8080"}`}
	repo.byID["i2"] = inst
	if err := svc.SetProxy("i2", &ProxyConfig{Host: "new", Port: "8080"}); err == nil {
		t.Fatal("SetProxy succeeded although pool release failed")
	}
	if inst.Proxy != `{"host":"old","port":"8080"}` {
		t.Fatalf("proxy changed despite release failure: %s", inst.Proxy)
	}
}

func TestRemoveProxyAndDeleteReleasePoolSlot(t *testing.T) {
	pool := &fakeProxyPool{releaseResult: true}
	svc, repo, logs := newProxyPoolService(t, pool)
	inst := &instance_model.Instance{Id: "i3", Proxy: `{"host":"pool","port":"8080"}`}
	repo.byID["i3"] = inst
	reconnect := &noReconnectWhatsm{done: make(chan struct{})}
	svc.whatsmeowService = reconnect
	if err := svc.RemoveProxy("i3"); err != nil {
		t.Fatalf("RemoveProxy: %v", err)
	}
	<-reconnect.done
	_ = logs
	if pool.releaseCalls != 1 || inst.Proxy != "" {
		t.Fatalf("RemoveProxy release=%d proxy=%q", pool.releaseCalls, inst.Proxy)
	}

	svc.releasePoolSlot("i4")
	if pool.releaseCalls != 2 || pool.releaseIDs[1] != "i4" {
		t.Fatalf("releasePoolSlot release=%d ids=%v", pool.releaseCalls, pool.releaseIDs)
	}
}

type noReconnectWhatsm struct {
	whatsmeow_service.WhatsmeowService
	done chan struct{}
	once sync.Once
}

func (n *noReconnectWhatsm) StartInstance(string) error {
	if n.done != nil {
		n.once.Do(func() { close(n.done) })
	}
	return errors.New("no session")
}

func (n *noReconnectWhatsm) ReconnectClient(string) error { return nil }
