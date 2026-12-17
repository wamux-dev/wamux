package whatsmeow_service

import (
	"context"
	"errors"
	"time"

	"github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/types"
	"github.com/wamux-dev/wamux/pkg/avatarcache"
	"golang.org/x/sync/singleflight"
)

// ownAvatarFetch deduplicates concurrent own-profile-picture lookups for the
// same instance, so several open tabs or dashboard requests produce one IQ.
var ownAvatarFetch singleflight.Group

const ownAvatarTimeout = 1500 * time.Millisecond

// ownProfilePictureURL returns the instance account's preview picture URL.
// The profile-picture IQ is remote and can hang for many seconds; reuse the
// existing avatar answer cache (invalidated by Picture/Contact events),
// coalesce concurrent lookups, and cap a miss with a short timeout so opening
// the dashboard cannot stall on WhatsApp. Any failure is a best-effort empty
// URL, exactly like a missing picture.
func ownProfilePictureURL(instanceID string, client *whatsmeow.Client, jid types.JID) string {
	if client == nil || jid.IsEmpty() {
		return ""
	}
	jid = jid.ToNonAD()
	if pic, hit, missing := avatarcache.Get(instanceID, jid, true); hit {
		if missing || pic == nil {
			return ""
		}
		return pic.URL
	}
	if !avatarcache.Allow(instanceID, time.Now()) {
		return ""
	}

	key := instanceID + "|own|" + jid.String()
	value, err, _ := ownAvatarFetch.Do(key, func() (any, error) {
		// Another request may have populated the cache while this one waited on
		// the singleflight.
		if pic, hit, missing := avatarcache.Get(instanceID, jid, true); hit {
			if missing || pic == nil {
				return "", nil
			}
			return pic.URL, nil
		}

		ctx, cancel := context.WithTimeout(context.Background(), ownAvatarTimeout)
		defer cancel()
		pic, err := client.GetProfilePictureInfo(ctx, jid, &whatsmeow.GetProfilePictureParams{Preview: true})
		if err != nil {
			if errors.Is(err, whatsmeow.ErrProfilePictureNotSet) || errors.Is(err, whatsmeow.ErrProfilePictureUnauthorized) {
				avatarcache.SetMiss(instanceID, jid, true)
				return "", nil
			}
			// Do not cache transient failures as "no picture".
			return "", err
		}
		if pic == nil {
			avatarcache.SetMiss(instanceID, jid, true)
			return "", nil
		}
		avatarcache.Set(instanceID, jid, true, pic)
		return pic.URL, nil
	})
	if err != nil {
		return ""
	}
	url, _ := value.(string)
	return url
}
