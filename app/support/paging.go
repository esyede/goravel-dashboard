package support

import (
	"slices"
	"strconv"

	"github.com/goravel/framework/contracts/http"
)

// PerPageOptions are the page sizes every table offers (?per_page=).
var PerPageOptions = []int{10, 25, 50, 100}

// DefaultPerPage is the page size without ?per_page=.
const DefaultPerPage = 10

// PerPage reads ?per_page= (one of PerPageOptions, else the default).
func PerPage(ctx http.Context) int {
	n, _ := strconv.Atoi(ctx.Request().Query("per_page"))
	if slices.Contains(PerPageOptions, n) {
		return n
	}

	return DefaultPerPage
}

// PageOf reads ?page= and clamps it to the pages total rows fill at
// perPage each: the page number, the last page and the row offset.
func PageOf(ctx http.Context, total int64, perPage int) (page, lastPage, offset int) {
	lastPage = max(1, int((total+int64(perPage)-1)/int64(perPage)))
	page, _ = strconv.Atoi(ctx.Request().Query("page"))
	page = min(max(page, 1), lastPage)

	return page, lastPage, (page - 1) * perPage
}

// Paginate is PageOf with the page size the request asks for.
func Paginate(ctx http.Context, total int64) (page, lastPage, offset, perPage int) {
	perPage = PerPage(ctx)
	page, lastPage, offset = PageOf(ctx, total, perPage)

	return page, lastPage, offset, perPage
}
