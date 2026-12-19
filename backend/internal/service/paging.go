package service

const (
	defaultLimit = 20
	maxLimit     = 100
)

// normalizePaging applies the default page size (20) and the maximum (100).
func normalizePaging(page, limit int) (int, int) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	return page, limit
}
