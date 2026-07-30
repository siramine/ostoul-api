package paging

const (
	DefaultPage     = 1
	DefaultPageSize = 50
	// MaxPageSize supports pilot fleets (~500 devices) in a single list fetch.
	MaxPageSize = 1000
)

// Params are list query conventions shared by HTTP and services.
type Params struct {
	Page     int
	PageSize int
	Query    string
	Sort     string // e.g. "-updatedAt"
}

// Normalize applies defaults and clamps page size.
func (p Params) Normalize() Params {
	if p.Page < 1 {
		p.Page = DefaultPage
	}
	if p.PageSize < 1 {
		p.PageSize = DefaultPageSize
	}
	if p.PageSize > MaxPageSize {
		p.PageSize = MaxPageSize
	}
	return p
}

// Offset returns SQL-style offset.
func (p Params) Offset() int {
	p = p.Normalize()
	return (p.Page - 1) * p.PageSize
}

// Result is the standard list envelope for UI-ready APIs.
type Result[T any] struct {
	Items    []T `json:"items"`
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
}

// NewResult builds a Result with normalized paging metadata.
func NewResult[T any](items []T, total int, p Params) Result[T] {
	p = p.Normalize()
	if items == nil {
		items = []T{}
	}
	return Result[T]{
		Items:    items,
		Total:    total,
		Page:     p.Page,
		PageSize: p.PageSize,
	}
}
