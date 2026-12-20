package handlers

import (
	"net/http"

	"app/internal/cities"

	"github.com/gin-gonic/gin"
)

// citySearchLimit is how many cities one search answers: enough to tell the
// Naples of Italy from the Naples of Florida.
const citySearchLimit = 8

// SearchCities is GET /cities?q=: the cities a group can pick, for the city
// field of the group forms. It is open without a session, since the signup
// form creates a group before the account exists, and reads no database:
// the list is in the binary (internal/cities). Fewer than two letters
// answer an empty list.
func SearchCities(c *gin.Context) {
	c.Header("Cache-Control", "public, max-age=86400")
	c.JSON(http.StatusOK, gin.H{"cities": cities.Search(c.Query("q"), citySearchLimit)})
}
