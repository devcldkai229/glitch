package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/report"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

// Message reports and the moderation queue (GL-ADR-056).

func reportJSON(r ports.Report) map[string]any {
	out := map[string]any{"id": r.ID, "community_id": r.CommunityID, "channel_id": r.ChannelID, "message_id": r.MessageID,
		"reason": r.Reason, "note": r.Note, "state": r.State, "created_at": r.CreatedAt.UTC().Format(time.RFC3339Nano)}
	if r.AI != nil {
		out["ai"] = findingJSON(r.AI)
	}
	if r.ResolvedAt != nil {
		out["resolved_at"] = r.ResolvedAt.UTC().Format(time.RFC3339Nano)
		out["resolved_by"] = r.ResolvedBy
	}
	return out
}

func findingJSON(f *ports.AIFinding) map[string]any {
	return map[string]any{"category": f.Category, "confidence": f.Confidence, "appeal_note": f.AppealNote, "appealed_at": formatTimePtr(f.AppealedAt)}
}

func writeReportError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, report.ErrOwnMessage):
		writeError(w, http.StatusUnprocessableEntity, "OWN_MESSAGE", "you cannot report your own message")
	case errors.Is(err, report.ErrNotReportable):
		writeError(w, http.StatusUnprocessableEntity, "NOT_REPORTABLE", "this message cannot be reported")
	default:
		writeAppError(w, err)
	}
}

// POST /v1/channels/{cid}/messages/{mid}/reports {reason, note?} → 201 | 200 (already reported).
func handleCreateReport(h *report.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		ids, ok := pathUUIDs(w, r, "cid", "mid")
		if !ok {
			return
		}
		var body struct {
			Reason string `json:"reason"`
			Note   string `json:"note"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		rep, created, err := h.Create(r.Context(), report.CreateInput{Issuer: p.Issuer, Subject: p.Subject,
			ChannelID: ids[0], MessageID: ids[1], Reason: body.Reason, Note: body.Note})
		if err != nil {
			writeReportError(w, err)
			return
		}
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		out := reportJSON(rep)
		out["already_reported"] = !created
		writeJSON(w, status, out)
	}
}

// GET /v1/communities/{community_id}/reports?state=OPEN&limit=&cursor=<unixnano>_<id>
func handleReportQueue(h *report.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		ids, ok := pathUUIDs(w, r, "community_id")
		if !ok {
			return
		}
		q := r.URL.Query()
		in := report.QueueInput{Issuer: p.Issuer, Subject: p.Subject, CommunityID: ids[0], State: q.Get("state")}
		if v := q.Get("limit"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 {
				writeError(w, http.StatusBadRequest, "invalid_input", "limit must be a positive integer")
				return
			}
			in.Limit = n
		}
		if c := q.Get("cursor"); c != "" {
			at, id, ok := parseReportCursor(c)
			if !ok {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid cursor")
				return
			}
			in.BeforeAt, in.BeforeID = &at, id
		}
		items, err := h.Queue(r.Context(), in)
		if err != nil {
			writeReportError(w, err)
			return
		}
		out := make([]map[string]any, 0, len(items))
		for _, it := range items {
			row := reportJSON(it.Report)
			delete(row, "note") // the latest reporter's note is shown below, with the others' reasons
			row["latest_note"] = it.Report.Note
			row["reports"] = it.Reports
			row["reasons"] = it.Reasons
			row["ai"] = nil
			if it.AI != nil {
				row["ai"] = findingJSON(it.AI)
			}
			if it.Message != nil {
				row["message"] = messageJSON(*it.Message)
			}
			out = append(out, row)
		}
		resp := map[string]any{"items": out, "next_cursor": nil}
		limit := in.Limit
		if limit <= 0 {
			limit = report.DefaultLimit
		}
		if len(items) == min(limit, report.MaxLimit) {
			last := items[len(items)-1].Report
			resp["next_cursor"] = strconv.FormatInt(last.CreatedAt.UnixNano(), 10) + "_" + last.ID.String()
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func parseReportCursor(c string) (time.Time, uuid.UUID, bool) {
	for i := 0; i < len(c); i++ {
		if c[i] == '_' {
			ns, err1 := strconv.ParseInt(c[:i], 10, 64)
			id, err2 := uuid.Parse(c[i+1:])
			if err1 != nil || err2 != nil {
				return time.Time{}, uuid.Nil, false
			}
			return time.Unix(0, ns).UTC(), id, true
		}
	}
	return time.Time{}, uuid.Nil, false
}

// POST /v1/reports/{id}/resolve {action: DISMISS | DELETE_MESSAGE} → {closed}
func handleResolveReport(h *report.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		ids, ok := pathUUIDs(w, r, "id")
		if !ok {
			return
		}
		var body struct {
			Action string `json:"action"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		n, err := h.Resolve(r.Context(), report.ResolveInput{Issuer: p.Issuer, Subject: p.Subject, ReportID: ids[0], Action: body.Action})
		if err != nil {
			writeReportError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"closed": n})
	}
}

// POST /v1/channels/{cid}/messages/{mid}/appeal {note?} → 204. The author of a
// message hidden by AI moderation asks the moderators for a second look.
func handleAppeal(h *report.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		ids, ok := pathUUIDs(w, r, "cid", "mid")
		if !ok {
			return
		}
		var body struct {
			Note string `json:"note"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		if err := h.Appeal(r.Context(), p.Issuer, p.Subject, ids[0], ids[1], body.Note); err != nil {
			writeReportError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// POST /internal/v1/channels/{cid}/messages/{mid}/moderation
// {content_revision, action: FLAG|HIDE, reason, category, confidence?, note?}
// → {filed, hidden, stale}. Moderation service only (GL-ADR-070).
func handleModerate(h *report.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		ids, ok := pathUUIDs(w, r, "cid", "mid")
		if !ok {
			return
		}
		var body struct {
			ContentRevision int64    `json:"content_revision"`
			Action          string   `json:"action"`
			Reason          string   `json:"reason"`
			Category        string   `json:"category"`
			Confidence      *float32 `json:"confidence"`
			Note            string   `json:"note"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		if body.Action != "FLAG" && body.Action != "HIDE" {
			writeError(w, http.StatusBadRequest, "invalid_input", "action must be FLAG or HIDE")
			return
		}
		out, err := h.Moderate(r.Context(), report.ModerateInput{ChannelID: ids[0], MessageID: ids[1], ContentRevision: body.ContentRevision,
			Reason: body.Reason, Category: body.Category, Confidence: body.Confidence, Note: body.Note, Hide: body.Action == "HIDE"})
		if err != nil {
			writeReportError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"filed": out.Filed, "hidden": out.Hidden, "stale": out.Stale})
	}
}
