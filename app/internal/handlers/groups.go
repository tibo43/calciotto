package handlers

import (
	"errors"
	"net/http"
	"time"

	"app/internal/models"
	"app/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type GroupHandler struct {
	Service           *services.GroupService
	MembershipService *services.GroupMembershipService
	// Notifier tells a group's admins who joined with its code. Nil unless
	// main.go wires one in.
	Notifier services.MemberJoinedNotifier
}

func NewGroupHandler(service *services.GroupService, membershipService *services.GroupMembershipService) *GroupHandler {
	return &GroupHandler{Service: service, MembershipService: membershipService}
}

// CreateGroup is POST /groups: the caller creates a group and becomes its
// admin. At most services.MaxGroupsCreatedPerPlayer per player (409
// group_limit_reached). The answer is the group, without its invite code
// (json:"-"), which the admin reads from GET /groups/:id/invite-code.
func (h *GroupHandler) CreateGroup(c *gin.Context) {
	playerID, ok := playerIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, messageBody("missing authentication"))
		return
	}
	var body newGroupRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, errorBody(err))
		return
	}
	spec, err := body.spec()
	if err != nil {
		c.JSON(http.StatusBadRequest, errorBody(err))
		return
	}
	group, err := h.Service.CreateGroupBy(playerID, *spec)
	switch {
	case errors.Is(err, services.ErrGroupLimitReached):
		c.JSON(http.StatusConflict, errorBody(err))
	case isAnyOf(err, []error{services.ErrGroupNameRequired, services.ErrGroupNameTooLong,
		services.ErrTeamNameRequired, services.ErrTeamNameTooLong, services.ErrTeamNamesIdentical,
		services.ErrGroupCityRequired, services.ErrGroupCityNotFound}):
		c.JSON(http.StatusBadRequest, errorBody(err))
	case err != nil:
		c.JSON(http.StatusInternalServerError, messageBody("unable to create the group"))
	default:
		c.JSON(http.StatusCreated, gin.H{"group": group})
	}
}

