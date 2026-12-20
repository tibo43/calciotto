package services

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"app/internal/cities"
	"app/internal/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// TeamSpec is one team's name, as supplied by the admin creating a group —
// see CreateGroup, which takes exactly two of these (a group always has
// exactly two teams), in the order the teams are then shown.
type TeamSpec struct {
	Name string
}

// DefaultTeamSpecs are the team specs cmd/seed uses, and that most tests
// reach for when the actual team names don't matter to the scenario under
// test.
var DefaultTeamSpecs = [2]TeamSpec{
	{Name: "Black"},
	{Name: "White"},
}

var (
	ErrInviteCodeNotFound       = errors.New("no group matches this invite code")
	ErrAlreadyMember            = errors.New("player is already a member of this group")
	ErrTeamNameRequired         = errors.New("team name must not be empty")
	ErrTeamNameTooLong          = fmt.Errorf("team name must be at most %d characters", MaxTeamNameLength)
	ErrTeamNamesIdentical       = errors.New("the two teams need different names")
	ErrGroupNameRequired        = errors.New("group name must not be empty")
	ErrGroupNameTooLong         = fmt.Errorf("group name must be at most %d characters", MaxGroupNameLength)
	ErrGroupLimitReached        = fmt.Errorf("you can create at most %d groups", MaxGroupsCreatedPerPlayer)
	ErrGroupDescriptionTooLong  = errors.New("description must be at most 1000 characters")
	ErrGroupWebsiteLabelTooLong = errors.New("link label must be at most 100 characters")
	ErrInvalidGroupWebsite      = errors.New("enter a valid HTTP or HTTPS address up to 2048 characters")
	ErrGroupCityRequired        = errors.New("choose the group's city")
	ErrGroupCityNotFound        = errors.New("this city is not in the list")
)

const (
	inviteCodeLength = 8
	// inviteCodeAlphabet leaves out the characters that get mixed up when a
	// code is read out loud or copied by hand (0/O, 1/I/L), since the whole
	// point of an invite code is to be passed around between humans.
	inviteCodeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	// inviteCodeMaxAttempts bounds the re-roll loop in uniqueInviteCode: with
	// 31^8 possibilities a collision is already improbable, so exhausting the
	// attempts means something else is wrong.
	inviteCodeMaxAttempts = 5
)

const (
	// MaxGroupNameLength and MaxTeamNameLength bound what a player types when
	// creating a group (and renaming a team), in runes: enough for any real
	// name, short enough for the top bar's select and the match cards.
	MaxGroupNameLength = 60
	MaxTeamNameLength  = 40
	// MaxGroupsCreatedPerPlayer caps how many groups one player can create
	// through the app (Group.CreatedByID), counting every group they ever
	// created, so creating, leaving and creating again does not get around
	// it. A product choice for the opening of self-service groups.
	MaxGroupsCreatedPerPlayer = 5
)

// NewGroupSpec is a group to create: its name and its two teams, in the
// order they are shown.
type NewGroupSpec struct {
	Name  string
	Teams [2]TeamSpec
	// City is the city picked in the list. Nil leaves the group with no city
	// (the default zone): the seed, the tests, and a signup sent before the
	// city was asked for. The routes require one (handlers.newGroupRequest).
	City *CityChoice
}

// CityChoice is a city picked in the list (GET /cities): its id, and the
// name it was picked under, which is one of its names ("Napoli" or "Naples").
type CityChoice struct {
	ID   int
	Name string
}

// location resolves the choice into the group's location.
func (choice CityChoice) location() (models.GroupLocation, error) {
	if choice.ID <= 0 {
		return models.GroupLocation{}, ErrGroupCityRequired
	}
	city, ok := cities.Lookup(choice.ID, choice.Name)
	if !ok {
		return models.GroupLocation{}, ErrGroupCityNotFound
	}
	return models.GroupLocation{CityID: city.ID, City: city.Name, CountryCode: city.CountryCode, TimeZone: city.TimeZone}, nil
}

