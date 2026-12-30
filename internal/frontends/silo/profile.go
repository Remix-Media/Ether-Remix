package silo

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/frontend"
)

const profileKey = "silo.profile"

var profileSettings = map[string]string{
	"auto_skip_intro":             "playback.auto_skip_intro",
	"auto_skip_credits":           "playback.auto_skip_credits",
	"auto_skip_recap":             "playback.auto_skip_recap",
	"auto_play_next_preview":      "playback.auto_play_next_preview",
	"show_forced_subtitles":       "playback.show_forced_subtitles",
	"preferred_metadata_language": "catalog.metadata_language",
}

func defaults() map[string]any {
	return map[string]any{"avatar": "", "avatar_source": "none", "quality_preference": "auto", "language": "", "preferred_metadata_language": "", "auto_skip_intro": false, "auto_skip_credits": false, "auto_skip_recap": false, "auto_play_next_preview": false, "show_forced_subtitles": true, "max_playback_quality": ""}
}
func (i *instance) profileData(r *http.Request, v *frontend.Viewer) (map[string]any, error) {
	if i.host.Preferences == nil || i.host.TrackPreferences == nil || v.CreatedAt.IsZero() || v.UpdatedAt.IsZero() {
		return nil, errors.New("profile data unavailable")
	}
	p := defaults()
	updated := v.UpdatedAt
	advance := func(stamp string) {
		if parsed, err := time.Parse(time.RFC3339Nano, stamp); err == nil && parsed.After(updated) {
			updated = parsed
		}
	}
	raw, err := i.host.Preferences.Get(r.Context(), v, "profile", profileKey)
	if err == nil {
		if err = json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, frontend.ErrPreferencesNotFound) {
		return nil, err
	}
	if _, ok := i.host.Preferences.(frontend.VersionedPreferences); ok {
		for profileField, settingKey := range profileSettings {
			value, found, err := i.getSetting(r, v, settingKey, "profile", "")
			if err != nil {
				return nil, err
			}
			if found {
				advance(value.UpdatedAt)
				var decoded any
				if err := json.Unmarshal(value.Value, &decoded); err != nil {
					return nil, err
				}
				if decoded == nil && profileField == "preferred_metadata_language" {
					decoded = ""
				}
				p[profileField] = decoded
			}
		}
		for key := range trackFields {
			if !profileTrackSetting(key) {
				continue
			}
			value, found, err := i.getSetting(r, v, key, "profile", "")
			if err != nil {
				return nil, err
			}
			if found {
				advance(value.UpdatedAt)
			}
		}
	}

	tracks, err := i.host.TrackPreferences.Get(r.Context(), v)
	if err != nil {
		return nil, err
	}
	p["language"] = firstLanguage(tracks.AudioLanguages)
	if scoped, ok := i.host.TrackPreferences.(frontend.ScopedTrackPreferenceService); ok {
		_, _, height, _, _, err := scoped.GetScoped(r.Context(), v, frontend.TrackScope{})
		if err != nil {
			return nil, err
		}
		p["max_playback_quality"] = ""
		if height > 0 {
			p["max_playback_quality"] = strconv.Itoa(height) + "p"
		}
	}
	subtitle := firstLanguage(tracks.SubtitleLanguages)
	mode := map[string]string{"off": "off", "forced-only": "forced_only", "always": "always", "foreign-only": "auto"}[tracks.SubtitleMode]
	if mode == "" {
		return nil, errors.New("unknown subtitle mode")
	}
	views, err := i.profileLibraryIDs(r, v)
	if err != nil {
		return nil, err
	}
	if stamp, ok := p["_updated_at"].(string); ok {
		advance(stamp)
	}
	delete(p, "_updated_at")
	p["id"] = i.viewerWireID(r.Context(), v.ID)
	p["name"] = frontend.ViewerDisplayName(v)
	p["has_pin"] = false
	p["is_child"] = false
	p["is_primary"] = true
	p["max_content_rating"] = i.profileRating(r, v)
	p["max_advisory_age"] = nil
	p["require_advisory_age"] = false
	p["subtitle_language"] = subtitle
	p["subtitle_mode"] = mode
	p["library_restrictions_enabled"] = len(v.AllowedLibraries) > 0
	p["allowed_library_ids"] = views
	p["created_at"] = v.CreatedAt.UTC().Format("2006-01-02T15:04:05.000Z")
	p["updated_at"] = updated.UTC().Format("2006-01-02T15:04:05.000Z")
	return p, nil
}

