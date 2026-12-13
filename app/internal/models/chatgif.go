package models

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
)

// ChatGif is a GIF sent in the chat, picked from GIPHY: the GIF's GIPHY id,
// the size it is shown at (its fixed-width rendition, so the thread can
// reserve the space before it loads) and its title, the text a screen
// reader reads. Only the id is stored, never a URL: the frontend builds the
// URL on GIPHY's media host from it, so a message can never point an <img>
// anywhere else. Stored as a nullable jsonb column (ChatMessage.Gif).
type ChatGif struct {
	ID     string `json:"id"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Title  string `json:"title,omitempty"`
}

func (g ChatGif) Value() (driver.Value, error) {
	data, err := json.Marshal(g)
	return string(data), err
}

func (g *ChatGif) Scan(src any) error {
	var data []byte
	switch v := src.(type) {
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		return fmt.Errorf("ChatGif: cannot scan %T", src)
	}
	return json.Unmarshal(data, g)
}
