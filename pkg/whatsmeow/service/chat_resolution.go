package whatsmeow_service

import (
	"context"
	"strings"
	"time"

	"github.com/patrickmn/go-cache"
	"github.com/polymorfa/hypermeow"
	waBinary "github.com/polymorfa/hypermeow/binary"
	"github.com/polymorfa/hypermeow/types"
	"golang.org/x/sync/singleflight"
)

// Group subjects live only on WhatsApp's servers. Fetching one IQ per group
// serialised the conversation list on WhatsApp: /chat/chats with a few dozen
// groups blocked for seconds, and /chat/contacts regularly hit the old 6s
// deadline. Resolve group names in bulk (one subject-only participating IQ for
// every group the account is in, falling back to GetJoinedGroups or per-group
// lookups), coalesce concurrent lookups, and cap how long any request waits. A
// slow lookup keeps running in the background and fills the caches for the
// next refresh, so the request path never serialises on WhatsApp.
const (
	chatGroupFetchWorkers = 24
	chatGroupFetchTimeout = 4 * time.Second
	chatJoinedGroupsTTL   = 5 * time.Minute
	chatResolutionWait    = 300 * time.Millisecond
	chatNameMissTTL       = time.Minute
)

var (
	joinedGroupsFetch singleflight.Group
	chatGroupFetch    singleflight.Group
	chatGroupSlots    = make(chan struct{}, chatGroupFetchWorkers)
)

// chatGroupClient pairs a connected client with its instance id so bulk group
// metadata can be cached per instance. The global /server/stats resolver tries
// all connected clients.
type chatGroupClient struct {
	instanceID string
	client     *whatsmeow.Client
}

// needsGroupLookup reports whether source asks for a group subject over the
// network. Special sources are checked first: a bare "0" is Status, not a
// one-digit group id.
func needsGroupLookup(source string) bool {
	user, server := splitSource(source)
	if user == "" || user == "status" || user == "0" || strings.Contains(source, "broadcast") {
		return false
	}
	return server == types.GroupServer || (server == "" && isAllDigits(user))
}