func (i *instance) profileRating(r *http.Request, v *frontend.Viewer) string {
	if i.host.ViewerCapabilities != nil && i.host.ClientIP != nil {
		if ip, ok := i.host.ClientIP(r); ok {
			if info, err := i.host.ViewerCapabilities(r.Context(), v, device(r), ip); err == nil && info.MaxRating != nil {
				return *info.MaxRating
			}
		}
	}
	return v.MaxContentRating
}

func (i *instance) profileLibraryIDs(r *http.Request, v *frontend.Viewer) ([]string, error) {
	if i.host.Experience == nil {
		return nil, errors.New("libraries unavailable")
	}
	available, err := i.host.Experience.Views(r.Context(), v)
	if err != nil {
		return nil, err
	}
	views := make([]string, 0, len(available))
	for _, view := range available {
		wire, err := i.wireID(r.Context(), "library", view.ID)
		if err != nil {
			return nil, err
		}
		views = append(views, wire)
	}
	return views, nil
}

func (i *instance) profiles(w http.ResponseWriter, r *http.Request) {
	anchor, err := i.anchorViewer(r)
	if err != nil {
		http.Error(w, "Unauthorized", 401)
		return
	}
	members := []frontend.HouseholdMember{{Viewer: anchor}}
	if h, ok := i.householdIdentity(); ok {
		household, err := h.HouseholdMembers(r.Context(), anchor.ID)
		if err != nil {
			http.Error(w, "Unavailable", 503)
			return
		}
		if len(household) > 0 {
			members = household
		}
	}
	items := make([]any, 0, len(members))
	for _, m := range members {
		// The picker may run with a stale approval. Only load protected
		// preferences for the signed-in account or an approved selection.
		id := i.viewerWireID(r.Context(), m.Viewer.ID)
		unlocked := !m.PINRequired || m.Viewer.ID == anchor.ID
		if !unlocked && r.Header.Get("X-Profile-Id") == id {
			selected, e := i.profileViewer(r.Clone(r.Context()), anchor)
			unlocked = e == nil && selected != nil && selected.ID == m.Viewer.ID
		}
		p, err := i.memberData(r, anchor, m.Viewer, m.PINRequired, unlocked)
		if err != nil {
			http.Error(w, "Unavailable", 503)
			return
		}
		items = append(items, p)
	}
	reply(w, 200, map[string]any{"items": items, "max_profiles": len(items), "requests_allowed_supported": false, "avatar_upload_enabled": false, "max_advisory_age_supported": false, "require_advisory_age_supported": false})
}

// memberData is one profile of anchor's household, as listed and as edited.
func (i *instance) memberData(r *http.Request, anchor, member *frontend.Viewer, pin, unlocked bool) (map[string]any, error) {
	var p map[string]any
	if unlocked {
		var err error
		p, err = i.profileData(r, member)
		if err != nil {
			return nil, err
		}
	} else {
		p = map[string]any{"id": i.viewerWireID(r.Context(), member.ID), "name": frontend.ViewerDisplayName(member)}
	}
	p["has_pin"] = pin
	p["is_primary"] = member.ID == anchor.ID
	if photo := profilePhotoURL(member); photo != "" {
		p["avatar_url"] = i.pathPrefix(r) + photo
		p["avatar_source"] = "upload"
	}
	return p, nil
}

// profilePhotoURL is where Silo reads a member's Ether photo, empty without one.
func profilePhotoURL(member *frontend.Viewer) string {
	if photo, ok := strings.CutPrefix(member.Thumb, "/ether/api/profile-photo/"); ok {
		if id, tag, ok := strings.Cut(photo, "/"); ok && tag != "" {
			return "/api/v2/profile-avatars/" + id + "/" + tag
		}
	}
	return ""
}

