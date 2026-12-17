package handlers

import "strconv"

const libraryPageSize = 5

type libraryPage struct {
	Books      []bookView
	BookCount  int
	Page       int
	TotalPages int
	HasPrev    bool
	HasNext    bool
	PrevPage   int
	NextPage   int
}

func paginateLibrary(books []bookView, rawPage string) libraryPage {
	total := len(books)
	pages := (total + libraryPageSize - 1) / libraryPageSize
	if pages < 1 {
		pages = 1
	}
	page := 1
	if n, err := strconv.Atoi(rawPage); err == nil {
		page = n
	}
	if page < 1 {
		page = 1
	}
	if page > pages {
		page = pages
	}
	start := (page - 1) * libraryPageSize
	end := min(start+libraryPageSize, total)
	return libraryPage{
		Books:      books[start:end],
		BookCount:  total,
		Page:       page,
		TotalPages: pages,
		HasPrev:    page > 1,
		HasNext:    page < pages,
		PrevPage:   page - 1,
		NextPage:   page + 1,
	}
}
