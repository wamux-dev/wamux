package server_handler

import (
	"bufio"
	"context"
	"net/http"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wamux-dev/wamux/pkg/config"
	docmodels "github.com/wamux-dev/wamux/pkg/docmodels"
	message_repository "github.com/wamux-dev/wamux/pkg/message/repository"
	"github.com/wamux-dev/wamux/pkg/procstats"
	"github.com/wamux-dev/wamux/pkg/safego"
	whatsmeow_service "github.com/wamux-dev/wamux/pkg/whatsmeow/service"
)

// Keep docmodels referenced so the import is not dropped: swag reads the Go
// source (not pre-processed) and needs the alias to be in scope.
var _ = docmodels.Envelope{}

type ServerHandler interface {
	ServerOk(ctx *gin.Context)
	Root(ctx *gin.Context)
	Stats(ctx *gin.Context)
	InstanceOverview(ctx *gin.Context)
	InstanceOverviews(ctx *gin.Context)
	MetricsHandler(ctx *gin.Context)
	HealthHandler(ctx *gin.Context)
	ReadyHandler(ctx *gin.Context)
	SetReadinessCheck(fn func(context.Context) error)
	SetDiskThresholds(minBytes int64, minPercent float64)
	Audit(ctx *gin.Context)
	SetBuildInfo(commit, buildDate string)
	SetConfigSnapshot(items []config.PublicValue)
}

// OverviewProvider is the slice of the whatsmeow service the dashboard needs to
// show each instance's own profile picture and contact count, and to turn the
// aggregated message sources into display names.
type OverviewProvider interface {
	GetInstanceOverview(instanceId string) (*whatsmeow_service.InstanceOverview, error)
	ResolveChats(users []string) map[string]whatsmeow_service.ChatIdentity
	WhatsAppWebVersion() string
}

type serverHandler struct {
	messageRepo  message_repository.MessageRepository
	overview     OverviewProvider
	version      string
	startTime    time.Time
	dataDir      string
	mediaBackend string
	dirUsage     dirUsage
	// clientName is reported on GET / and configError holds a boot/config
	// problem (e.g. a missing GLOBAL_API_KEY) to surface there.
	clientName  string
	configError string
	// observability renders /metrics and backs /server/health. Nil when the
	// server handler was built without the wiring (tests).
	observability *Observability
	// Feature flags surfaced to the manager so it can explain why some views are
	// empty (history readback, local media previews, inbound download).
	historyEnabled bool
	mediaLocal     bool
	webhookFiles   bool
	maxUploadBytes int64
	// Build provenance and allowlisted non-sensitive settings for the About page.
	buildCommit    string
	buildDate      string
	configSnapshot []config.PublicValue
	// Readiness checks: optional dependency ping and disk thresholds.
	readyCheck         func(context.Context) error
	minFreeDiskBytes   int64
	minFreeDiskPercent float64
}

// SetBuildInfo records the VCS commit/date stamped at build time for display on
// the manager's About page.
func (s *serverHandler) SetBuildInfo(commit, buildDate string) {
	s.buildCommit = commit
	s.buildDate = buildDate
}

// SetConfigSnapshot records the allowlisted public settings to return from
// /server/stats. Callers pass only config.PublicValues(), never raw env data.
func (s *serverHandler) SetConfigSnapshot(items []config.PublicValue) {
	s.configSnapshot = items
}

// ServerOk implements ServerHandler.
// @Summary Server health
// @Description Returns ok when the server is up (public, no apikey)
// @Tags Server
// @Produce json
// @Success 200 {object} docmodels.ServerOK "status"
// @Router /server/ok [get]
func (s *serverHandler) ServerOk(ctx *gin.Context) {
	ctx.JSON(200, gin.H{
		"status": "ok",
	})
}

