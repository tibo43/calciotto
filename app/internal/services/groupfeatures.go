package services

import (
	"sort"

	"app/internal/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// GroupHasFeature reports whether a group has a feature switched on (a
// GroupFeature row). Group features are per group, not per player: every
// member of the group gets them.
func GroupHasFeature(db *gorm.DB, groupID uuid.UUID, feature string) (bool, error) {
	var count int64
	err := db.Model(&models.GroupFeature{}).
		Where("group_id = ? AND feature = ?", groupID, feature).
		Count(&count).Error
	return count > 0, err
}

// GroupFeaturesByGroup returns each group's features, sorted, in one query.
// A group with none is absent from the map.
func GroupFeaturesByGroup(db *gorm.DB, groupIDs []uuid.UUID) (map[uuid.UUID][]string, error) {
	byGroup := map[uuid.UUID][]string{}
	if len(groupIDs) == 0 {
		return byGroup, nil
	}
	var rows []models.GroupFeature
	if err := db.Where("group_id IN ?", groupIDs).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		byGroup[row.GroupID] = append(byGroup[row.GroupID], row.Feature)
	}
	for id := range byGroup {
		sort.Strings(byGroup[id])
	}
	return byGroup, nil
}
