package support

import (
	"strconv"

	"github.com/goravel/framework/contracts/http"
)

// PageOf reads ?page= and clamps it to the pages total rows fill at
// perPage each: the page number, the last page and the row offset.
func PageOf(ctx http.Context, total int64, perPage int) (page, lastPage, offset int) {
	lastPage = max(1, int((total+int64(perPage)-1)/int64(perPage)))
	page, _ = strconv.Atoi(ctx.Request().Query("page"))
	page = min(max(page, 1), lastPage)

	return page, lastPage, (page - 1) * perPage
}