// Root answers GET / with a small "is this thing on?" summary: status, version,
// client name, manager/docs URLs and the WhatsApp Web version, plus a startup
// error when a required config value is missing. Mirrors the Evolution API
// health banner so a browser (or uptime check) can tell the service is running.
// @Summary Service info
// @Description Welcome payload: status, version, manager/documentation links and WhatsApp Web version
// @Tags Server
// @Produce json
// @Success 200 {object} docmodels.RootInfo "service info"
// @Router / [get]
func (s *serverHandler) Root(ctx *gin.Context) {
	info := gin.H{
		"status":             200,
		"message":            "Welcome to WaMux, it is working!",
		"version":            s.version,
		"clientName":         s.clientName,
		"manager":            "/manager",
		"documentation":      "/swagger/index.html",
		"whatsappWebVersion": "",
	}
	if s.overview != nil {
		if v := s.overview.WhatsAppWebVersion(); v != "" {
			info["whatsappWebVersion"] = v
		}
	}
	// Surface a boot/config problem without failing the whole response, so the
	// route still acts as a liveness check while explaining what went wrong.
	if s.configError != "" {
		info["error"] = s.configError
	}
	if s.buildCommit != "" {
		info["build"] = gin.H{
			"commit":     s.buildCommit,
			"commitDate": s.buildDate,
		}
	}
	ctx.JSON(200, info)
}

// Stats returns system metrics (Go runtime + Linux host) and message stats.
// Used by the manager's dashboard. Auth: AuthAdmin.
// @Summary System and message metrics
// @Description Runtime/host metrics (version, RAM, load, goroutines, uptime) and message aggregates
// @Tags Server
// @Produce json
// @Success 200 {object} docmodels.ServerStats "system and messages"
// @Router /server/stats [get]
func (s *serverHandler) Stats(ctx *gin.Context) {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	const mb = 1024.0 * 1024.0
	system := gin.H{
		"version":       s.version,
		"clientName":    s.clientName,
		"goroutines":    runtime.NumGoroutine(),
		"numCpu":        runtime.NumCPU(),
		"goVersion":     runtime.Version(),
		"uptimeSeconds": int64(time.Since(s.startTime).Seconds()),
		"memAllocMB":    float64(mem.Alloc) / mb,
		"memSysMB":      float64(mem.Sys) / mb,
		"heapInuseMB":   float64(mem.HeapInuse) / mb,
		"numGC":         mem.NumGC,
	}

	// Per-process usage: the numbers that stay meaningful on a shared machine.
	// RSS/peak come from /proc/self and the container's own cgroup, NOT the host.
	system["process"] = processStats()

	// Host context: the whole machine (may include other workloads), reported
	// FLAT as system.loadAvg*/hostMem* because that is the documented shape
	// (pkg/docmodels.SystemStats) and what the manager reads. These were briefly nested under
	// system.host, which silently broke the dashboard's "RAM do host" and
	// "Carga (1m)" cards on every platform ("host indisponível" /
	// "load indisponível"); keep them flat.
	if l1, l5, l15, ok := readLoadAvg(); ok {
		system["loadAvg1"] = l1
		system["loadAvg5"] = l5
		system["loadAvg15"] = l15
	}
	if totalKB, availKB, ok := readHostMem(); ok {
		system["hostMemTotalMB"] = totalKB / 1024.0
		system["hostMemAvailableMB"] = availKB / 1024.0
		if totalKB > 0 {
			system["hostMemUsedPct"] = (1 - availKB/totalKB) * 100
		}
	}

	messages := gin.H{"total": 0}
	if s.messageRepo != nil {
		if st, err := s.messageRepo.GetStats(); err == nil && st != nil {
			messages = gin.H{
				"total":      st.Total,
				"byStatus":   st.ByStatus,
				"byDay":      st.ByDay,
				"topSources": s.resolveTopSources(st.TopSources),
			}
		}
	}

	build := gin.H{
		"commit":     s.buildCommit,
		"commitDate": s.buildDate,
	}
	if build["commit"] == "" {
		build["commit"] = "unknown"
	}
	if build["commitDate"] == "" {
		build["commitDate"] = "unknown"
	}
	configItems := s.configSnapshot
	if configItems == nil {
		configItems = []config.PublicValue{}
	}
	ctx.JSON(200, gin.H{
		"system":   system,
		"messages": messages,
		"storage":  s.storageStats(),
		"build":    build,
		"config":   configItems,
	})
}