// JoinGroup is POST /groups/join: a signed-in player joins the group of an
// invite code (a new player joins with the code at signup instead). An
// unknown, revoked or replaced code is a 404. Joining a group the caller is
// already in is not an error: the answer is that group with
// already_member true, so the app just takes them there.
func (h *GroupHandler) JoinGroup(c *gin.Context) {
	playerID, ok := playerIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, messageBody("missing authentication"))
		return
	}
	var body struct {
		InviteCode string `json:"invite_code"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, errorBody(err))
		return
	}
	group, err := h.Service.JoinByInviteCode(playerID, body.InviteCode)
	switch {
	case errors.Is(err, services.ErrAlreadyMember):
		c.JSON(http.StatusOK, gin.H{"group": group, "already_member": true})
		return
	case errors.Is(err, services.ErrInviteCodeNotFound):
		c.JSON(http.StatusNotFound, errorBody(err))
		return
	case err != nil:
		c.JSON(http.StatusInternalServerError, messageBody("unable to join the group"))
		return
	}
	if h.Notifier != nil {
		if name, err := h.MembershipService.PlayerName(playerID); err == nil {
			h.Notifier.MemberJoined(group.ID, playerID, name)
		}
	}
	c.JSON(http.StatusOK, gin.H{"group": group, "already_member": false})
}

// GetInviteCode returns the current invitation to a group administrator.
func (h *GroupHandler) GetInviteCode(c *gin.Context) {
	groupID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, messageBody("invalid group id"))
		return
	}

	group, err := h.Service.GetGroupByID(groupID)
	if err != nil {
		c.JSON(http.StatusNotFound, messageBody("group not found"))
		return
	}

	writeInvitation(c, group)
}

func (h *GroupHandler) GetGroups(c *gin.Context) {
	playerID, ok := playerIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, messageBody("missing authentication"))
		return
	}
	groups, err := h.MembershipService.GetGroupsByPlayerID(playerID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, messageBody("unable to load groups"))
		return
	}
	if groups == nil {
		groups = []models.Group{}
	}
	c.JSON(http.StatusOK, groups)
}

func (h *GroupHandler) ChangeInvitation(c *gin.Context) {
	groupID, ok := authorizedGroupIDFromContext(c)
	if !ok {
		c.JSON(http.StatusInternalServerError, messageBody("group not resolved"))
		return
	}
	adminID, ok := playerIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, messageBody("missing authentication"))
		return
	}
	group, err := h.Service.ChangeInvitation(groupID, adminID, c.Request.Method == http.MethodPost)
	switch {
	case errors.Is(err, services.ErrGroupAdminRequired):
		c.JSON(http.StatusForbidden, errorBody(err))
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, messageBody("group not found"))
	case err != nil:
		c.JSON(http.StatusInternalServerError, messageBody("unable to update the invitation"))
	default:
		writeInvitation(c, group)
	}
}

func writeInvitation(c *gin.Context, group *models.Group) {
	code := ""
	if group.InviteExpiresAt.After(time.Now()) {
		code = group.InviteCode
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"invite_code": code})
}

func (h *GroupHandler) GetGroupByID(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, messageBody("invalid group id"))
		return
	}
	group, err := h.Service.GetGroupByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, messageBody("group not found"))
		return
	}
	c.JSON(http.StatusOK, group)
}

func (h *GroupHandler) UpdateGroupDetails(c *gin.Context) {
	groupID, ok := authorizedGroupIDFromContext(c)
	if !ok {
		c.JSON(http.StatusInternalServerError, messageBody("group not resolved"))
		return
	}
	adminID, ok := playerIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, messageBody("missing authentication"))
		return
	}
	var details models.GroupDetails
	if err := c.ShouldBindJSON(&details); err != nil {
		c.JSON(http.StatusBadRequest, messageBody("invalid group details"))
		return
	}
	group, err := h.Service.UpdateGroupDetails(groupID, adminID, details)
	switch {
	case errors.Is(err, services.ErrGroupDescriptionTooLong),
		errors.Is(err, services.ErrGroupWebsiteLabelTooLong),
		errors.Is(err, services.ErrInvalidGroupWebsite):
		c.JSON(http.StatusBadRequest, errorBody(err))
	case errors.Is(err, services.ErrGroupAdminRequired):
		c.JSON(http.StatusForbidden, errorBody(err))
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, messageBody("group not found"))
	case err != nil:
		c.JSON(http.StatusInternalServerError, messageBody("could not save group details"))
	default:
		c.JSON(http.StatusOK, group)
	}
}

// UpdateGroupLocation is PUT /groups/:id/location (admins): the group's city,
// picked in GET /cities, as {"city": {"id": 3169070, "name": "Roma"}}.
func (h *GroupHandler) UpdateGroupLocation(c *gin.Context) {
	groupID, ok := authorizedGroupIDFromContext(c)
	if !ok {
		c.JSON(http.StatusInternalServerError, messageBody("group not resolved"))
		return
	}
	adminID, ok := playerIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, messageBody("missing authentication"))
		return
	}
	var body struct {
		City *cityRequest `json:"city"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, messageBody("invalid group details"))
		return
	}
	group, err := h.Service.UpdateGroupLocation(groupID, adminID, body.City.choice())
	switch {
	case errors.Is(err, services.ErrGroupCityRequired), errors.Is(err, services.ErrGroupCityNotFound):
		c.JSON(http.StatusBadRequest, errorBody(err))
	case errors.Is(err, services.ErrGroupAdminRequired):
		c.JSON(http.StatusForbidden, errorBody(err))
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, messageBody("group not found"))
	case err != nil:
		c.JSON(http.StatusInternalServerError, messageBody("could not save group details"))
	default:
		c.JSON(http.StatusOK, group)
	}
}