// editedProfile resolves the household member named by the path, with whether
// it has a PIN. The active profile edits itself; only the owner edits another.
func (i *instance) editedProfile(r *http.Request, actor, anchor *frontend.Viewer) (*frontend.Viewer, bool, error) {
	id := r.PathValue("id")
	self := id == i.viewerWireID(r.Context(), actor.ID)
	h, ok := i.householdIdentity()
	if !ok {
		if self {
			return actor, false, nil
		}
		return nil, false, frontend.ErrNotFound
	}
	members, err := i.householdMembers(r.Context(), anchor.ID)
	if err != nil {
		return nil, false, err
	}
	for _, m := range members {
		if id != i.viewerWireID(r.Context(), m.Viewer.ID) {
			continue
		}
		if self {
			return actor, m.PINRequired, nil
		}
		if !frontend.MaySetViewerRating(actor, actor) {
			return nil, false, frontend.ErrForbidden
		}
		// PATCH returns the same preferences as the unlocked picker. Verify
		// the target's approval even when the owner edits it from the picker.
		if m.PINRequired && m.Viewer.ID != anchor.ID {
			approved, err := h.HouseholdViewer(r.Context(), anchor.ID, m.Viewer.ID, r.Header.Get("X-Profile-Token"))
			if err != nil || approved == nil || approved.ID != m.Viewer.ID {
				return nil, false, frontend.ErrForbidden
			}
			return approved, true, nil
		}
		return m.Viewer, m.PINRequired, nil
	}
	if self {
		return actor, false, nil
	}
	return nil, false, frontend.ErrNotFound
}

// consoleLimit refuses a household limit that only the console sets.
func consoleLimit(w http.ResponseWriter) {
	problem(w, http.StatusUnprocessableEntity, siloProblemPrefix+"validation_failed", "Unsupported", "Set this limit for the profile in the Ether console.")
}