// normalize trims every name and checks it, returning the first problem.
func (spec NewGroupSpec) normalize() (NewGroupSpec, error) {
	spec.Name = strings.TrimSpace(spec.Name)
	if spec.Name == "" {
		return spec, ErrGroupNameRequired
	}
	if utf8.RuneCountInString(spec.Name) > MaxGroupNameLength {
		return spec, ErrGroupNameTooLong
	}
	for i := range spec.Teams {
		name, err := normalizeTeamName(spec.Teams[i].Name)
		if err != nil {
			return spec, err
		}
		spec.Teams[i].Name = name
	}
	if strings.EqualFold(spec.Teams[0].Name, spec.Teams[1].Name) {
		return spec, ErrTeamNamesIdentical
	}
	if spec.City != nil {
		if _, err := spec.City.location(); err != nil {
			return spec, err
		}
	}
	return spec, nil
}

func normalizeTeamName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", ErrTeamNameRequired
	}
	if utf8.RuneCountInString(name) > MaxTeamNameLength {
		return "", ErrTeamNameTooLong
	}
	return name, nil
}

type GroupService struct {
	DB *gorm.DB
}

func NewGroupService(db *gorm.DB) *GroupService {
	return &GroupService{DB: db}
}

// CreateGroup creates a new group along with its two teams — built from the
// two TeamSpecs the caller provides, since a group's teams no longer have a
// reasonable default name to invent on its behalf — plus the invite code
// other players will use to join it.
//
// It says nothing about who is creating the group and adds no member: it is
// what cmd/seed and the tests use. A player creating a group through the app
// goes through CreateGroupBy, which also makes them its admin and counts it
// against their limit.
func (s *GroupService) CreateGroup(name string, teams [2]TeamSpec) (*models.Group, error) {
	var group *models.Group
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		var err error
		group, err = createGroup(tx, NewGroupSpec{Name: name, Teams: teams}, nil)
		return err
	})
	if err != nil {
		return nil, err
	}
	return group, nil
}

// CreateGroupBy is POST /groups: creatorID creates a group and becomes its
// first member and admin, in one transaction. A group whose only member were
// a plain member could never gain an admin (promoting is admin-only), and a
// group with no member could never gain one at all.
//
// It refuses with ErrGroupLimitReached once the player has created
// MaxGroupsCreatedPerPlayer groups. The player row is locked first, so two
// requests sent at once cannot both pass the count.
func (s *GroupService) CreateGroupBy(creatorID uuid.UUID, spec NewGroupSpec) (*models.Group, error) {
	spec, err := spec.normalize()
	if err != nil {
		return nil, err
	}
	var group *models.Group
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		if _, err := lockPlayer(tx, creatorID); err != nil {
			return err
		}
		var created int64
		if err := tx.Model(&models.Group{}).Where("created_by_id = ?", creatorID).Count(&created).Error; err != nil {
			return err
		}
		if created >= MaxGroupsCreatedPerPlayer {
			return ErrGroupLimitReached
		}
		group, err = createGroup(tx, spec, &creatorID)
		if err != nil {
			return err
		}
		return addGroupMembership(tx, group.ID, creatorID, models.RoleAdmin)
	})
	if err != nil {
		return nil, err
	}
	return group, nil
}

