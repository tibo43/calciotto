package handlers

import (
	"net/http"

	"app/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// RequireGroupFeatureByPathParam lets a request through only when the group
// named in the path has the feature switched on. It runs after the
// membership check, which has already parsed the id.
func RequireGroupFeatureByPathParam(db *gorm.DB, paramName, feature string) gin.HandlerFunc {
	return func(c *gin.Context) {
		groupID, err := uuid.Parse(c.Param(paramName))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, messageBody("invalid group id"))
			return
		}
		enabled, err := services.GroupHasFeature(db, groupID, feature)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, errorBody(err))
			return
		}
		// 403: the group is one the caller belongs to (the membership
		// check runs first), it just hasn't got the feature.
		if !enabled {
			c.AbortWithStatusJSON(http.StatusForbidden, messageBody("this feature is not available for this group"))
			return
		}
		c.Next()
	}
}