// processStats reports THIS service's own memory/CPU, so the dashboard is useful
// on a machine that runs other things too. All fields are best-effort.
func processStats() gin.H {
	const mb = 1024.0 * 1024.0
	s := procstats.Read()

	out := gin.H{
		"rssMB":          float64(s.RSSBytes) / mb,
		"peakRssMB":      float64(s.PeakRSSBytes) / mb,
		"vmSizeMB":       float64(s.VMSizeBytes) / mb,
		"heapAllocMB":    float64(s.HeapAllocBytes) / mb,
		"heapInuseMB":    float64(s.HeapInuseBytes) / mb,
		"sysMB":          float64(s.SysBytes) / mb,
		"goroutines":     s.NumGoroutines,
		"numGC":          s.NumGC,
		"gcPauseTotalMs": float64(s.GCPauseTotalNs) / 1e6,
		"cpuSeconds":     s.CPUSeconds,
	}
	if s.Containerized {
		out["cgroupMemoryMB"] = float64(s.CgroupMemoryBytes) / mb
		if s.CgroupMemoryLimit > 0 {
			out["cgroupMemoryLimitMB"] = float64(s.CgroupMemoryLimit) / mb
			out["cgroupMemoryUsedPct"] = float64(s.CgroupMemoryBytes) / float64(s.CgroupMemoryLimit) * 100
		}
		if s.CgroupCPUQuota > 0 {
			out["cgroupCpuCores"] = float64(s.CgroupCPUQuota) / 1000.0
		}
	}
	return out
}

// storageStats reports disk, data-directory and database usage for the
// dashboard's storage panel. Every field is best-effort and omitted when it
// cannot be read, so the endpoint keeps working on platforms or setups where a
// metric is unavailable.
func (s *serverHandler) storageStats() gin.H {
	const mb = 1024.0 * 1024.0
	storage := gin.H{}

	diskPath := s.dataDir
	if diskPath == "" {
		diskPath = "."
	}
	if total, used, avail, ok := diskUsage(diskPath); ok && total > 0 {
		storage["diskPath"] = diskPath
		storage["diskTotalMB"] = float64(total) / mb
		storage["diskUsedMB"] = float64(used) / mb
		storage["diskAvailableMB"] = float64(avail) / mb
		storage["diskUsedPct"] = float64(used) / float64(total) * 100
	}

	if s.dataDir != "" {
		if bytes, files := s.dirUsage.get(s.dataDir); bytes > 0 || files > 0 {
			storage["dataDir"] = s.dataDir
			storage["dataUsedMB"] = float64(bytes) / mb
			storage["dataFiles"] = files
		}
	}

	if s.messageRepo != nil {
		if total, table, err := s.messageRepo.DatabaseSizeBytes(); err == nil {
			storage["dbTotalMB"] = float64(total) / mb
			storage["dbMessagesMB"] = float64(table) / mb
		}
	}

	storage["mediaEnabled"] = s.mediaBackend != ""
	if s.mediaBackend != "" {
		storage["mediaBackend"] = s.mediaBackend
	}

	// Feature flags for the manager: when local media is off there is nothing to
	// preview from disk, and when history is off there is nothing to read back.
	storage["historyEnabled"] = s.historyEnabled
	storage["mediaLocal"] = s.mediaLocal
	storage["webhookFiles"] = s.webhookFiles
	storage["maxUploadBytes"] = s.maxUploadBytes
	return storage
}

