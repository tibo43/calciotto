package models

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
)

// UUIDList is a list of ids stored as a jsonb array (ChatMessage.Mentions).
// It never encodes as null: an empty list is [], so the column's NOT NULL
// holds and a client always reads an array.
type UUIDList []uuid.UUID

func (l UUIDList) Value() (driver.Value, error) {
	if l == nil {
		return "[]", nil
	}
	data, err := json.Marshal([]uuid.UUID(l))
	return string(data), err
}

func (l *UUIDList) Scan(src any) error {
	var data []byte
	switch v := src.(type) {
	case nil:
		*l = UUIDList{}
		return nil
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		return fmt.Errorf("UUIDList: cannot scan %T", src)
	}
	var ids []uuid.UUID
	if err := json.Unmarshal(data, &ids); err != nil {
		return err
	}
	if ids == nil {
		ids = []uuid.UUID{}
	}
	*l = ids
	return nil
}

func (l UUIDList) MarshalJSON() ([]byte, error) {
	if l == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]uuid.UUID(l))
}