// resolveSources resolves a batch of stored sources with cache hits and local
// lookups answered inline, group subjects fetched in bulk (deduplicated through
// singleflight), and a bounded wait so a slow or busy WhatsApp link cannot hold
// the HTTP response open for seconds.
func (w *whatsmeowService) resolveSources(
	ctx context.Context,
	sources []string,
	local func(context.Context, string) ChatIdentity,
	groups []chatGroupClient,
) map[string]ChatIdentity {
	out := make(map[string]ChatIdentity, len(sources))
	if len(sources) == 0 {
		return out
	}
	groupSources := make([]string, 0)
	for _, source := range sources {
		if source == "" {
			continue
		}
		if w.chatNameCache != nil {
			if v, ok := w.chatNameCache.Get(source); ok {
				if id, ok := v.(ChatIdentity); ok {
					out[source] = id
					continue
				}
			}
		}
		if needsGroupLookup(source) {
			groupSources = append(groupSources, source)
			continue
		}
		id := local(ctx, source)
		if w.chatNameCache != nil {
			w.chatNameCache.Set(source, id, cache.DefaultExpiration)
		}
		out[source] = id
	}
	if len(groupSources) == 0 {
		return out
	}
	if len(groups) == 0 {
		for _, source := range groupSources {
			out[source] = ChatIdentity{}
		}
		return out
	}

	names := make(map[string]string)
	waiters := make(map[string]joinedGroupsWaiter)
	for _, group := range groups {
		if group.client == nil {
			continue
		}
		if w.joinedGroupsCache != nil {
			if v, ok := w.joinedGroupsCache.Get(group.instanceID); ok {
				if cached, ok := v.(map[string]string); ok {
					mergeGroupNames(names, cached)
					continue
				}
			}
		}
		key := "joined|" + group.instanceID
		waiters[key] = joinedGroupsWaiter{
			group: group,
			ch:    w.fetchJoinedGroups(group),
		}
	}

	var failed []*whatsmeow.Client
	if len(waiters) > 0 {
		settled := make(map[string]bool, len(waiters))
		timer := time.NewTimer(chatResolutionWait)
		deadline := false
	collect:
		for key, waiter := range waiters {
			select {
			case res := <-waiter.ch:
				settled[key] = true
				if res.Err != nil {
					failed = append(failed, waiter.group.client)
					continue
				}
				if cached, ok := res.Val.(map[string]string); ok {
					mergeGroupNames(names, cached)
				}
			case <-timer.C:
				deadline = true
				break collect
			}
		}
		timer.Stop()
		if deadline {
			for key, waiter := range waiters {
				if settled[key] {
					continue
				}
				select {
				case res := <-waiter.ch:
					if res.Err != nil {
						failed = append(failed, waiter.group.client)
						continue
					}
					if cached, ok := res.Val.(map[string]string); ok {
						mergeGroupNames(names, cached)
					}
				default:
				}
			}
		}
	}

	var fallback []string
	for _, source := range groupSources {
		if name := names[source]; name != "" {
			out[source] = ChatIdentity{Name: name}
			if w.chatNameCache != nil {
				w.chatNameCache.Set(source, ChatIdentity{Name: name}, cache.DefaultExpiration)
			}
			continue
		}
		if len(failed) > 0 {
			fallback = append(fallback, source)
			continue
		}
		out[source] = ChatIdentity{}
	}
	if len(fallback) == 0 {
		return out
	}

	// GetJoinedGroups failed (e.g. the server rejected the bulk IQ): fall back
	// to per-group lookups, still concurrently and bounded by the same wait.
	pending := make(map[string]<-chan singleflight.Result, len(fallback))
	for _, source := range fallback {
		source := source
		nameCache := w.chatNameCache
		clients := failed
		key := "group|" + source
		if len(groups) == 1 {
			key = "group|" + groups[0].instanceID + "|" + source
		}
		pending[source] = chatGroupFetch.DoChan(key, func() (any, error) {
			chatGroupSlots <- struct{}{}
			defer func() { <-chatGroupSlots }()

			fetchCtx, cancel := context.WithTimeout(context.Background(), chatGroupFetchTimeout)
			defer cancel()
			id := resolveGroupIdentity(fetchCtx, clients, source)
			if nameCache != nil {
				ttl := cache.DefaultExpiration
				if id.Name == "" {
					ttl = chatNameMissTTL
				}
				nameCache.Set(source, id, ttl)
			}
			return id, nil
		})
	}
	return waitForGroupIdentities(pending, out, chatResolutionWait)
}

type joinedGroupsWaiter struct {
	group chatGroupClient
	ch    <-chan singleflight.Result
}

// prefetchJoinedGroups starts the bulk group lookup as soon as an instance
// connects, without waiting for an HTTP request. Opening Messages/Contacts
// shortly afterwards then finds every group subject already in the caches and
// pays no network wait at all.
func prefetchJoinedGroups(instanceID string, client *whatsmeow.Client, nameCache, joinedCache *cache.Cache) {
	if client == nil || instanceID == "" || !client.IsConnected() {
		return
	}
	if joinedCache != nil {
		if _, ok := joinedCache.Get(instanceID); ok {
			return
		}
	}
	_ = fetchJoinedGroupNamesFor(instanceID, client, nameCache, joinedCache)
}

// fetchJoinedGroups returns the shared result channel for one instance's bulk
// group lookup. The work always runs in singleflight's goroutine, so a request
// that hits the wait budget leaves it running to warm the caches.
func (w *whatsmeowService) fetchJoinedGroups(group chatGroupClient) <-chan singleflight.Result {
	return fetchJoinedGroupNamesFor(group.instanceID, group.client, w.chatNameCache, w.joinedGroupsCache)
}