func (i *instance) patchProfile(w http.ResponseWriter, r *http.Request) {
	actor, _, err := i.viewer(r)
	if err != nil || actor == nil {
		http.Error(w, "Unauthorized", 401)
		return
	}
	anchor, err := i.anchorViewer(r)
	if err != nil {
		http.Error(w, "Unauthorized", 401)
		return
	}
	v, pin, err := i.editedProfile(r, actor, anchor)
	switch {
	case errors.Is(err, frontend.ErrNotFound):
		notFound(w)
		return
	case errors.Is(err, frontend.ErrForbidden):
		http.Error(w, "Forbidden", 403)
		return
	case err != nil:
		http.Error(w, "Unavailable", 503)
		return
	}
	var patch map[string]json.RawMessage
	if decode(r, &patch) != nil {
		http.Error(w, "Bad Request", 400)
		return
	}
	if _, changesPIN := patch["pin"]; changesPIN {
		unsupported(w, "Ether profile PINs are unavailable. Sign in with the profile’s Ether account.")
		return
	}
	if i.host.Preferences == nil || i.host.TrackPreferences == nil {
		http.Error(w, "Unavailable", 503)
		return
	}
	var maturity, rename *string
	edit := frontend.TrackPreferenceEdit{PreserveLanguages: true}
	profileUpdates := map[string]json.RawMessage{}
	blobUpdates := map[string]json.RawMessage{}
	for k, raw := range patch {
		switch k {
		case "name":
			var value string
			if json.Unmarshal(raw, &value) != nil {
				http.Error(w, "Bad Request", 400)
				return
			}
			value = strings.TrimSpace(value)
			// Clients send the whole form: a name left alone is not an edit.
			if value == frontend.ViewerDisplayName(v) {
				continue
			}
			if !frontend.ValidProfileName(value) {
				http.Error(w, "Bad Request", 400)
				return
			}
			if _, ok := i.householdIdentity(); !ok {
				unsupported(w, "Profile names are managed in the Ether console.")
				return
			}
			rename = &value
		case "is_child", "library_restrictions_enabled":
			// Silo sends the Child switch on every save, on or off.
			var value *bool
			if json.Unmarshal(raw, &value) != nil || value == nil {
				http.Error(w, "Bad Request", 400)
				return
			}
			if *value != (k == "library_restrictions_enabled" && len(v.AllowedLibraries) > 0) {
				consoleLimit(w)
				return
			}
		case "allowed_library_ids":
			var value []string
			if json.Unmarshal(raw, &value) != nil {
				http.Error(w, "Bad Request", 400)
				return
			}
			// Accept a form echo of the visible libraries, in any order.
			// An empty list is also how the form says every library.
			if len(value) == 0 && len(v.AllowedLibraries) == 0 {
				continue
			}
			views, err := i.profileLibraryIDs(r, v)
			if err != nil {
				http.Error(w, "Unavailable", 503)
				return
			}
			slices.Sort(views)
			slices.Sort(value)
			if len(value) == 0 || !slices.Equal(value, views) {
				consoleLimit(w)
				return
			}
		case "max_content_rating":
			var value string
			if json.Unmarshal(raw, &value) != nil {
				http.Error(w, "Bad Request", 400)
				return
			}
			if !strings.EqualFold(strings.TrimSpace(value), i.profileRating(r, v)) {
				maturity = &value
			}
		case "subtitle_language", "language":
			var value string
			if json.Unmarshal(raw, &value) != nil {
				http.Error(w, "Bad Request", 400)
				return
			}
			langs := languageList(value)
			if k == "language" {
				edit.Patch.AudioLanguages = &langs
			} else {
				edit.Patch.SubtitleLanguages = &langs
			}
		case "subtitle_mode":
			var value string
			if json.Unmarshal(raw, &value) != nil {
				http.Error(w, "Bad Request", 400)
				return
			}
			mode, ok := map[string]string{"off": "off", "forced_only": "forced-only", "always": "always", "auto": "foreign-only"}[value]
			if !ok {
				http.Error(w, "Unsupported", 422)
				return
			}
			edit.Patch.SubtitleMode = &mode
		case "max_playback_quality":
			var quality *string
			if json.Unmarshal(raw, &quality) != nil {
				http.Error(w, "Bad Request", 400)
				return
			}
			value := "auto"
			if quality != nil && *quality != "" {
				value = *quality
			}
			height, err := qualityHeight(value)
			if err != nil || (quality != nil && *quality != "" && height == 0) {
				http.Error(w, "Unsupported", 422)
				return
			}
			edit.Patch.MaxHeight, edit.Patch.PreferredQuality = &height, &value
			// The empty legacy projection is also how original quality is displayed.
			edit.PreserveQuality = quality != nil
		case "avatar", "quality_preference", "preferred_metadata_language", "auto_skip_intro", "auto_skip_credits", "auto_skip_recap", "auto_play_next_preview", "show_forced_subtitles":
			var value any
			if json.Unmarshal(raw, &value) != nil {
				http.Error(w, "Bad Request", 400)
				return
			}
			switch defaults()[k].(type) {
			case string:
				if value == nil && (k == "avatar" || k == "preferred_metadata_language") {
					value = ""
				}
				if _, ok := value.(string); !ok {
					http.Error(w, "Bad Request", 400)
					return
				}
			case bool:
				if _, ok := value.(bool); !ok {
					http.Error(w, "Bad Request", 400)
					return
				}
			}
			encoded, _ := json.Marshal(value)
			if settingKey := profileSettings[k]; settingKey != "" {
				if k == "preferred_metadata_language" && value == "" {
					profileUpdates[settingKey] = json.RawMessage("null")
				} else {
					profileUpdates[settingKey] = encoded
				}
				if !settingDefinitions[settingKey].valid(profileUpdates[settingKey]) {
					http.Error(w, "Bad Request", 400)
					return
				}
			} else {
				blobUpdates[k] = encoded
			}

		default:
			http.Error(w, "Unsupported", 422)
			return
		}
	}
	if maturity != nil {
		if i.host.ViewerPolicy == nil || i.host.ViewerPolicy.SetMaxRating(r.Context(), v, *maturity) != nil {
			http.Error(w, "Forbidden", 403)
			return
		}
		if v, err = i.reloadProfile(r, anchor, v); err != nil {
			http.Error(w, "Unauthorized", 401)
			return
		}
	}
	ctx := r.Context()
	var prepare func(*sql.Tx) (func(), error)
	if edit.Patch.AudioLanguages != nil || edit.Patch.SubtitleLanguages != nil || edit.Patch.SubtitleMode != nil || edit.Patch.MaxHeight != nil {
		prepare, err = i.prepareTrackEdit(r, v, "profile", "", edit)
		if err != nil {
			http.Error(w, "Unavailable", 503)
			return
		}
	}
	var afterCommit func()
	if err := i.writePreferences(r, v, func(tx *sql.Tx, records frontend.PreferenceRecords) error {
		for key, value := range profileUpdates {
			if _, _, err := records.PutVersioned(ctx, v, settingsClient("profile", ""), key, value); err != nil {
				return err
			}
		}
		if len(blobUpdates) != 0 || prepare != nil {
			if err := updateProfileBlob(ctx, records, v, func(fields map[string]json.RawMessage) {
				for key, value := range blobUpdates {
					fields[key] = value
				}
			}); err != nil {
				return err
			}
		}
		if prepare != nil {
			var err error
			afterCommit, err = prepare(tx)
			return err
		}
		return nil
	}); err != nil {
		if errors.Is(err, frontend.ErrInvalidPreferences) {
			http.Error(w, "Bad Request", 400)
		} else {
			http.Error(w, "Unavailable", 503)
		}
		return
	}
	if afterCommit != nil {
		afterCommit()
	}
	if rename != nil {
		h, _ := i.householdIdentity()
		switch err := h.RenameHouseholdProfile(ctx, actor, v.ID, *rename); {
		case errors.Is(err, frontend.ErrForbidden):
			http.Error(w, "Forbidden", 403)
			return
		case err != nil:
			http.Error(w, "Unavailable", 503)
			return
		}
		if v, err = i.reloadProfile(r, anchor, v); err != nil {
			http.Error(w, "Unavailable", 503)
			return
		}
	}
	p, err := i.memberData(r, anchor, v, pin, true)
	if err != nil {
		http.Error(w, "Unavailable", 503)
		return
	}
	reply(w, 200, p)
}

