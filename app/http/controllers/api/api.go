package api

import (
	"errors"
	"strconv"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
)

// perPage is the list page size (§4.7 meta).
const perPage = 20

// errorResponse sends one §4.7 error envelope with the lang-resolved message.
func errorResponse(ctx http.Context, status int, code string, details map[string]string) http.Response {
	return ctx.Response().Json(status, support.APIErrorBody(code, facades.Lang(ctx).Get("api.errors."+code), details))
}

// data wraps a single resource in the §4.7 envelope.
func data(payload any) map[string]any {
	return map[string]any{"data": payload}
}

// list wraps a resource page with the §4.7 meta block.
func list(rows any, page, perPage, total int) map[string]any {
	return map[string]any{
		"data": rows,
		"meta": map[string]any{"page": page, "per_page": perPage, "total": total},
	}
}

// actor resolves the token owner set by AuthenticateToken.
func actor(ctx http.Context) *models.User {
	user, _ := ctx.Value("api_user").(*models.User)

	return user
}

// tokenTeam resolves {team} against the token's team: a foreign id is a 404
// exactly like a missing row (§6, I15).
func tokenTeam(ctx http.Context) (*models.Team, bool) {
	token, _ := ctx.Value("api_token").(*models.ApiToken)
	if token == nil {
		return nil, false
	}

	var team models.Team
	if err := facades.Orm().Query().
		Where("id", token.TeamID).
		Where("id", ctx.Request().Route("team")).
		FirstOrFail(&team); err != nil {
		return nil, false
	}

	return &team, true
}

// mapError translates service errors into §4.7 error envelopes.
func mapError(ctx http.Context, err error) http.Response {
	switch {
	case errors.Is(err, services.ErrTeamForbidden):
		return errorResponse(ctx, http.StatusForbidden, "forbidden", nil)
	case errors.Is(err, services.ErrProjectNotFound), errors.Is(err, services.ErrTokenInvalid):
		return errorResponse(ctx, http.StatusNotFound, "not_found", nil)
	case errors.Is(err, services.ErrProjectLimit):
		return errorResponse(ctx, http.StatusUnprocessableEntity, "project_limit_reached", nil)
	}

	return errorResponse(ctx, http.StatusInternalServerError, "server_error", nil)
}

// page reads the ?page= query parameter (§4.7 lists).
func page(ctx http.Context) int {
	value, err := strconv.Atoi(ctx.Request().Query("page"))
	if err != nil || value < 1 {
		return 1
	}
	// Huge pages would overflow (page-1)*perPage into a negative slice index.
	if value > 1_000_000 {
		return 1_000_000
	}

	return value
}

// paginate slices an in-memory list for the §4.7 meta block.
func paginate(total, current, perPage int) (int, int) {
	start := (current - 1) * perPage
	if start > total {
		start = total
	}

	end := start + perPage
	if end > total {
		end = total
	}

	return start, end
}