func fetchJoinedGroupNamesFor(instanceID string, client *whatsmeow.Client, nameCache, joinedCache *cache.Cache) <-chan singleflight.Result {
	key := "joined|" + instanceID
	return joinedGroupsFetch.DoChan(key, func() (any, error) {
		if joinedCache != nil {
			if v, ok := joinedCache.Get(instanceID); ok {
				if cached, ok := v.(map[string]string); ok {
					return cached, nil
				}
			}
		}
		fetchCtx, cancel := context.WithTimeout(context.Background(), chatGroupFetchTimeout)
		defer cancel()
		names, err := fetchJoinedGroupNames(fetchCtx, client)
		if err != nil {
			return nil, err
		}
		if joinedCache != nil {
			joinedCache.Set(instanceID, names, cache.DefaultExpiration)
		}
		if nameCache != nil {
			for source, name := range names {
				nameCache.Set(source, ChatIdentity{Name: name}, cache.DefaultExpiration)
			}
		}
		return names, nil
	})
}

// fetchJoinedGroupNames asks the server for the account's joined groups but
// only for the group metadata (subject/id), not every participant list and
// description. On a large account the full GetJoinedGroups response can be
// megabytes and take seconds to parse; the subject-only participating query is
// small while still returning every group name in one round trip. Fall back to
// the public full query if the server rejects the slimmer request.
func fetchJoinedGroupNames(ctx context.Context, client *whatsmeow.Client) (map[string]string, error) {
	names, err := fetchJoinedGroupNamesLight(ctx, client)
	if err == nil && len(names) > 0 {
		return names, nil
	}
	infos, fullErr := client.GetJoinedGroups(ctx)
	if fullErr != nil {
		if err != nil {
			return nil, err
		}
		return nil, fullErr
	}
	names = make(map[string]string, len(infos)*2)
	for _, info := range infos {
		if info == nil || info.Name == "" || info.JID.IsEmpty() {
			continue
		}
		jid := info.JID.ToNonAD()
		names[jid.String()] = info.Name
		names[jid.User] = info.Name
	}
	return names, nil
}

func fetchJoinedGroupNamesLight(ctx context.Context, client *whatsmeow.Client) (map[string]string, error) {
	internals := client.DangerousInternals()
	resp, err := internals.SendGroupIQ(ctx, whatsmeow.DangerousInfoQueryType("get"), types.GroupServerJID, waBinary.Node{Tag: "participating"})
	if err != nil {
		return nil, err
	}
	groupsNode, ok := resp.GetOptionalChildByTag("groups")
	if !ok {
		return nil, nil
	}
	names := make(map[string]string)
	for _, child := range groupsNode.GetChildren() {
		if child.Tag != "group" {
			continue
		}
		info, parseErr := internals.ParseGroupNode(&child)
		if parseErr != nil || info == nil || info.Name == "" || info.JID.IsEmpty() {
			continue
		}
		jid := info.JID.ToNonAD()
		names[jid.String()] = info.Name
		names[jid.User] = info.Name
	}
	return names, nil
}

func mergeGroupNames(dst, src map[string]string) {
	for source, name := range src {
		if _, exists := dst[source]; !exists && name != "" {
			dst[source] = name
		}
	}
}

func waitForGroupIdentities(
	pending map[string]<-chan singleflight.Result,
	out map[string]ChatIdentity,
	wait time.Duration,
) map[string]ChatIdentity {
	timer := time.NewTimer(wait)
	defer timer.Stop()

	deadline := false
	for source, ch := range pending {
		select {
		case res := <-ch:
			if id, ok := res.Val.(ChatIdentity); ok {
				out[source] = id
			} else {
				out[source] = ChatIdentity{}
			}
		case <-timer.C:
			deadline = true
		}
		if deadline {
			break
		}
	}

	// Collect any other lookups that finished in the meantime, then fill the
	// rest with empty identities. Their background workers still update the
	// cache, so the next request gets the resolved names.
	for source, ch := range pending {
		if _, done := out[source]; done {
			continue
		}
		select {
		case res := <-ch:
			if id, ok := res.Val.(ChatIdentity); ok {
				out[source] = id
				continue
			}
		default:
		}
		out[source] = ChatIdentity{}
	}
	return out
}