func (h *GroupHandler) AddPlayerToGroup(c *gin.Context) {
	groupID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, messageBody("invalid group id"))
		return
	}

	var body struct {
		PlayerID uuid.UUID `json:"player_id"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, errorBody(err))
		return
	}

	actor, ok := playerIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, messageBody("missing authentication"))
		return
	}
	if err := h.MembershipService.AddPlayerAsAdmin(groupID, body.PlayerID, actor); err != nil {
		switch {
		case errors.Is(err, services.ErrGroupAdminRequired):
			c.JSON(http.StatusForbidden, errorBody(err))
		case errors.Is(err, gorm.ErrRecordNotFound):
			c.JSON(http.StatusNotFound, messageBody("player or group not found"))
		default:
			c.JSON(http.StatusInternalServerError, messageBody("unable to add the player"))
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"group_id": groupID, "player_id": body.PlayerID})
}

// GetGroupMembers lists the group's members, each tagged with their role
// (models.PlayerWithRole) so a client can show who's an admin and, if the
// caller is one themselves, offer role-change/remove controls — open to any
// member (route sits behind RequireGroupMembershipByPathParam only, no admin
// gate: seeing the roster and who administers it isn't privileged, only
// acting on it is, and that's enforced by UpdateMemberRole/RemoveMember's own
// admin-only routes).
func (h *GroupHandler) GetGroupMembers(c *gin.Context) {
	groupID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, messageBody("invalid group id"))
		return
	}

	players, err := h.MembershipService.GetPlayersWithRoleByGroupID(groupID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, errorBody(err))
		return
	}
	c.JSON(http.StatusOK, players)
}

// LeaveGroup lets the authenticated caller remove their own membership from
// the group in the URL. It's deliberately self-service only — there is no way
// to target another player's membership here, that's a separate "remove a
// member" feature that doesn't exist yet. The route sits behind
// RequireGroupMembershipByPathParam, so the caller is already known to be a
// member by the time this runs; the actual leave/promote/last-member logic
// lives in GroupMembershipService.LeaveGroup.
func (h *GroupHandler) LeaveGroup(c *gin.Context) {
	groupID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, messageBody("invalid group id"))
		return
	}

	playerID, ok := playerIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, messageBody("missing authentication"))
		return
	}

	if err := h.MembershipService.LeaveGroup(groupID, playerID); err != nil {
		if errors.Is(err, services.ErrLastMember) {
			c.JSON(http.StatusBadRequest, errorBody(err))
			return
		}
		c.JSON(http.StatusInternalServerError, errorBody(err))
		return
	}

	c.JSON(http.StatusOK, gin.H{"left": true})
}

// SetFavoriteGroup marks the group in the URL as the caller's favorite — a
// personal preference, not an admin action, so it's self-service the same
// way LeaveGroup is: RequireGroupMembershipByPathParam already establishes
// the caller belongs to this group by the time this runs.
func (h *GroupHandler) SetFavoriteGroup(c *gin.Context) {
	groupID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, messageBody("invalid group id"))
		return
	}

	playerID, ok := playerIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, messageBody("missing authentication"))
		return
	}

	if err := h.MembershipService.SetFavoriteGroup(playerID, groupID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusForbidden, messageBody("not a member of this group"))
			return
		}
		c.JSON(http.StatusInternalServerError, errorBody(err))
		return
	}

	c.JSON(http.StatusOK, gin.H{"favorite": true})
}

// RemoveMember lets a group admin remove another member's membership from the
// group in the URL. The route sits behind RequireGroupAdminByPathParam, so the
// caller is already confirmed to be one of that group's admins by the time
// this runs.
//
// It deliberately cannot be used to remove the caller's own membership — an
// admin who wants to leave has to go through DELETE /groups/:id/members/me
// (LeaveGroup), which handles promoting a successor when they were the last
// admin. Targeting yourself here is rejected with
// services.ErrCannotRemoveSelf before any deletion happens.
func (h *GroupHandler) RemoveMember(c *gin.Context) {
	groupID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, messageBody("invalid group id"))
		return
	}

	targetPlayerID, err := uuid.Parse(c.Param("playerId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, messageBody("invalid player id"))
		return
	}

	actingPlayerID, ok := playerIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, messageBody("missing authentication"))
		return
	}

	if err := h.MembershipService.RemoveMember(groupID, actingPlayerID, targetPlayerID); err != nil {
		switch {
		case errors.Is(err, services.ErrCannotRemoveSelf):
			c.JSON(http.StatusBadRequest, errorBody(err))
		case errors.Is(err, services.ErrGroupAdminRequired):
			c.JSON(http.StatusForbidden, errorBody(err))
		case errors.Is(err, gorm.ErrRecordNotFound):
			c.JSON(http.StatusNotFound, messageBody("player is not a member of this group"))
		default:
			c.JSON(http.StatusInternalServerError, errorBody(err))
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"removed": true})
}

// UpdateMemberRole lets a group admin promote another member to admin, or
// demote another admin back to plain member, in the group in the URL. The
// route (PATCH /groups/:id/members/:playerId/role) sits behind
// RequireGroupAdminByPathParam, so the caller is already confirmed to be one
// of that group's admins by the time this runs; every other rule — valid role
// value, no self-targeting, target must be a member, never demote the last
// admin — lives in GroupMembershipService.UpdateMemberRole.
func (h *GroupHandler) UpdateMemberRole(c *gin.Context) {
	groupID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, messageBody("invalid group id"))
		return
	}

	targetPlayerID, err := uuid.Parse(c.Param("playerId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, messageBody("invalid player id"))
		return
	}

	actingPlayerID, ok := playerIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, messageBody("missing authentication"))
		return
	}

	var body struct {
		Role string `json:"role"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, errorBody(err))
		return
	}

	if err := h.MembershipService.UpdateMemberRole(groupID, actingPlayerID, targetPlayerID, body.Role); err != nil {
		switch {
		case errors.Is(err, services.ErrInvalidRole),
			errors.Is(err, services.ErrCannotChangeOwnRole),
			errors.Is(err, services.ErrLastAdmin):
			c.JSON(http.StatusBadRequest, errorBody(err))
		case errors.Is(err, services.ErrGroupAdminRequired):
			c.JSON(http.StatusForbidden, errorBody(err))
		case errors.Is(err, gorm.ErrRecordNotFound):
			c.JSON(http.StatusNotFound, messageBody("player is not a member of this group"))
		default:
			c.JSON(http.StatusInternalServerError, errorBody(err))
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"group_id": groupID, "player_id": targetPlayerID, "role": body.Role})
}

