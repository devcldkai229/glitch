package postgres

import (
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres/models"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/readcursor"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/sequence"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/thread"
	"github.com/google/uuid"
)

// MessageToModel maps domain Message to a GORM model.
func MessageToModel(m message.Message) models.Message {
	var deleteReason *string
	if m.DeleteReason != nil {
		s := string(*m.DeleteReason)
		deleteReason = &s
	}
	return models.Message{
		ID:                  m.ID,
		CommunityID:         communityPtr(m.CommunityID),
		ChannelID:           m.ChannelID,
		ChannelSeq:          m.ChannelSeq,
		AuthorUserID:        m.AuthorUserID,
		ClientMessageID:     m.ClientMessageID,
		BodyText:            m.BodyText,
		BodyFormat:          string(m.BodyFormat),
		ReplyToMessageID:    m.ReplyToMessageID,
		ThreadRootMessageID: m.ThreadRootMessageID,
		Kind:                string(m.Kind),
		Status:              string(m.Status),
		ContentRevision:     m.ContentRevision,
		EditedAt:            m.EditedAt,
		DeletedAt:           m.DeletedAt,
		DeleteReason:        deleteReason,
		PinnedAt:            m.PinnedAt,
		AttachmentsCount:    m.AttachmentsCount,
		StickerID:           m.StickerID,
		ExpiresAt:           m.ExpiresAt,
		ModerationState:     string(m.ModerationState),
		CreatedAt:           m.CreatedAt,
		UpdatedAt:           m.UpdatedAt,
		Version:             m.Version,
	}
}

// MessageFromModel maps a GORM model to domain Message.
func MessageFromModel(row models.Message) message.Message {
	var deleteReason *message.DeleteReason
	if row.DeleteReason != nil {
		r := message.DeleteReason(*row.DeleteReason)
		deleteReason = &r
	}
	return message.Message{
		ID:                  row.ID,
		CommunityID:         communityVal(row.CommunityID),
		ChannelID:           row.ChannelID,
		ChannelSeq:          row.ChannelSeq,
		AuthorUserID:        row.AuthorUserID,
		ClientMessageID:     row.ClientMessageID,
		BodyText:            row.BodyText,
		BodyFormat:          message.BodyFormat(row.BodyFormat),
		ReplyToMessageID:    row.ReplyToMessageID,
		ThreadRootMessageID: row.ThreadRootMessageID,
		Kind:                message.Kind(row.Kind),
		Status:              message.Status(row.Status),
		ContentRevision:     row.ContentRevision,
		EditedAt:            row.EditedAt,
		DeletedAt:           row.DeletedAt,
		DeleteReason:        deleteReason,
		PinnedAt:            row.PinnedAt,
		AttachmentsCount:    row.AttachmentsCount,
		StickerID:           row.StickerID,
		ExpiresAt:           row.ExpiresAt,
		ModerationState:     message.ModerationState(row.ModerationState),
		CreatedAt:           row.CreatedAt,
		UpdatedAt:           row.UpdatedAt,
		Version:             row.Version,
	}
}

// ChannelSequenceToModel maps domain ChannelSequence to a GORM model.
func ChannelSequenceToModel(s sequence.ChannelSequence) models.ChannelSequence {
	return models.ChannelSequence{
		ID:              s.ID,
		ChannelID:       s.ChannelID,
		CommunityID:     communityPtr(s.CommunityID),
		LastSeq:         s.LastSeq,
		Epoch:           s.Epoch,
		UpdatedAtSource: s.UpdatedAtSource,
		CreatedAt:       s.CreatedAt,
		UpdatedAt:       s.UpdatedAt,
		Version:         s.Version,
	}
}

// ChannelSequenceFromModel maps a GORM model to domain ChannelSequence.
func ChannelSequenceFromModel(row models.ChannelSequence) sequence.ChannelSequence {
	return sequence.ChannelSequence{
		ID:              row.ID,
		ChannelID:       row.ChannelID,
		CommunityID:     communityVal(row.CommunityID),
		LastSeq:         row.LastSeq,
		Epoch:           row.Epoch,
		UpdatedAtSource: row.UpdatedAtSource,
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
		Version:         row.Version,
	}
}

// ThreadToModel maps domain Thread to a GORM model.
func ThreadToModel(t thread.Thread) models.Thread {
	return models.Thread{
		ID:              t.ID,
		CommunityID:     communityPtr(t.CommunityID),
		ChannelID:       t.ChannelID,
		RootMessageID:   t.RootMessageID,
		CreatedByUserID: t.CreatedByUserID,
		Name:            t.Name,
		State:           string(t.State),
		ReplyCount:      t.ReplyCount,
		LastReplySeq:    t.LastReplySeq,
		ArchivedAt:      t.ArchivedAt,
		LockedAt:        t.LockedAt,
		CreatedAt:       t.CreatedAt,
		UpdatedAt:       t.UpdatedAt,
		Version:         t.Version,
	}
}

// ThreadFromModel maps a GORM model to domain Thread.
func ThreadFromModel(row models.Thread) thread.Thread {
	return thread.Thread{
		ID:              row.ID,
		CommunityID:     communityVal(row.CommunityID),
		ChannelID:       row.ChannelID,
		RootMessageID:   row.RootMessageID,
		CreatedByUserID: row.CreatedByUserID,
		Name:            row.Name,
		State:           thread.State(row.State),
		ReplyCount:      row.ReplyCount,
		LastReplySeq:    row.LastReplySeq,
		ArchivedAt:      row.ArchivedAt,
		LockedAt:        row.LockedAt,
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
		Version:         row.Version,
	}
}

// ReadCursorToModel maps domain ReadCursor to a GORM model.
func ReadCursorToModel(c readcursor.ReadCursor) models.ReadCursor {
	return models.ReadCursor{
		ID:                c.ID,
		UserID:            c.UserID,
		ChannelID:         c.ChannelID,
		LastReadSeq:       c.LastReadSeq,
		LastDeliveredSeq:  c.LastDeliveredSeq,
		ReadAt:            c.ReadAt,
		DeviceSyncVersion: c.DeviceSyncVersion,
		CreatedAt:         c.CreatedAt,
		UpdatedAt:         c.UpdatedAt,
		Version:           c.Version,
	}
}

// ReadCursorFromModel maps a GORM model to domain ReadCursor.
func ReadCursorFromModel(row models.ReadCursor) readcursor.ReadCursor {
	return readcursor.ReadCursor{
		ID:                row.ID,
		UserID:            row.UserID,
		ChannelID:         row.ChannelID,
		LastReadSeq:       row.LastReadSeq,
		LastDeliveredSeq:  row.LastDeliveredSeq,
		ReadAt:            row.ReadAt,
		DeviceSyncVersion: row.DeviceSyncVersion,
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
		Version:           row.Version,
	}
}

// communityPtr / communityVal bridge the nullable community_id column (00014:
// NULL for a direct conversation) and the domain, where uuid.Nil means "no community".
func communityPtr(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

func communityVal(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil
	}
	return *id
}