// reloadProfile reads v again after a change to its account.
func (i *instance) reloadProfile(r *http.Request, anchor, v *frontend.Viewer) (*frontend.Viewer, error) {
	if v.ID == anchor.ID {
		return i.anchorViewer(r)
	}
	m, err := i.householdMember(r.Context(), anchor.ID, v.ID)
	return m.Viewer, err
}

func (i *instance) createProfile(w http.ResponseWriter, r *http.Request) {
	v, _, err := i.viewer(r)
	if err != nil || v == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	problem(w, http.StatusConflict, siloProblemPrefix+"conflict", "Conflict", "Profiles come from Ether viewer groups. Add viewers to a group in the Ether console.")
}

func (i *instance) verifyProfilePIN(w http.ResponseWriter, r *http.Request) {
	anchor, err := i.anchorViewer(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	h, ok := i.householdIdentity()
	if !ok {
		if r.PathValue("id") != i.viewerWireID(r.Context(), anchor.ID) {
			notFound(w)
			return
		}
		unsupported(w, "Ether profile PINs are unavailable. Sign in with the profile’s Ether account.")
		return
	}
	target, ok := i.householdTarget(r, r.PathValue("id"))
	if !ok {
		notFound(w)
		return
	}
	var body struct {
		PIN string `json:"pin"`
	}
	if decode(r, &body) != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	approval, expires, err := h.OpenHouseholdProfile(i.identityContext(r), anchor.ID, target, body.PIN, device(r).ID)
	switch {
	case err == nil:
		reply(w, http.StatusOK, map[string]any{"valid": true, "profile_token": approval, "expires_at": expires.UTC().Format("2006-01-02T15:04:05.000Z")})
	case errors.Is(err, frontend.ErrLivePINIncorrect), errors.Is(err, frontend.ErrLivePINRequired):
		reply(w, http.StatusOK, map[string]any{"valid": false})
	case errors.Is(err, frontend.ErrNotFound):
		notFound(w)
	case errors.Is(err, frontend.ErrLivePINSetup):
		unsupported(w, "This profile has no PIN. Set one in the Ether console under Viewers.")
	case errors.Is(err, frontend.ErrRateLimited):
		http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
	case errors.Is(err, frontend.ErrUnauthorized):
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
	default:
		http.Error(w, "Unavailable", http.StatusServiceUnavailable)
	}
}

// profileAvatar serves a household member's Ether profile photo. The photo's
// random tag in the path is the capability, like a signed image URL.
func (i *instance) profileAvatar(w http.ResponseWriter, r *http.Request) {
	h, ok := i.householdIdentity()
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if !ok || err != nil || id <= 0 {
		notFound(w)
		return
	}
	data, err := h.HouseholdPhoto(r.Context(), id, r.PathValue("tag"))
	if err != nil || len(data) == 0 {
		notFound(w)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(data))
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(data)
}