// createGroup writes the group, its invite code and its two teams on tx.
// createdBy is nil for a group no player created (seed, tests).
func createGroup(tx *gorm.DB, spec NewGroupSpec, createdBy *uuid.UUID) (*models.Group, error) {
	if createdBy != nil {
		var err error
		if spec, err = spec.normalize(); err != nil {
			return nil, err
		}
	} else {
		// The seed and the tests keep the old, looser rules: only the team
		// names are required.
		for i := range spec.Teams {
			spec.Teams[i].Name = strings.TrimSpace(spec.Teams[i].Name)
			if spec.Teams[i].Name == "" {
				return nil, ErrTeamNameRequired
			}
		}
	}
	inviteCode, err := NewGroupService(tx).uniqueInviteCode()
	if err != nil {
		return nil, err
	}
	group := &models.Group{Name: spec.Name, InviteCode: inviteCode, InviteExpiresAt: models.InviteNeverExpires, CreatedByID: createdBy}
	if spec.City != nil {
		location, err := spec.City.location()
		if err != nil {
			return nil, err
		}
		group.GroupLocation = location
	}
	if err := tx.Create(group).Error; err != nil {
		return nil, err
	}
	teamService := NewTeamService(tx)
	for position, team := range spec.Teams {
		if err := teamService.CreateTeam(&models.Team{GroupID: group.ID, Name: team.Name, Position: position}); err != nil {
			return nil, err
		}
	}
	return group, nil
}

func (s *GroupService) GetGroups() ([]models.Group, error) {
	var groups []models.Group
	result := s.DB.Find(&groups)
	if result.Error != nil {
		return nil, result.Error
	}
	return groups, nil
}

func (s *GroupService) GetGroupByID(id uuid.UUID) (*models.Group, error) {
	var group models.Group
	result := s.DB.First(&group, "id = ?", id)
	if result.Error != nil {
		return nil, result.Error
	}
	return &group, nil
}

func (s *GroupService) UpdateGroupDetails(groupID, adminID uuid.UUID, details models.GroupDetails) (*models.Group, error) {
	details.Description = strings.TrimSpace(details.Description)
	details.WebsiteURL = strings.TrimSpace(details.WebsiteURL)
	details.WebsiteLabel = strings.TrimSpace(details.WebsiteLabel)
	if utf8.RuneCountInString(details.Description) > 1000 {
		return nil, ErrGroupDescriptionTooLong
	}
	if details.WebsiteURL == "" {
		details.WebsiteLabel = ""
	} else {
		website, err := url.Parse(details.WebsiteURL)
		if err != nil || len(details.WebsiteURL) > 2048 || website.Hostname() == "" ||
			website.User != nil || (website.Scheme != "http" && website.Scheme != "https") {
			return nil, ErrInvalidGroupWebsite
		}
		if utf8.RuneCountInString(details.WebsiteLabel) > 100 {
			return nil, ErrGroupWebsiteLabelTooLong
		}
	}

	var group models.Group
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&group, "id = ?", groupID).Error; err != nil {
			return err
		}
		if err := verifyGroupAdmin(tx, groupID, adminID); err != nil {
			return err
		}
		group.GroupDetails = details
		return tx.Model(&group).Select("description", "website_url", "website_label").Updates(&group).Error
	})
	if err != nil {
		return nil, err
	}
	return &group, nil
}

// UpdateGroupLocation sets the group's city, and with it the zone its
// kick-off times are typed and shown in. Matches already scheduled keep
// their instant: a 19:45 kick-off typed in Rome stays the same moment, shown
// in the new zone.
func (s *GroupService) UpdateGroupLocation(groupID, adminID uuid.UUID, choice CityChoice) (*models.Group, error) {
	location, err := choice.location()
	if err != nil {
		return nil, err
	}
	var group models.Group
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&group, "id = ?", groupID).Error; err != nil {
			return err
		}
		if err := verifyGroupAdmin(tx, groupID, adminID); err != nil {
			return err
		}
		group.GroupLocation = location
		return tx.Model(&group).Select("city_id", "city", "country_code", "time_zone").Updates(&group).Error
	})
	if err != nil {
		return nil, err
	}
	return &group, nil
}