// sourceEntry is a top source annotated with a resolved display name.
type sourceEntry struct {
	Key   string `json:"key"`
	Name  string `json:"name,omitempty"`
	Phone string `json:"phone,omitempty"`
	Count int64  `json:"count"`
}

// topSourcesLimit is how many conversations the dashboard shows once LID/phone
// duplicates have been merged.
const topSourcesLimit = 8

// resolveTopSources annotates the aggregated sources with a display name and
// merges rows that are the same conversation. A contact persisted once under a
// LID and once under its phone number must not show up twice: both resolve to the
// same phone, which becomes the canonical key. Names come from the whatsmeow
// contact/LID/group stores and are best-effort — an unresolved source keeps its
// raw key and the frontend falls back to "+<key>".
func (s *serverHandler) resolveTopSources(sources []message_repository.StatKV) []sourceEntry {
	out := make([]sourceEntry, 0, len(sources))
	if len(sources) == 0 {
		return out
	}
	users := make([]string, 0, len(sources))
	for _, kv := range sources {
		users = append(users, kv.Key)
	}
	var identities map[string]whatsmeow_service.ChatIdentity
	if s.overview != nil {
		identities = s.overview.ResolveChats(users)
	}

	index := make(map[string]int, len(sources))
	for _, kv := range sources {
		id := identities[kv.Key]
		canonical := kv.Key
		if id.Phone != "" {
			canonical = id.Phone
		}
		if pos, ok := index[canonical]; ok {
			out[pos].Count += kv.Count
			if out[pos].Name == "" {
				out[pos].Name = id.Name
			}
			if out[pos].Phone == "" {
				out[pos].Phone = id.Phone
			}
			continue
		}
		index[canonical] = len(out)
		out = append(out, sourceEntry{Key: canonical, Name: id.Name, Phone: id.Phone, Count: kv.Count})
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	if len(out) > topSourcesLimit {
		out = out[:topSourcesLimit]
	}
	return out
}

// InstanceOverview returns the per-instance dashboard summary: the account's own
// profile picture, push name and local contact count. Auth: AuthAdmin.
// @Summary Per-instance overview
// @Description Own profile picture, push name, local contact count and persisted message count
// @Tags Instance
// @Produce json
// @Param instanceId path string true "Instance Id"
// @Success 200 {object} docmodels.Envelope{data=docmodels.InstanceOverview} "overview"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 500 {object} docmodels.ErrorResponse "Internal server error"
// @Router /instance/overview/{instanceId} [get]
func (s *serverHandler) InstanceOverview(ctx *gin.Context) {
	instanceId := ctx.Param("instanceId")
	if instanceId == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "instanceId is required"})
		return
	}
	if s.overview == nil {
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "instance overview unavailable"})
		return
	}
	overview, err := s.overview.GetInstanceOverview(instanceId)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	// The message/chat counts come from the local messages table, not whatsmeow.
	if s.messageRepo != nil {
		if total, merr := s.messageRepo.CountByInstance(instanceId); merr == nil {
			overview.MessagesCount = total
		}
		if chats, cerr := s.messageRepo.CountChatsByInstance(instanceId); cerr == nil {
			overview.ChatsCount = chats
		}
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": overview})
}

// maxBatchOverviews caps the ids accepted by the batch endpoint.
const maxBatchOverviews = 100

