package store

import (
	"errors"
	"testing"
)

func TestStore_DeleteBookRemovesChapters(t *testing.T) {
	s := newTestStore(t)
	bookID := seedBook(t, s)

	if err := s.DeleteBook(bookID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FindBook(bookID); !errors.Is(err, ErrBookNotFound) {
		t.Errorf("livro ainda existe: %v", err)
	}
	chapters, err := s.ListChapters(bookID)
	if err != nil {
		t.Fatal(err)
	}
	if len(chapters) != 0 {
		t.Errorf("capítulos órfãos: %+v", chapters)
	}
	if err := s.DeleteBook(bookID); !errors.Is(err, ErrBookNotFound) {
		t.Errorf("apagar de novo: %v", err)
	}
}
