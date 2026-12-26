-- Channel counters of channels filled after their world was loaded, then fresh planner statistics.
UPDATE community.channels c SET message_count = s.last_seq, last_message_id = m.id, updated_at = greatest(c.updated_at, m.created_at)
  FROM messaging.channel_sequences s JOIN messaging.messages m ON m.channel_id = s.channel_id AND m.channel_seq = s.last_seq
  WHERE c.id = s.channel_id AND c.message_count < s.last_seq;
ANALYZE identity.user_profiles; ANALYZE community.channels; ANALYZE community.community_memberships;
ANALYZE messaging.messages; ANALYZE messaging.message_reactions; ANALYZE messaging.read_cursors; ANALYZE messaging.message_reaction_counts;
ANALYZE notification.notifications;