// resolveGroupIdentity asks the first connected client that can answer for the
// subject of one group source. This is the fallback when the bulk joined-group
// query is unavailable; a group subject is the same for every client belonging
// to it, so the shared cache may serve the result globally.
func resolveGroupIdentity(ctx context.Context, clients []*whatsmeow.Client, source string) ChatIdentity {
	user, _ := splitSource(source)
	if user == "" {
		return ChatIdentity{}
	}
	groupJID := types.NewJID(user, types.GroupServer)
	perClient := chatGroupFetchTimeout
	if len(clients) > 1 {
		// The global dashboard may try several instances; one unresponsive
		// instance must not consume the whole budget before the next is tried.
		perClient = 1500 * time.Millisecond
	}
	for _, cli := range clients {
		if cli == nil {
			continue
		}
		gctx, cancel := context.WithTimeout(ctx, perClient)
		info, err := cli.GetGroupInfo(gctx, groupJID)
		cancel()
		if err == nil && info != nil && info.Name != "" {
			return ChatIdentity{Name: info.Name}
		}
	}
	return ChatIdentity{}
}

// resolveInstanceChatLocalIdentity resolves one non-group stored source using
// only the instance's local whatsmeow stores. It never performs network I/O.
func resolveInstanceChatLocalIdentity(ctx context.Context, cli *whatsmeow.Client, source string) ChatIdentity {
	user, server := splitSource(source)
	if user == "" {
		return ChatIdentity{}
	}
	switch user {
	case "status", "0":
		return ChatIdentity{Name: "Status"}
	}
	if strings.Contains(source, "broadcast") {
		return ChatIdentity{Name: "Transmissão"}
	}

	jid := types.NewJID(user, types.DefaultUserServer)
	if server != "" && server != types.DefaultUserServer {
		jid = types.NewJID(user, server)
	}
	if cli == nil || cli.Store == nil {
		return ChatIdentity{}
	}
	if name := contactDisplayName(ctx, cli.Store.Contacts, jid.ToNonAD()); name != "" {
		return ChatIdentity{Name: name, Phone: user}
	}

	// A LID with no saved contact: map it back to the phone number so the row is
	// still labelled with something human-readable.
	if jid.Server == types.HiddenUserServer && cli.Store.LIDs != nil {
		if pn, err := cli.Store.LIDs.GetPNForLID(ctx, jid.ToNonAD()); err == nil && !pn.IsEmpty() {
			return ChatIdentity{Phone: pn.User, Name: contactDisplayName(ctx, cli.Store.Contacts, pn.ToNonAD())}
		}
	}
	return ChatIdentity{}
}

// resolveChatLocalIdentity resolves one bare source against every live client's
// local stores (phone contacts and LID mappings). It never performs network I/O.
func resolveChatLocalIdentity(ctx context.Context, clients []*whatsmeow.Client, user string) ChatIdentity {
	if user == "" {
		return ChatIdentity{}
	}
	switch user {
	case "status", "0":
		return ChatIdentity{Name: "Status"}
	}
	if strings.Contains(user, "broadcast") {
		return ChatIdentity{Name: "Transmissão"}
	}

	var lidPhone string
	for _, cli := range clients {
		if cli == nil || cli.Store == nil {
			continue
		}
		// 1) The source is a phone number.
		if name := contactDisplayName(ctx, cli.Store.Contacts, types.NewJID(user, types.DefaultUserServer)); name != "" {
			return ChatIdentity{Name: name, Phone: user}
		}
		// 2) The source is a LID: map it back to the phone number.
		if cli.Store.LIDs != nil {
			if pn, err := cli.Store.LIDs.GetPNForLID(ctx, types.NewJID(user, types.HiddenUserServer)); err == nil && !pn.IsEmpty() {
				lidPhone = pn.User
				if name := contactDisplayName(ctx, cli.Store.Contacts, pn.ToNonAD()); name != "" {
					return ChatIdentity{Name: name, Phone: pn.User}
				}
			}
		}
	}
	// A LID that mapped to a phone but has no saved contact: the phone alone is
	// enough to both label and merge it.
	if lidPhone != "" {
		return ChatIdentity{Phone: lidPhone}
	}
	return ChatIdentity{}
}