// InstanceOverviews returns the same summaries as InstanceOverview for several
// instances in one request. The manager polls one record per connected card;
// doing that with N parallel HTTP requests queues behind the browser's
// per-origin connection limit and multiplies auth/DB overhead. This handler
// resolves a bounded batch concurrently and answers with an id -> overview map.
// Per-instance failures are omitted (best effort), matching a failed retry: 0
// query on the single endpoint.
// @Summary Per-instance overviews (batch)
// @Description Map of instance id -> per-instance overview. Unknown ids or failed lookups are omitted.
// @Tags Instance
// @Produce json
// @Param ids query string true "Comma-separated instance ids"
// @Success 200 {object} docmodels.Envelope{data=object} "overviews"
// @Failure 400 {object} docmodels.ErrorResponse "Error on validation"
// @Failure 503 {object} docmodels.ErrorResponse "Instance overview unavailable"
// @Router /instance/overviews [get]
func (s *serverHandler) InstanceOverviews(ctx *gin.Context) {
	if s.overview == nil {
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "instance overview unavailable"})
		return
	}
	seen := make(map[string]struct{})
	ids := make([]string, 0)
	for _, raw := range ctx.QueryArray("ids") {
		for _, part := range strings.Split(raw, ",") {
			id := strings.TrimSpace(part)
			if id == "" {
				continue
			}
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "ids is required"})
		return
	}
	if len(ids) > maxBatchOverviews {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "at most 100 instance ids per request"})
		return
	}

	type result struct {
		id       string
		overview *whatsmeow_service.InstanceOverview
	}
	results := make(chan result, len(ids))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		safego.Go("instance-overviews", func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			overview, err := s.overview.GetInstanceOverview(id)
			if err != nil || overview == nil {
				return
			}
			// Copy before filling the local counts: a provider may reuse the
			// value between ids, and these goroutines run concurrently.
			out := *overview
			if s.messageRepo != nil {
				if total, merr := s.messageRepo.CountByInstance(id); merr == nil {
					out.MessagesCount = total
				}
				if chats, cerr := s.messageRepo.CountChatsByInstance(id); cerr == nil {
					out.ChatsCount = chats
				}
			}
			results <- result{id: id, overview: &out}
		})
	}
	wg.Wait()
	close(results)

	data := make(map[string]*whatsmeow_service.InstanceOverview, len(ids))
	for res := range results {
		data[res.id] = res.overview
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "success", "data": data})
}

// readLoadAvg reads /proc/loadavg (Linux). Returns the 1/5/15 min averages.
func readLoadAvg() (float64, float64, float64, bool) {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0, 0, 0, false
	}
	f := strings.Fields(string(b))
	if len(f) < 3 {
		return 0, 0, 0, false
	}
	l1, _ := strconv.ParseFloat(f[0], 64)
	l5, _ := strconv.ParseFloat(f[1], 64)
	l15, _ := strconv.ParseFloat(f[2], 64)
	return l1, l5, l15, true
}

// readHostMem reads /proc/meminfo (Linux). Returns MemTotal and MemAvailable in kB.
func readHostMem() (float64, float64, bool) {
	fp, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0, false
	}
	defer fp.Close()

	var total, avail float64
	sc := bufio.NewScanner(fp)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "MemTotal:") {
			total = parseMeminfoKB(line)
		} else if strings.HasPrefix(line, "MemAvailable:") {
			avail = parseMeminfoKB(line)
		}
	}
	if total == 0 {
		return 0, 0, false
	}
	return total, avail, true
}

func parseMeminfoKB(line string) float64 {
	f := strings.Fields(line)
	if len(f) < 2 {
		return 0
	}
	v, _ := strconv.ParseFloat(f[1], 64)
	return v
}

func NewServerHandler(messageRepo message_repository.MessageRepository, version string, overview OverviewProvider, dataDir string, mediaBackend string, historyEnabled bool, mediaLocal bool, webhookFiles bool, clientName string, configError string, observability *Observability, maxUploadBytes int64) ServerHandler {
	return &serverHandler{
		messageRepo:    messageRepo,
		overview:       overview,
		version:        version,
		startTime:      time.Now(),
		dataDir:        dataDir,
		mediaBackend:   mediaBackend,
		dirUsage:       dirUsage{interval: time.Minute},
		historyEnabled: historyEnabled,
		mediaLocal:     mediaLocal,
		webhookFiles:   webhookFiles,
		maxUploadBytes: maxUploadBytes,
		clientName:     clientName,
		configError:    configError,
		observability:  observability,
	}
}