// ChangeInvitation also serializes with redemption of the current code.
func (s *GroupService) ChangeInvitation(groupID, adminID uuid.UUID, rotate bool) (*models.Group, error) {
	var group models.Group
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&group, "id = ?", groupID).Error; err != nil {
			return err
		}
		if err := verifyGroupAdmin(tx, groupID, adminID); err != nil {
			return err
		}
		group.InviteExpiresAt = time.Now()
		if rotate {
			code, err := NewGroupService(tx).uniqueInviteCode()
			if err != nil {
				return err
			}
			group.InviteCode = code
			group.InviteExpiresAt = models.InviteNeverExpires
		}
		return tx.Model(&group).Select("invite_code", "invite_expires_at").Updates(&group).Error
	})
	if err != nil {
		return nil, err
	}
	return &group, nil
}

func groupForActiveInvite(db *gorm.DB, code string) (*models.Group, error) {
	var group models.Group
	if err := db.First(&group, "invite_code = ?", code).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInviteCodeNotFound
		}
		return nil, err
	}
	if !group.InviteExpiresAt.After(time.Now()) {
		return nil, ErrInviteCodeNotFound
	}
	return &group, nil
}

// JoinByInviteCode makes playerID a member of the group owning code
// (POST /groups/join), for a player who already has an account; a new player
// joins with the code at signup instead. ErrAlreadyMember comes back with the
// group, so the caller can still take the player there.
//
// The code is matched case-insensitively (stored upper-case, normalized on the
// way in) for the same reason AuthService normalizes emails: a code that gets
// typed by hand shouldn't fail on capitalization.
func (s *GroupService) JoinByInviteCode(playerID uuid.UUID, code string) (*models.Group, error) {
	code = normalizeInviteCode(code)
	if code == "" {
		return nil, ErrInviteCodeNotFound
	}

	var group *models.Group
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if _, err := lockPlayer(tx, playerID); err != nil {
			return err
		}
		var err error
		group, err = groupForActiveInvite(tx.Clauses(clause.Locking{Strength: "UPDATE"}), code)
		if err != nil {
			return err
		}
		membershipService := NewGroupMembershipService(tx)
		isMember, err := membershipService.IsMember(group.ID, playerID)
		if err != nil {
			return err
		}
		if isMember {
			// The group is still returned: joining a group you are already
			// in just takes you there (see GroupHandler.JoinGroup).
			return ErrAlreadyMember
		}
		return addGroupMembership(tx, group.ID, playerID, models.RoleMember)
	})
	if errors.Is(err, ErrAlreadyMember) {
		return group, err
	}
	if err != nil {
		return nil, err
	}
	return group, nil
}

// uniqueInviteCode draws a random invite code and re-rolls it if some group
// already holds it. The unique index on Group.InviteCode remains the actual
// guarantee — this loop only keeps an improbable collision from surfacing to
// the caller as a failed group creation.
func (s *GroupService) uniqueInviteCode() (string, error) {
	for attempt := 0; attempt < inviteCodeMaxAttempts; attempt++ {
		code, err := generateInviteCode()
		if err != nil {
			return "", err
		}
		var count int64
		if err := s.DB.Model(&models.Group{}).Where("invite_code = ?", code).Count(&count).Error; err != nil {
			return "", err
		}
		if count == 0 {
			return code, nil
		}
	}
	return "", errors.New("failed to generate a unique invite code")
}

// generateInviteCode returns a cryptographically random code over
// inviteCodeAlphabet. Bytes landing in the incomplete final block of the
// alphabet are rejected rather than folded with a modulo, so every character
// stays equally likely.
func generateInviteCode() (string, error) {
	maxByte := byte(256 - (256 % len(inviteCodeAlphabet)))
	code := make([]byte, 0, inviteCodeLength)
	buf := make([]byte, 1)
	for len(code) < inviteCodeLength {
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		if buf[0] >= maxByte {
			continue
		}
		code = append(code, inviteCodeAlphabet[int(buf[0])%len(inviteCodeAlphabet)])
	}
	return string(code), nil
}

func normalizeInviteCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}