// GetMyGroups returns the groups the authenticated caller belongs to, each
// tagged with the caller's own role in it (models.GroupWithRole). The public
// GET /groups lists every group in the system, which is useless to a client
// asking "which groups are mine" — and it can't be narrowed, being
// unauthenticated by design, nor carry a role, having no caller.
//
// The role is what lets a client know where it may act as an admin (create a
// match, edit scores, change roles) without one request per group. The DTO
// embeds Group, which keeps InviteCode behind json:"-", so the code stays
// exclusive to GET /groups/:id/invite-code.
//
// authRequired alone, no requireGroupMember: like GET /players/me/stats there
// is no single group_id to authorize against, and the handler only ever
// reports on the JWT's own player.
func (h *GroupHandler) GetMyGroups(c *gin.Context) {
	playerID, ok := playerIDFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, messageBody("missing authentication"))
		return
	}

	groups, err := h.MembershipService.GetGroupsWithRoleByPlayerID(playerID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, errorBody(err))
		return
	}
	// Belonging to no group is a normal state (a freshly signed-up player),
	// not an error — but GORM leaves the slice nil, which would serialize as
	// `null` and force every caller to special-case it.
	if groups == nil {
		groups = []models.GroupWithRole{}
	}

	c.JSON(http.StatusOK, groups)
}
