package services

import (
	"encoding/json"
	"strconv"

	"github.com/google/uuid"
)

// ChatUnreadCap is where an unread count stops: the badge reads « 50+ ».
const ChatUnreadCap = 50

// ChatUnread is one group's line in UnreadCounts: how many messages from
// others arrived after the marker the client sent (at most ChatUnreadCap,
// Capped when there may be more), and the group's newest message id, which a
// client with no marker yet takes as read.
type ChatUnread struct {
	Count    int   `json:"count"`
	Capped   bool  `json:"capped"`
	LatestID int64 `json:"latest_id"`
}

// UnreadCounts answers, for every group playerID belongs to, how many
// messages others posted after markers[group] (the last message id the
// player has seen there; read markers live on the device, the server keeps
// none). A group with no marker counts nothing: the client takes its
// LatestID as read. Deleted messages do not count. One query whatever the
// number of groups, each count stopping after ChatUnreadCap + 1 rows.
func (s *ChatService) UnreadCounts(playerID uuid.UUID, markers map[uuid.UUID]int64) (map[uuid.UUID]ChatUnread, error) {
	byGroup := make(map[string]string, len(markers))
	for groupID, marker := range markers {
		if marker > 0 {
			byGroup[groupID.String()] = strconv.FormatInt(marker, 10)
		}
	}
	encoded, err := json.Marshal(byGroup)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		GroupID  uuid.UUID
		LatestID int64
		Unread   int
	}
	err = s.DB.Raw(`
		SELECT gm.group_id,
			COALESCE((SELECT MAX(m.id) FROM chat_messages m WHERE m.group_id = gm.group_id), 0) AS latest_id,
			CASE WHEN mk.value IS NULL THEN 0 ELSE (
				SELECT COUNT(*) FROM (
					SELECT 1 FROM chat_messages m
					WHERE m.group_id = gm.group_id AND m.id > mk.value::bigint
						AND m.author_id <> ? AND m.deleted_at IS NULL
					LIMIT ?
				) unread
			) END AS unread
		FROM group_memberships gm
		LEFT JOIN jsonb_each_text(?::jsonb) mk ON mk.key = gm.group_id::text
		WHERE gm.player_id = ?`,
		playerID, ChatUnreadCap+1, string(encoded), playerID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	counts := make(map[uuid.UUID]ChatUnread, len(rows))
	for _, row := range rows {
		counts[row.GroupID] = ChatUnread{
			Count:    min(row.Unread, ChatUnreadCap),
			Capped:   row.Unread > ChatUnreadCap,
			LatestID: row.LatestID,
		}
	}
	return counts, nil
}
